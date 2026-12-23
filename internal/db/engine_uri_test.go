package db

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// TestEngine_DB_PathWithSigns: a database is the file its path says, also in a
// folder with signs that a URI reads. With a # it was the path up to there.
func TestEngine_DB_PathWithSigns(t *testing.T) {
	for _, name := range []string{"plain", "number #2", "100% real", "a%20b"} {
		dir := filepath.Join(t.TempDir(), name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "belfast.db")
		store, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		commander, err := store.CreateCommander(context.Background(), CreateCommanderParams{AccountID: 1, Name: name})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := store.Close(); err != nil {
			t.Error(err)
		}
		if _, err := os.Stat(path); err != nil {
			t.Errorf("%q: %v", name, err)
		}
		store, err = Open(path)
		if err != nil {
			t.Fatal(err)
		}
		if kept, err := store.GetCommander(context.Background(), commander.ID); err != nil || kept.Name != name {
			t.Errorf("%q has %q (%v)", name, kept.Name, err)
		}
		store.Close()
	}
}
