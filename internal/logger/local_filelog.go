//go:build !core

package logger

// The server log in files (local): the log
// only went to the console and to a ring of 2000 events (recent.go), so a
// closed terminal tab lost a whole play session's log. With it on, every
// line also goes, without colours, to <dir>/belfast-YYYY-MM-DD.log (a new
// file each day, -2, -3... once a file reaches its size cap), and the oldest
// files are removed past the days kept or the total size cap. Lines go
// through a buffer flushed every second (an ERROR at once), so a request
// never waits on the disk. entrypoint/local_serverlog.go reads the settings
// (server_log.json) and starts it; nothing is written until then.

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// FileLogConfig is where and how much the server log keeps. Prefix names
// the files ("belfast-" by default; a second server on another port uses
// its own, so two servers never share a file).
type FileLogConfig struct {
	Dir        string
	Prefix     string
	MaxFileMB  int
	KeepDays   int
	MaxTotalMB int
}

type fileLogger struct {
	config  FileLogConfig
	mu      sync.Mutex
	file    *os.File
	buffer  *bufio.Writer
	day     string
	part    int
	written int64
	stop    chan struct{}
	done    chan struct{}
}

var fileLog atomic.Pointer[fileLogger]

// StartFileLog opens today's file and starts the flusher. Calling it again
// closes the previous one first.
func StartFileLog(config FileLogConfig) error {
	if config.Prefix == "" {
		config.Prefix = "belfast-"
	}
	if config.MaxFileMB <= 0 {
		config.MaxFileMB = 50
	}
	if config.KeepDays <= 0 {
		config.KeepDays = 14
	}
	if config.MaxTotalMB <= 0 {
		config.MaxTotalMB = 500
	}
	if err := os.MkdirAll(config.Dir, 0o755); err != nil {
		return err
	}
	logger := &fileLogger{config: config, stop: make(chan struct{}), done: make(chan struct{})}
	logger.mu.Lock()
	err := logger.open(time.Now())
	logger.mu.Unlock()
	if err != nil {
		return err
	}
	if previous := fileLog.Swap(logger); previous != nil {
		previous.close()
	}
	go logger.flushLoop()
	return nil
}

// CloseFileLog writes what is buffered and closes the file.
func CloseFileLog() {
	if logger := fileLog.Swap(nil); logger != nil {
		logger.close()
	}
}

// localFileLog writes one line to the file log, when it is on (Log's hook).
func localFileLog(scope, message string, level int, fields []Field) {
	logger := fileLog.Load()
	if logger == nil {
		return
	}
	line := plainLine(scope, message, level, fields)
	logger.mu.Lock()
	defer logger.mu.Unlock()
	if logger.buffer == nil {
		return
	}
	now := time.Now()
	if now.Format(time.DateOnly) != logger.day || logger.written >= int64(logger.config.MaxFileMB)<<20 {
		if err := logger.open(now); err != nil {
			fmt.Fprintln(os.Stderr, "server log: "+err.Error())
			return
		}
	}
	n, _ := logger.buffer.WriteString(line + "\n")
	logger.written += int64(n)
	if level >= LOG_LEVEL_ERROR {
		logger.buffer.Flush()
	}
}

// plainLine is formatLine without colours.
func plainLine(scope, message string, level int, fields []Field) string {
	if formatted := formatFields(fields...); formatted != "" {
		return fmt.Sprintf("%s | %s | %s | %s | %s", getShortDateTime(), levelName(level), scope, formatted, message)
	}
	return fmt.Sprintf("%s | %s | %s | %s", getShortDateTime(), levelName(level), scope, message)
}

// open moves to the file for now: a new day starts at part 1, a full file
// goes to the next part. Called with mu held.
func (logger *fileLogger) open(now time.Time) error {
	day := now.Format(time.DateOnly)
	if day != logger.day {
		logger.part = 0
	}
	if logger.buffer != nil {
		logger.buffer.Flush()
		logger.file.Close()
		logger.buffer, logger.file = nil, nil
	}
	for {
		logger.part++
		path := logger.partPath(day, logger.part)
		if _, err := os.Stat(logger.partPath(day, logger.part+1)); err == nil {
			continue // a later part exists (a restart the same day): go on there
		}
		info, err := os.Stat(path)
		if err == nil && info.Size() >= int64(logger.config.MaxFileMB)<<20 {
			continue // that part is full already
		}
		file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			return err
		}
		logger.written = 0
		if info != nil {
			logger.written = info.Size()
		}
		logger.file, logger.buffer, logger.day = file, bufio.NewWriterSize(file, 64<<10), day
		break
	}
	logger.prune(now)
	return nil
}

// partPath is a day's file: belfast-YYYY-MM-DD.log, then -2, -3...
func (logger *fileLogger) partPath(day string, part int) string {
	name := logger.config.Prefix + day
	if part > 1 {
		name += fmt.Sprintf("-%d", part)
	}
	return filepath.Join(logger.config.Dir, name+".log")
}

// prune removes the files older than the days kept, then the oldest ones
// while the total is over its cap (never the one being written).
func (logger *fileLogger) prune(now time.Time) {
	entries, err := os.ReadDir(logger.config.Dir)
	if err != nil {
		return
	}
	type logFile struct {
		path string
		size int64
		mod  time.Time
	}
	var files []logFile
	current := ""
	if logger.file != nil {
		current = logger.file.Name()
	}
	cutoff := now.AddDate(0, 0, -logger.config.KeepDays)
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !logger.ownFile(name) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		path := filepath.Join(logger.config.Dir, name)
		if path == current {
			continue
		}
		if info.ModTime().Before(cutoff) {
			os.Remove(path)
			continue
		}
		files = append(files, logFile{path, info.Size(), info.ModTime()})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod.Before(files[j].mod) })
	total := int64(0)
	for _, file := range files {
		total += file.size
	}
	for _, file := range files {
		if total <= int64(logger.config.MaxTotalMB)<<20 {
			break
		}
		if os.Remove(file.path) == nil {
			total -= file.size
		}
	}
}

// ownFile tells this logger's files (its prefix, then the date) from another
// server's in the same folder.
func (logger *fileLogger) ownFile(name string) bool {
	rest, ok := strings.CutPrefix(name, logger.config.Prefix)
	if !ok || !strings.HasSuffix(rest, ".log") || len(rest) < len(time.DateOnly) {
		return false
	}
	_, err := time.Parse(time.DateOnly, rest[:len(time.DateOnly)])
	return err == nil
}

func (logger *fileLogger) flushLoop() {
	defer close(logger.done)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			logger.flushOnce()
		case <-logger.stop:
			return
		}
	}
}

// flushOnce writes what is buffered. A panic in it (a broken file) is told
// on the console and the next second tries again: the file log never takes
// the server down.
func (logger *fileLogger) flushOnce() {
	defer func() {
		if recovered := recover(); recovered != nil {
			fmt.Fprintf(os.Stderr, "file log: %v\n", recovered)
		}
	}()
	logger.mu.Lock()
	defer logger.mu.Unlock()
	if logger.buffer != nil {
		logger.buffer.Flush()
	}
}

func (logger *fileLogger) close() {
	close(logger.stop)
	<-logger.done
	logger.mu.Lock()
	defer logger.mu.Unlock()
	if logger.buffer != nil {
		logger.buffer.Flush()
		logger.file.Close()
		logger.buffer, logger.file = nil, nil
	}
}

func init() { lineExt = localFileLog }
