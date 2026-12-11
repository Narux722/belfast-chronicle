//go:build !core

package game

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// shippedProfiles lists the profiles under server/profiles in the repo's
// data (the test copy moved the test profile's files to its server folder),
// each with the names of its files.
func shippedProfiles(t *testing.T) map[string][]string {
	t.Helper()
	root := filepath.Join(realData, "EN", "server", "profiles")
	dirs, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	profiles := map[string][]string{}
	for _, dir := range dirs {
		if !dir.IsDir() {
			continue
		}
		files, err := os.ReadDir(filepath.Join(root, dir.Name()))
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			if !file.IsDir() && strings.HasSuffix(file.Name(), ".json") {
				profiles[dir.Name()] = append(profiles[dir.Name()], file.Name())
			}
		}
	}
	if len(profiles) == 0 {
		t.Fatal("no profile under server/profiles")
	}
	return profiles
}

// TestLocal_Profiles_Shipped: every file of a shipped profile is one the
// server reads (a misnamed file would be ignored without a word), and the
// ones read at start load without an error with that profile's contents (a
// key the feature doesn't know would leave it off). The files read the first
// time they are used are checked by their features' own tests.
func TestLocal_Profiles_Shipped(t *testing.T) {
	known := map[string]localFeature{}
	for _, feature := range localFeatures() {
		known[feature.name] = feature
	}
	known["table_overrides.json"] = localFeature{name: "table_overrides.json"}
	for profile, files := range shippedProfiles(t) {
		sort.Strings(files)
		t.Run(profile, func(t *testing.T) {
			for _, name := range files {
				feature, ok := known[name]
				if !ok {
					t.Errorf("%s: not a file the server reads", name)
					continue
				}
				if feature.load == nil {
					continue
				}
				raw, err := os.ReadFile(filepath.Join(realData, "EN", "server", "profiles", profile, name))
				if err != nil {
					t.Fatal(err)
				}
				if err := withConfig(t, name, text(string(raw)), feature.load); err != nil {
					t.Errorf("%s: %v", name, err)
				}
			}
		})
	}
}

// profileConfig is a profile's file as the server reads it: the profile's
// own, else the server folder's.
func profileConfig(t *testing.T, profile, name string, into any) {
	t.Helper()
	path := filepath.Join(realData, "EN", "server", "profiles", profile, name)
	if _, err := os.Stat(path); err != nil {
		path = filepath.Join(realData, "EN", "server", name)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

// TestLocal_Profiles_PaidPacksDelivered: a profile whose shop sells
// real-money packs keeps their delivery on (free_packs.json): without it the
// game shows them free and the purchase gives nothing.
func TestLocal_Profiles_PaidPacksDelivered(t *testing.T) {
	for profile := range shippedProfiles(t) {
		var shop struct {
			Enabled  bool  `json:"enabled"`
			PayPacks *bool `json:"pay_packs"`
		}
		var packs struct {
			Enabled bool `json:"enabled"`
		}
		profileConfig(t, profile, "shop_scheme.json", &shop)
		profileConfig(t, profile, "free_packs.json", &packs)
		sells := shop.Enabled && (shop.PayPacks == nil || *shop.PayPacks)
		if sells && !packs.Enabled {
			t.Errorf("%s: the shop sells real-money packs and free_packs.json is off", profile)
		}
	}
}
