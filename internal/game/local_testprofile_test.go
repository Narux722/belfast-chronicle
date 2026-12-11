//go:build !core

package game

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// The layer's tests run with a profile laid into the data copy: the test
// profile in testdata/profile, the one they were written against (a fixed
// copy: an installation's own profiles never change what the tests see),
// unless BELFAST_TEST_PROFILE names one of the data's ("vanilla": the server
// folder alone).
func init() {
	prepareTestData = func(dir string) error {
		return writeTestProfile(dir, os.Getenv("BELFAST_TEST_PROFILE"))
	}
}

// testProfileDir is the test profile, a fixed copy kept with the tests.
const testProfileDir = "testdata/profile"

// writeTestProfile lays profile name (the test profile when empty) into the
// copy's server folder. The copy then has no profile.json and reads like a
// server folder of its own, where the tests write their files (withConfig):
// the profile's files replace the folder's and its table rules join the
// folder's, as the server joins them.
func writeTestProfile(dir, name string) error {
	server := filepath.Join(dir, "EN", "server")
	if err := os.Remove(filepath.Join(server, "profile.json")); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if name == "vanilla" {
		return nil
	}
	profile := testProfileDir
	if name != "" {
		profile = filepath.Join(server, "profiles", name)
	}
	entries, err := os.ReadDir(profile)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(profile, entry.Name()))
		if err != nil {
			return err
		}
		if entry.Name() == "table_overrides.json" {
			if raw, err = joinTestRules(filepath.Join(server, entry.Name()), raw); err != nil {
				return err
			}
		}
		if err := os.WriteFile(filepath.Join(server, entry.Name()), raw, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// joinTestRules is the folder's table_overrides.json with a profile's rules
// joined: a named one takes the place of the folder's rule of that name (or
// drops it, when disabled), the others go after the folder's.
func joinTestRules(folderFile string, profileRaw []byte) ([]byte, error) {
	raw, err := os.ReadFile(folderFile)
	if err != nil {
		return nil, err
	}
	var folder, profile map[string]json.RawMessage
	if err := json.Unmarshal(raw, &folder); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(profileRaw, &profile); err != nil {
		return nil, err
	}
	nameOf := func(rule map[string]any) string {
		if name, ok := rule["name"].(string); ok {
			return name
		}
		comment, _ := rule["comment"].(string)
		if strings.HasPrefix(comment, "[") {
			if end := strings.Index(comment, "] "); end > 1 {
				return comment[1:end]
			}
		}
		return ""
	}
	for table, added := range profile {
		if strings.HasPrefix(table, "_") {
			continue
		}
		var rules, more []map[string]any
		if folder[table] != nil {
			if err := json.Unmarshal(folder[table], &rules); err != nil {
				return nil, err
			}
		}
		if err := json.Unmarshal(added, &more); err != nil {
			return nil, err
		}
		for _, rule := range more {
			name, disabled := nameOf(rule), rule["disabled"] == true
			at := -1
			for i, old := range rules {
				if name != "" && nameOf(old) == name {
					at = i
				}
			}
			switch {
			case at >= 0 && disabled:
				rules = append(rules[:at], rules[at+1:]...)
			case at >= 0:
				rules[at] = rule
			case !disabled:
				rules = append(rules, rule)
			}
		}
		if folder[table], err = json.Marshal(rules); err != nil {
			return nil, err
		}
	}
	return json.Marshal(folder)
}
