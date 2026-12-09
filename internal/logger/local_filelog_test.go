//go:build !core

package logger

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func todayFile(dir, prefix string, part int) string {
	name := prefix + time.Now().Format(time.DateOnly)
	if part > 1 {
		name += "-" + string(rune('0'+part))
	}
	return filepath.Join(dir, name+".log")
}

// TestLocal_ServerLog_FileWithoutColors: each log line also goes to the
// day's file, without the console's colors, and an ERROR is written at once
// (without waiting for the once-a-second flush).
func TestLocal_ServerLog_FileWithoutColors(t *testing.T) {
	dir := t.TempDir()
	if err := StartFileLog(FileLogConfig{Dir: dir}); err != nil {
		t.Fatal(err)
	}
	defer CloseFileLog()
	WithFields("Test", FieldValue("a", 1)).Info("hello")
	LogEvent("Server", "Run", "something failed", LOG_LEVEL_ERROR)
	data, err := os.ReadFile(todayFile(dir, "belfast-", 1))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "| ERROR | Server/Run | event=Run | something failed") {
		t.Errorf("the ERROR is not in the file before the flush:\n%s", data)
	}
	CloseFileLog()
	data, _ = os.ReadFile(todayFile(dir, "belfast-", 1))
	text := string(data)
	if !strings.Contains(text, "| INFO | Test | a=1 | hello") {
		t.Errorf("the INFO line is missing:\n%s", text)
	}
	if strings.Contains(text, "\x1b[") {
		t.Errorf("the file has color codes:\n%q", text)
	}
}

// TestLocal_ServerLog_BrokenBySize: on reaching the cap, the day goes on in
// -2; a restart the same day goes on in the last part.
func TestLocal_ServerLog_BrokenBySize(t *testing.T) {
	dir := t.TempDir()
	if err := StartFileLog(FileLogConfig{Dir: dir, MaxFileMB: 1}); err != nil {
		t.Fatal(err)
	}
	current := fileLog.Load()
	current.mu.Lock()
	current.written = 1 << 20
	current.mu.Unlock()
	WithFields("Test").Info("after the cap")
	CloseFileLog()
	data, err := os.ReadFile(todayFile(dir, "belfast-", 2))
	if err != nil || !strings.Contains(string(data), "after the cap") {
		t.Fatalf("the line did not move to part 2: %v %q", err, data)
	}
	if err := StartFileLog(FileLogConfig{Dir: dir, MaxFileMB: 1}); err != nil {
		t.Fatal(err)
	}
	WithFields("Test").Info("restart")
	CloseFileLog()
	data, _ = os.ReadFile(todayFile(dir, "belfast-", 2))
	if !strings.Contains(string(data), "restart") {
		t.Errorf("the restart did not go on in part 2: %q", data)
	}
}

// TestLocal_ServerLog_Prune: the server's own files older than keep_days
// days are deleted; those of another server in the same folder (a test one,
// belfast-18080-) are not touched.
func TestLocal_ServerLog_Prune(t *testing.T) {
	dir := t.TempDir()
	old := time.Now().AddDate(0, 0, -40)
	own := filepath.Join(dir, "belfast-"+old.Format(time.DateOnly)+".log")
	foreign := filepath.Join(dir, "belfast-18080-"+old.Format(time.DateOnly)+".log")
	for _, p := range []string{own, foreign} {
		if err := os.WriteFile(p, []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	if err := StartFileLog(FileLogConfig{Dir: dir, KeepDays: 30}); err != nil {
		t.Fatal(err)
	}
	CloseFileLog()
	if _, err := os.Stat(own); !os.IsNotExist(err) {
		t.Errorf("the own file from 40 days ago is still there: %v", err)
	}
	if _, err := os.Stat(foreign); err != nil {
		t.Errorf("the other server's file was deleted: %v", err)
	}
}

// TestLocal_ServerLog_OffNoWrites: without StartFileLog, the log creates nothing.
func TestLocal_ServerLog_OffNoWrites(t *testing.T) {
	CloseFileLog()
	WithFields("Test").Info("without a file")
	if fileLog.Load() != nil {
		t.Error("the file log was left on")
	}
}
