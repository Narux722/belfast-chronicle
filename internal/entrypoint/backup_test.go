package entrypoint

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/region"
)

// TestEngine_Backup: `belfast backup --to <folder>` leaves, with the database
// open by a server, the database in a single file that opens, the server's
// configurations with their subfolders and the binary; it does not overwrite
// a previous copy, and with --only-db it leaves the database alone.
func TestEngine_Backup(t *testing.T) {
	dir := t.TempDir()
	data := filepath.Join(dir, "data")
	t.Setenv("BELFAST_DATA", data)
	if err := region.Set("EN"); err != nil {
		t.Fatal(err)
	}
	for path, text := range map[string]string{
		"EN/server/one.json":         `{"enabled": true}`,
		"EN/server/overlay/two.json": `{"1": {}}`,
		"EN/ShareCfg/table.json":     `{}`,
	} {
		file := filepath.Join(data, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	base := filepath.Join(dir, "cache", "belfast.db")
	if err := os.MkdirAll(filepath.Dir(base), 0o755); err != nil {
		t.Fatal(err)
	}
	store, err := db.Open(base) // it stays open, as with the server running
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })

	destination := filepath.Join(dir, "copy")
	lines, err := runBackup(base, destination, false)
	if err != nil {
		t.Fatalf("%v (%v)", err, lines)
	}
	if len(lines) != 3 {
		t.Fatalf("the command said %d things, 3 expected: %v", len(lines), lines)
	}
	dup, err := sql.Open("sqlite", "file:"+filepath.Join(destination, "belfast.db")+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	var tables int
	err = dup.QueryRow("SELECT count(*) FROM sqlite_master WHERE type = 'table'").Scan(&tables)
	dup.Close()
	if err != nil || tables == 0 {
		t.Fatalf("the database copy does not open or is empty: %d tables, %v", tables, err)
	}
	for _, path := range []string{"server/one.json", "server/overlay/two.json"} {
		if _, err := os.Stat(filepath.Join(destination, filepath.FromSlash(path))); err != nil {
			t.Fatalf("%s is missing in the copy: %v", path, err)
		}
	}
	if _, err := os.Stat(filepath.Join(destination, "ShareCfg")); err == nil {
		t.Fatal("the copy took the game's tables: only the server's configurations go")
	}
	binaryPath, _ := os.Executable()
	if info, err := os.Stat(filepath.Join(destination, filepath.Base(binaryPath))); err != nil || info.Size() == 0 {
		t.Fatalf("the binary is missing in the copy: %v", err)
	}

	// one copy does not overwrite another
	if _, err := runBackup(base, destination, false); err == nil {
		t.Fatal("a second copy in the same folder did not fail")
	}

	single := filepath.Join(dir, "single")
	lines, err = runBackup(base, single, true)
	if err != nil || len(lines) != 1 {
		t.Fatalf("--only-db: %v, %v", err, lines)
	}
	logins, err := os.ReadDir(single)
	if err != nil || len(logins) != 1 || logins[0].Name() != "belfast.db" {
		t.Fatalf("--only-db left %v (%v)", logins, err)
	}
}
