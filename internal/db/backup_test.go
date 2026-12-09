package db

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestEngine_CopyInHot: a copy made while another connection writes nonstop
// opens, passes the integrity check and is of a single moment: each
// transaction (two rows that go together) is whole or absent. On closing,
// the database is left in a single file, without a pending write-ahead log.
func TestEngine_CopyInHot(t *testing.T) {
	dir := t.TempDir()
	origin := filepath.Join(dir, "belfast.db")
	store, err := Open(origin)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.conn.Exec("CREATE TABLE burst_rows (batch_no INTEGER NOT NULL, part_no INTEGER NOT NULL)"); err != nil {
		t.Fatal(err)
	}

	// the burst: each transaction puts both parts of a batch
	var stop atomic.Bool
	var batches atomic.Int64
	var writer sync.WaitGroup
	writer.Add(1)
	go func() {
		defer writer.Done()
		for batch := int64(1); !stop.Load(); batch++ {
			err := store.InTx(context.Background(), func(q *Queries) error {
				for part := 1; part <= 2; part++ {
					if _, err := q.db.ExecContext(context.Background(), "INSERT INTO burst_rows (batch_no, part_no) VALUES (?, ?)", batch, part); err != nil {
						return err
					}
				}
				return nil
			})
			if err != nil {
				t.Errorf("the burst failed at batch %d: %v", batch, err)
				return
			}
			batches.Store(batch)
		}
	}()
	for batches.Load() < 20 { // the copy starts with the burst running
		time.Sleep(time.Millisecond)
	}
	before := batches.Load()
	dup := filepath.Join(dir, "copy", "belfast.db")
	if err := os.MkdirAll(filepath.Dir(dup), 0o755); err != nil {
		t.Fatal(err)
	}
	tam, err := Backup(context.Background(), origin, dup)
	after := batches.Load()
	stop.Store(true)
	writer.Wait()
	if err != nil {
		t.Fatal(err)
	}
	if tam <= 0 {
		t.Fatalf("the copy is %d bytes", tam)
	}

	read, err := sql.Open("sqlite", "file:"+dup+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer read.Close()
	var rows, batchCount, maxBatch int64
	if err := read.QueryRow("SELECT count(*), count(DISTINCT batch_no), coalesce(max(batch_no), 0) FROM burst_rows").Scan(&rows, &batchCount, &maxBatch); err != nil {
		t.Fatal(err)
	}
	if rows != 2*batchCount {
		t.Fatalf("the copy has %d rows of %d batches: a batch was left halfway", rows, batchCount)
	}
	if batchCount != maxBatch {
		t.Fatalf("the copy has %d batches and the largest is %d: batches from the middle are missing", batchCount, maxBatch)
	}
	// it is of a moment between the start and the end of the copy
	if maxBatch < before || maxBatch > after+1 {
		t.Fatalf("the copy reaches batch %d; at the start there were %d and at the end %d", maxBatch, before, after)
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		if _, err := os.Stat(dup + suffix); err == nil {
			t.Fatalf("the copy left a file %s: it must be a single file", suffix)
		}
	}

	// one copy does not overwrite another
	if _, err := Backup(context.Background(), origin, dup); err == nil {
		t.Fatal("a second copy on the same file did not fail")
	}

	// closing leaves the database in a single file
	ocupada, err := store.Close()
	if err != nil || ocupada {
		t.Fatalf("cierre: ocupada %v, error %v", ocupada, err)
	}
	if info, err := os.Stat(origin + "-wal"); err == nil && info.Size() != 0 {
		t.Fatalf("after closing %d bytes are left in the write-ahead log", info.Size())
	}
	// and it opens again with everything written
	other, err := Open(origin)
	if err != nil {
		t.Fatal(err)
	}
	var total int64
	if err := other.conn.QueryRow("SELECT count(DISTINCT batch_no) FROM burst_rows").Scan(&total); err != nil {
		t.Fatal(err)
	}
	other.Close()
	if total != batches.Load() {
		t.Fatalf("on reopening there are %d batches and %d were written", total, batches.Load())
	}
}

// TestEngine_CopyWithoutMigrate: the copy applies no migrations to the
// source database, so a newer binary can copy the database of an older
// server that is running.
func TestEngine_CopyWithoutMigrate(t *testing.T) {
	dir := t.TempDir()
	origin := filepath.Join(dir, "old.db")
	conn, err := sql.Open("sqlite", "file:"+origin+"?_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec("CREATE TABLE something (n INTEGER); INSERT INTO something VALUES (7)"); err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	dup := filepath.Join(dir, "copy.db")
	if _, err := Backup(context.Background(), origin, dup); err != nil {
		t.Fatal(err)
	}
	var version, tables int
	if err := conn.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRow("SELECT count(*) FROM sqlite_master WHERE type = 'table'").Scan(&tables); err != nil {
		t.Fatal(err)
	}
	if version != 0 || tables != 1 {
		t.Fatalf("the source database changed: version %d, %d tables", version, tables)
	}
	if _, err := Backup(context.Background(), filepath.Join(dir, "missing.db"), filepath.Join(dir, "other.db")); err == nil {
		t.Fatal("copying a database that does not exist did not fail")
	}
	if _, err := os.Stat(filepath.Join(dir, "missing.db")); err == nil {
		t.Fatal("copying a database that does not exist created it")
	}
}
