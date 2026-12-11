//go:build !core

package gamedata

// Profiles of the layer's configuration. data/<region>/server/profile.json
// names one ({"profile": "<name>"}); the files in server/profiles/<name>/
// then replace the server folder's files of the same name, and the
// profile's table_overrides.json adds its rules to the folder's (a rule
// with the "name" of one of the folder's rules takes its place, and drops it
// when disabled). Without profile.json, or with an empty name, everything is
// read from the server folder as before.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/ggmolly/belfast/internal/logger"
)

const (
	profileFile = "profile.json"
	profilesDir = "profiles"
)

// profiles keeps the profile read for each server folder (tests change the
// data dir between runs).
var profiles sync.Map // server folder -> profile name ("" for none)

// ProfileName is the active profile of the region's server folder, "" when
// there is none. A broken profile.json, or one naming a missing folder, is
// logged and leaves no profile, so a mistake never mixes two of them.
func ProfileName() string {
	dir := filepath.Join(RegionDir(), "server")
	if name, ok := profiles.Load(dir); ok {
		return name.(string)
	}
	name := readProfileName(dir)
	profiles.Store(dir, name)
	return name
}

func readProfileName(dir string) string {
	raw, err := os.ReadFile(filepath.Join(dir, profileFile))
	if errors.Is(err, fs.ErrNotExist) {
		return ""
	}
	var file struct {
		Profile string `json:"profile"`
	}
	if err == nil {
		err = DecodeStrict(raw, &file)
	}
	if err == nil && (strings.ContainsAny(file.Profile, `/\`) || file.Profile == "." || file.Profile == "..") {
		err = fmt.Errorf("profile %q is not a folder name", file.Profile)
	}
	if err == nil && file.Profile != "" {
		if info, statErr := os.Stat(filepath.Join(dir, profilesDir, file.Profile)); statErr != nil || !info.IsDir() {
			err = fmt.Errorf("no folder %s for profile %q", filepath.Join(profilesDir, file.Profile), file.Profile)
		}
	}
	if err != nil {
		logger.LogEvent("Profile", "Load", fmt.Sprintf("%s: %v: the server folder's files are read without a profile", profileFile, err), logger.LOG_LEVEL_ERROR)
		return ""
	}
	if file.Profile != "" {
		logger.LogEvent("Profile", "Load", fmt.Sprintf("profile %q: its files in %s replace the server folder's", file.Profile, filepath.Join(profilesDir, file.Profile)), logger.LOG_LEVEL_INFO)
	}
	return file.Profile
}

// ProfileDir is the active profile's folder, "" when there is none.
func ProfileDir() string {
	name := ProfileName()
	if name == "" {
		return ""
	}
	return filepath.Join(RegionDir(), "server", profilesDir, name)
}

// profileServerFilePath is the file to read for a piece of server content:
// the active profile's when it has one by that name, else the server
// folder's.
func profileServerFilePath(name string) string {
	if dir := ProfileDir(); dir != "" {
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return filepath.Join(RegionDir(), "server", name)
}

func init() { serverFilePathExt = profileServerFilePath }
