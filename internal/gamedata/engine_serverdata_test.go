package gamedata

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// dataFolder makes a data dir whose EN server folder has the files, for the
// test.
func dataFolder(t *testing.T, names []string) {
	t.Helper()
	dir := t.TempDir()
	server := filepath.Join(dir, "EN", "server")
	if err := os.MkdirAll(server, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(server, name), []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("BELFAST_DATA", dir)
}

// A folder kept from an earlier version lacks what this one brought, and that
// is told; a whole one, and the one of a region with hardly any content, aren't.
func TestEngine_Data_MissingServerContent(t *testing.T) {
	dataFolder(t, serverContent)
	if missing := MissingServerContent(); len(missing) != 0 {
		t.Errorf("a whole folder lacks %v", missing)
	}
	brought := []string{"companion_trust.json", "map_events.json", "map_spawns.json"}
	dataFolder(t, slices.DeleteFunc(slices.Clone(serverContent), func(name string) bool { return slices.Contains(brought, name) }))
	if missing := MissingServerContent(); !slices.Equal(missing, brought) {
		t.Errorf("a folder of an earlier version lacks %v, want %v", missing, brought)
	}
	dataFolder(t, []string{"new_commander.json"})
	if missing := MissingServerContent(); len(missing) != 0 {
		t.Errorf("a region with one file lacks %v", missing)
	}
}

// The list has every file of the EN folder that the code reads, and nothing
// that isn't there.
func TestEngine_Data_ServerContentListed(t *testing.T) {
	root := filepath.Join("..", "..")
	folder := filepath.Join(root, "data", "EN", "server")
	for _, name := range serverContent {
		if _, err := os.Stat(filepath.Join(folder, name)); err != nil {
			t.Errorf("listed and not in the folder: %v", err)
		}
	}
	sources, err := filepath.Glob(filepath.Join(root, "internal", "game", "*.go"))
	if err != nil || len(sources) == 0 {
		t.Fatalf("no sources: %v", err)
	}
	named := regexp.MustCompile(`"([a-z0-9_.]+\.(?:json|txtpb))"`)
	for _, path := range sources {
		if base := filepath.Base(path); strings.HasPrefix(base, "local_") || strings.HasSuffix(base, "_test.go") {
			continue
		}
		source, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, match := range named.FindAllStringSubmatch(string(source), -1) {
			if _, err := os.Stat(filepath.Join(folder, match[1])); err == nil && !slices.Contains(serverContent, match[1]) {
				t.Errorf("%s reads %s, which serverContent doesn't list", filepath.Base(path), match[1])
			}
		}
	}
}
