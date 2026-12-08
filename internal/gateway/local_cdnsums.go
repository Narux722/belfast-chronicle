//go:build !core

package gateway

// The md5 of the files the local CDN serves, kept between starts (local).
//
// Hashing the override bundles is most of what the local CDN does when it
// loads: hundreds of megabytes, read at every start of the server. A file
// with the size and the modification time it had when it was hashed has the
// md5 of that time, so the sums are kept in a file beside the config
// (.local_cdn.sums) and a load only reads the files that are new or changed.
//
// A file changed again within the clock's tick of its hashing, to the same
// size, would keep its time and its size: the sum of a file modified less
// than sumSettle ago is not kept, and it is hashed again at the next load.
// Deleting the sums file makes the next load hash everything.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

const (
	cdnSumsFile = ".local_cdn.sums"
	// sumSettle is how old a file's modification has to be for its sum to be
	// kept: above the coarsest file system clock (2 s)
	sumSettle = 3 * time.Second
)

// keptSum is a file as it was when it was hashed.
type keptSum struct {
	Size int64  `json:"size"`
	Time int64  `json:"time"` // modification time, ns
	MD5  string `json:"md5"`
}

// cdnSums are the sums kept by a previous load and the ones this load uses.
type cdnSums struct {
	file    string
	kept    map[string]keptSum // by file path
	used    map[string]keptSum
	changed bool
	// seen is each file as it was right before its sum was taken: what the
	// loaded state is of, for the change check
	seen map[string]fileStamp
}

// cdnSumsPath is the sums file: beside the config.
func cdnSumsPath() string { return filepath.Join(filepath.Dir(localCDNPath()), cdnSumsFile) }

// readCDNSums reads the sums file; one that is missing or unreadable is no
// sums at all.
func readCDNSums(file string) *cdnSums {
	sums := &cdnSums{file: file, kept: map[string]keptSum{}, used: map[string]keptSum{}, seen: map[string]fileStamp{}}
	raw, err := os.ReadFile(file)
	if err != nil {
		return sums
	}
	var stored struct {
		Files map[string]keptSum `json:"files"`
	}
	if json.Unmarshal(raw, &stored) == nil && stored.Files != nil {
		sums.kept = stored.Files
	}
	return sums
}

// of is the md5 and the size of a file: the kept sum while the file has the
// size and the time it was hashed with, else its content's.
func (s *cdnSums) of(path string) (string, int64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", 0, err
	}
	stamp := keptSum{Size: info.Size(), Time: info.ModTime().UnixNano()}
	s.seen[path] = fileStamp{size: stamp.Size, time: stamp.Time, found: true}
	if kept, ok := s.kept[path]; ok && kept.Size == stamp.Size && kept.Time == stamp.Time && len(kept.MD5) == 32 {
		s.used[path] = kept
		return kept.MD5, kept.Size, nil
	}
	sum, size, err := fileMD5(path)
	if err != nil {
		return "", 0, err
	}
	s.changed = true
	if size == stamp.Size && time.Since(info.ModTime()) >= sumSettle {
		stamp.MD5 = sum
		s.used[path] = stamp
	}
	return sum, size, nil
}

// save writes the sums this load used, when they are not the ones it read.
// A sums file that can't be written costs the next load its hashing, nothing
// else.
func (s *cdnSums) save() {
	if !s.changed && len(s.used) == len(s.kept) {
		return
	}
	raw, err := json.Marshal(struct {
		Files map[string]keptSum `json:"files"`
	}{s.used})
	if err != nil {
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.file), cdnSumsFile+".*.part")
	if err != nil {
		return
	}
	_, err = tmp.Write(raw)
	if cerr := tmp.Close(); err != nil || cerr != nil {
		os.Remove(tmp.Name())
		return
	}
	if err := os.Rename(tmp.Name(), s.file); err != nil {
		os.Remove(tmp.Name())
	}
}
