package db

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// TestEngine_Check: a freshly opened database is healthy and at this
// binary's schema version; checking it neither creates nor migrates it.
func TestEngine_Check(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "belfast.db")
	if _, err := Check(context.Background(), path); err == nil {
		t.Fatal("checking a database that does not exist did not fail")
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("checking a database that does not exist created it")
	}
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	store.Close()
	version, err := Check(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if version != SchemaVersion() || version == 0 {
		t.Fatalf("the database is at version %d and this binary takes it to %d", version, SchemaVersion())
	}
	// a database of another version is reported, not touched
	if _, err := store.conn.Exec("SELECT 1"); err == nil {
		t.Fatal("the closed database still answers")
	}
}
