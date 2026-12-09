package db

import (
	"os"
	"path/filepath"
	"testing"
)

// TestEngine_Closing: on closing, what was written moves from the write-ahead
// log to the database file, which is left alone, and on reopening it is all there.
func TestEngine_Closing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "belfast.db")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.conn.Exec("CREATE TABLE something (n INTEGER)"); err != nil {
		t.Fatal(err)
	}
	for n := 0; n < 200; n++ {
		if _, err := store.conn.Exec("INSERT INTO something VALUES (?)", n); err != nil {
			t.Fatal(err)
		}
	}
	if info, err := os.Stat(path + "-wal"); err != nil || info.Size() == 0 {
		t.Fatalf("before closing there is no write-ahead log (%v): the test tests nothing", err)
	}
	ocupada, err := store.Close()
	if err != nil || ocupada {
		t.Fatalf("cierre: ocupada %v, error %v", ocupada, err)
	}
	if info, err := os.Stat(path + "-wal"); err == nil && info.Size() != 0 {
		t.Fatalf("after closing %d bytes are left in the write-ahead log", info.Size())
	}
	other, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	var rows int
	if err := other.conn.QueryRow("SELECT count(*) FROM something").Scan(&rows); err != nil {
		t.Fatal(err)
	}
	other.Close()
	if rows != 200 {
		t.Fatalf("on reopening there are %d rows, 200 expected", rows)
	}
}
