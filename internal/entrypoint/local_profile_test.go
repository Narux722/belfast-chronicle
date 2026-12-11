//go:build !core

package entrypoint

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
)

// TestLocal_Profile_Stamp: a database is stamped with the profile of its
// first start, and a start with another profile is refused.
func TestLocal_Profile_Stamp(t *testing.T) {
	store, err := db.Open(filepath.Join(t.TempDir(), "belfast.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := context.Background()
	if err := stampCheck(ctx, store.Queries, "custom"); err != nil {
		t.Fatalf("first start: %v", err)
	}
	if err := stampCheck(ctx, store.Queries, "custom"); err != nil {
		t.Fatalf("same profile: %v", err)
	}
	err = stampCheck(ctx, store.Queries, "vanilla")
	if err == nil || !strings.Contains(err.Error(), "profile use") {
		t.Fatalf("another profile: %v, want a refusal that says how to switch", err)
	}
}

// TestLocal_Profile_Use: use writes profile.json (or removes it for the
// base), backs the database up and moves its stamp; an unknown profile is
// refused before anything changes.
func TestLocal_Profile_Use(t *testing.T) {
	dir := t.TempDir()
	server := filepath.Join(dir, "server")
	if err := os.MkdirAll(filepath.Join(server, "profiles", "custom"), 0o755); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dir, "belfast.db")
	store, err := db.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := stampCheck(ctx, store.Queries, "vanilla"); err != nil {
		t.Fatal(err)
	}
	store.Close()
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	if _, err := useProfile(ctx, server, dbPath, "missing", now); err == nil {
		t.Fatal("an unknown profile was accepted")
	}
	if _, err := os.Stat(filepath.Join(server, "profile.json")); !os.IsNotExist(err) {
		t.Fatal("an unknown profile wrote profile.json")
	}
	backup, err := useProfile(ctx, server, dbPath, "custom", now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(backup); err != nil {
		t.Fatalf("the backup: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(server, "profile.json"))
	if err != nil || !strings.Contains(string(raw), `"custom"`) {
		t.Fatalf("profile.json: %q, %v", raw, err)
	}
	store, err = db.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := stampCheck(ctx, store.Queries, "custom"); err != nil {
		t.Fatalf("after use, the stamp: %v", err)
	}
	store.Close()
	if _, err := useProfile(ctx, server, dbPath, "vanilla", now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(server, "profile.json")); !os.IsNotExist(err) {
		t.Fatal("use vanilla left profile.json")
	}
}
