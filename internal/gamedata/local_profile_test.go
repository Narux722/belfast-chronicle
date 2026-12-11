//go:build !core

package gamedata

import (
	"os"
	"path/filepath"
	"testing"
)

// profileRoot makes a data dir of its own (ProfileName keeps one answer per
// server folder) and returns its server folder.
func profileRoot(t *testing.T) string {
	t.Helper()
	t.Setenv("BELFAST_DATA", filepath.Join(t.TempDir(), "data"))
	return filepath.Join(RegionDir(), "server")
}

func writeProfileFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readServerFile(t *testing.T, name string) string {
	t.Helper()
	raw, err := ServerFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// TestLocal_ProfileServerFile: without profile.json the server folder's file
// is read; with a profile, its file wins and the ones it lacks come from the
// folder; a profile.json naming a missing folder, or a broken one, leaves no
// profile.
func TestLocal_ProfileServerFile(t *testing.T) {
	t.Run("no profile", func(t *testing.T) {
		server := profileRoot(t)
		writeProfileFile(t, filepath.Join(server, "a.json"), "base")
		writeProfileFile(t, filepath.Join(server, profilesDir, "custom", "a.json"), "profile")
		if got := readServerFile(t, "a.json"); got != "base" {
			t.Fatalf("without profile.json: %q", got)
		}
		if ProfileName() != "" || ProfileDir() != "" {
			t.Fatalf("without profile.json: profile %q", ProfileName())
		}
	})
	t.Run("profile", func(t *testing.T) {
		server := profileRoot(t)
		writeProfileFile(t, filepath.Join(server, "a.json"), "base a")
		writeProfileFile(t, filepath.Join(server, "b.json"), "base b")
		writeProfileFile(t, filepath.Join(server, profilesDir, "custom", "a.json"), "profile a")
		writeProfileFile(t, filepath.Join(server, profileFile), `{"_comment": "a note", "profile": "custom"}`)
		if got := readServerFile(t, "a.json"); got != "profile a" {
			t.Fatalf("a file of the profile: %q", got)
		}
		if got := readServerFile(t, "b.json"); got != "base b" {
			t.Fatalf("a file the profile lacks: %q", got)
		}
		if got := readServerFile(t, "c.json"); got != "" {
			t.Fatalf("a file neither has: %q", got)
		}
		if ProfileName() != "custom" {
			t.Fatalf("profile %q", ProfileName())
		}
	})
	t.Run("missing folder", func(t *testing.T) {
		server := profileRoot(t)
		writeProfileFile(t, filepath.Join(server, "a.json"), "base")
		writeProfileFile(t, filepath.Join(server, profileFile), `{"profile": "nowhere"}`)
		if got := readServerFile(t, "a.json"); got != "base" || ProfileName() != "" {
			t.Fatalf("a profile without its folder: %q, profile %q", got, ProfileName())
		}
	})
	t.Run("broken file", func(t *testing.T) {
		server := profileRoot(t)
		writeProfileFile(t, filepath.Join(server, profilesDir, "custom", "a.json"), "profile")
		writeProfileFile(t, filepath.Join(server, profileFile), `{"profle": "custom"}`)
		if ProfileName() != "" {
			t.Fatalf("a mistyped key: profile %q", ProfileName())
		}
	})
	t.Run("not a folder name", func(t *testing.T) {
		server := profileRoot(t)
		writeProfileFile(t, filepath.Join(server, profileFile), `{"profile": "../other"}`)
		if ProfileName() != "" {
			t.Fatalf("a path as the name: profile %q", ProfileName())
		}
	})
}

// TestLocal_ProfileRulesMerge: a profile rule named like one of the folder's
// takes its place (a disabled one drops it), the others go after the
// folder's in the profile's order, and a table only the profile has is kept.
func TestLocal_ProfileRulesMerge(t *testing.T) {
	server := profileRoot(t)
	writeProfileFile(t, filepath.Join(server, overridesFile), `{
		"_comment": "the folder's",
		"gameset": [
			{"name": "oil cap", "keys": ["max_oil"], "set": {"key_value": 999999}},
			{"keys": ["max_gold"], "set": {"key_value": 9999999}},
			{"name": "test only", "keys": ["buy_oil_limit"], "set": {"key_value": 99}},
			{"comment": "[tagged] a rule named in its comment", "keys": ["max_level"], "set": {"key_value": 1}}
		],
		"shop_template": [{"ids": [1], "set": {"price": 1}}]
	}`)
	profile := filepath.Join(server, profilesDir, "custom", overridesFile)
	writeProfileFile(t, profile, `{
		"gameset": [
			{"keys": ["max_gold"], "set": {"key_value": 2000000}},
			{"name": "oil cap", "keys": ["max_oil"], "set": {"key_value": 80000}},
			{"name": "test only", "disabled": true},
			{"name": "tagged", "disabled": true}
		],
		"user_level": [{"set": {"max_oil": 60000}}]
	}`)
	merged := mergeProfileRules(readRulesFile(filepath.Join(server, overridesFile), true), readRulesFile(profile, true))

	value := func(rule namedRule) string {
		return string(rule.Set["key_value"])
	}
	gameset := merged["gameset"]
	if len(gameset) != 5 {
		t.Fatalf("gameset: %d rules, 5 expected", len(gameset))
	}
	if !gameset[3].Disabled || gameset[3].Name != "tagged" {
		t.Fatalf("a rule named in its comment is replaced by name: %+v", gameset[3])
	}
	if gameset[0].Name != "oil cap" || value(gameset[0]) != "80000" {
		t.Fatalf("the named rule is replaced in place: %+v", gameset[0])
	}
	if value(gameset[1]) != "9999999" || value(gameset[4]) != "2000000" {
		t.Fatalf("an unnamed rule goes after the folder's: %s, %s", value(gameset[1]), value(gameset[4]))
	}
	if !gameset[2].Disabled || gameset[2].Name != "test only" {
		t.Fatalf("a disabled named rule takes the place of the folder's: %+v", gameset[2])
	}
	if len(merged["shop_template"]) != 1 || len(merged["user_level"]) != 1 {
		t.Fatalf("tables of one side only: %d, %d", len(merged["shop_template"]), len(merged["user_level"]))
	}
}

// TestLocal_ProfileRulesStrict: a rule with a key no rule has (a typo) leaves
// its table out, as for the folder's file.
func TestLocal_ProfileRulesStrict(t *testing.T) {
	server := profileRoot(t)
	path := filepath.Join(server, overridesFile)
	writeProfileFile(t, path, `{
		"gameset": [{"nmae": "oil cap", "keys": ["max_oil"], "set": {"key_value": 1}}],
		"user_level": [{"name": "caps", "set": {"max_oil": 60000}}]
	}`)
	rules := readRulesFile(path, false)
	if _, ok := rules["gameset"]; ok {
		t.Fatalf("a mistyped key should leave the table out")
	}
	if len(rules["user_level"]) != 1 || rules["user_level"][0].Name != "caps" {
		t.Fatalf("the other table: %+v", rules["user_level"])
	}
}

// TestLocal_ProfileRuleCommentName: "[<name>] " at the head of a comment
// names the rule; anything else does not.
func TestLocal_ProfileRuleCommentName(t *testing.T) {
	for comment, want := range map[string]string{
		"[test-gold-cap] The game's gold cap": "test-gold-cap",
		"[x] y":                               "x",
		"no tag":                              "",
		"[] empty":                            "",
		"[two words] no":                      "",
		"[unclosed tag":                       "",
		"[tag]no space":                       "",
	} {
		if got := commentName(comment); got != want {
			t.Errorf("%q: %q, %q expected", comment, got, want)
		}
	}
}

// TestLocal_ProfileReadersFollowIt: what the layer reads and writes outside
// ServerFile (the rotation, the unlocked events, the deleted events) takes
// its path from ServerFilePath, so a profile's file wins there too, and a
// file the profile lacks comes from the server folder.
func TestLocal_ProfileReadersFollowIt(t *testing.T) {
	server := profileRoot(t)
	writeProfileFile(t, filepath.Join(server, RotationFile), "base")
	writeProfileFile(t, filepath.Join(server, EventUnlockFile), "base")
	writeProfileFile(t, filepath.Join(server, profilesDir, "custom", RotationFile), "profile")
	writeProfileFile(t, filepath.Join(server, profileFile), `{"profile": "custom"}`)
	if got, want := RotationPath(), filepath.Join(server, profilesDir, "custom", RotationFile); got != want {
		t.Errorf("the rotation: %s, want the profile's %s", got, want)
	}
	if got, want := ServerFilePath(EventUnlockFile), filepath.Join(server, EventUnlockFile); got != want {
		t.Errorf("a file the profile lacks: %s, want the folder's %s", got, want)
	}
}

