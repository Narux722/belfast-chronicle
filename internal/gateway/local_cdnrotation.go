//go:build !core

package gateway

// What the client gets only while one rotation runs (local).
//
// Some of the art that goes with a rotation is one of the client's own
// bundles with another picture: the main screen's carousel and the entry of
// the event maps, or the page of an event the client only keeps the last run
// of. Those can't be told apart by name, so they can't be chosen by a table.
// With "rotations" in local_cdn.json set to a directory, the folder named
// after the running rotation holds:
//
//	<rotation>/bundles/<bundle name>  a file served in place of the bundle of
//	                                  that name (an official one, or one of
//	                                  the common overrides)
//	<rotation>/tables.json            {"<table>": {"<row id>": {"<field>": value}}}:
//	                                  the rows that go with those bundles,
//	                                  for the server tables file
//
// The folders of all the rotations are made once. Which one is served
// follows the rotation the server started with, so a change of rotation
// reaches the game with nothing rebuilt: at its next start the client finds
// other md5s in the list and downloads those bundles, and reads the other
// rows. A rotation without a folder leaves the common overrides as they are.
// The rows need "server_tables": they travel in that file.

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"github.com/ggmolly/belfast/internal/game"
	"github.com/ggmolly/belfast/internal/gamedata"
)

// runningRotation is the id of the rotation the server started with, "" for
// none. It is read once: the server applies a change of rotation when it
// starts, so the file may name another one while this server still runs.
var runningRotation = sync.OnceValue(func() string {
	rotation, _, ok, err := gamedata.ReadRotation()
	if err != nil || !ok {
		return ""
	}
	return rotation.Active
})

// cdnRotation is what the running rotation's folder gives.
type cdnRotation struct {
	id      string
	want    string            // the folder it would be, "" without "rotations" or a rotation
	found   bool              // the folder is there
	files   map[string]string // bundle name -> file
	rows    game.ClientRows
	rowsKey string // tells one tables.json from another
}

// tablesPath is the rotation's rows file.
func (r cdnRotation) tablesPath() string { return filepath.Join(r.want, "tables.json") }

// rowCount is how many rows the rotation's file carries.
func (r cdnRotation) rowCount() int {
	n := 0
	for _, rows := range r.rows {
		n += len(rows)
	}
	return n
}

// readRotation reads the running rotation's folder: the bundle files it
// holds, by name, and its rows. base is the directory local_cdn.json is in.
func readRotation(cfg localCDNConfig, base string) (cdnRotation, error) {
	rot := cdnRotation{id: runningRotation()}
	if cfg.Rotations == "" || rot.id == "" {
		return rot, nil
	}
	root := cfg.Rotations
	if !filepath.IsAbs(root) {
		root = filepath.Join(base, root)
	}
	rot.want = filepath.Join(root, rot.id)
	if info, err := os.Stat(rot.want); err != nil || !info.IsDir() {
		return rot, nil
	}
	rot.found, rot.files = true, map[string]string{}
	bundles := filepath.Join(rot.want, "bundles")
	err := filepath.WalkDir(bundles, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if path == bundles && os.IsNotExist(err) {
				return fs.SkipAll // a rotation with rows only
			}
			return err
		}
		if entry.IsDir() {
			return nil
		}
		name, err := filepath.Rel(bundles, path)
		if err != nil {
			return err
		}
		rot.files[filepath.ToSlash(name)] = path
		return nil
	})
	if err != nil {
		return rot, fmt.Errorf("rotation %s: %w", rot.id, err)
	}
	raw, err := os.ReadFile(rot.tablesPath())
	if os.IsNotExist(err) {
		return rot, nil
	}
	if err != nil {
		return rot, fmt.Errorf("rotation %s: %w", rot.id, err)
	}
	if err := json.Unmarshal(raw, &rot.rows); err != nil {
		return rot, fmt.Errorf("rotation %s: tables.json: %w", rot.id, err)
	}
	sum := md5.Sum(raw)
	rot.rowsKey = hex.EncodeToString(sum[:])
	return rot, nil
}

// overRotation puts the rotation's bundles over the common overrides: the
// same name is served from the rotation's file while it runs. A name the
// config lists as added stays added.
func overRotation(rot cdnRotation, overrides, byMD5 map[string]*cdnOverride, sums *cdnSums) error {
	for name, path := range rot.files {
		sum, size, err := sums.of(path)
		if err != nil {
			return fmt.Errorf("rotation %s, bundle %s: %w", rot.id, name, err)
		}
		o := &cdnOverride{name: name, path: path, size: size, md5: sum}
		// the common file's md5 stays in byMD5: nothing lists it any more
		overrides[name], byMD5[sum] = o, o
	}
	return nil
}

// fileOverrideNames are the names of the bundles served from files, sorted.
func fileOverrideNames(overrides map[string]*cdnOverride) []string {
	names := make([]string, 0, len(overrides))
	for name, o := range overrides {
		if o.data == nil {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}
