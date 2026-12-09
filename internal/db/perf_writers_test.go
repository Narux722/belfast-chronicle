package db

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestPerf_SQL_WritersInRow: this process's transactions write one at a
// time, without stepping on each other: while one runs no other started, the
// loose writes wait their turn as well, and all end with the exact count.
func TestPerf_SQL_WritersInRow(t *testing.T) {
	store := openTest(t)
	ctx := context.Background()
	if _, err := store.Queries.db.ExecContext(ctx, `CREATE TABLE queue_test (id INTEGER PRIMARY KEY, value INTEGER)`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Queries.db.ExecContext(ctx, `INSERT INTO queue_test (id, value) VALUES (1, 0)`); err != nil {
		t.Fatal(err)
	}
	var inside, together atomic.Int32
	var group sync.WaitGroup
	errors := make(chan error, 64)
	for i := range 12 {
		group.Add(1)
		go func() {
			defer group.Done()
			for range 20 {
				if i%4 == 3 { // a loose write, outside a transaction
					if _, err := store.Queries.db.ExecContext(ctx, `UPDATE queue_test SET value = value + 1 WHERE id = 1`); err != nil {
						errors <- err
						return
					}
					continue
				}
				if err := store.InTx(ctx, func(tx *Queries) error {
					if inside.Add(1) > 1 {
						together.Add(1)
					}
					defer inside.Add(-1)
					_, err := tx.db.ExecContext(ctx, `UPDATE queue_test SET value = value + 1 WHERE id = 1`)
					return err
				}); err != nil {
					errors <- err
					return
				}
			}
		}()
	}
	group.Wait()
	close(errors)
	for err := range errors {
		t.Fatal(err)
	}
	if n := together.Load(); n != 0 {
		t.Errorf("%d times there were two transactions inside at once", n)
	}
	var value int
	if err := store.Queries.db.QueryRowContext(ctx, `SELECT value FROM queue_test WHERE id = 1`).Scan(&value); err != nil || value != 240 {
		t.Fatalf("value %d (%v), expected 240", value, err)
	}
}

// TestPerf_SQL_TurnNoWaitForAlways: a transaction started inside
// another can never get in (the outer one has the write lock). The turn does
// not leave it hanging: past its cap it goes on without it, and SQLite is the
// one that refuses it, as before.
func TestPerf_SQL_TurnNoWaitForAlways(t *testing.T) {
	if testing.Short() {
		t.Skip("waits for SQLite's lock cap (5 s)")
	}
	store := openTest(t)
	ctx := context.Background()
	if _, err := store.Queries.db.ExecContext(ctx, `CREATE TABLE queue_test (value INTEGER)`); err != nil {
		t.Fatal(err)
	}
	limitCap := turnWait
	turnWait = 200 * time.Millisecond
	defer func() { turnWait = limitCap }()
	start := time.Now()
	var errInside error
	err := store.InTx(ctx, func(tx *Queries) error {
		if _, err := tx.db.ExecContext(ctx, `INSERT INTO queue_test (value) VALUES (1)`); err != nil {
			return err
		}
		errInside = store.InTx(ctx, func(other *Queries) error {
			_, err := other.db.ExecContext(ctx, `INSERT INTO queue_test (value) VALUES (2)`)
			return err
		})
		return nil
	})
	if err != nil {
		t.Fatalf("the outer transaction: %v", err)
	}
	if errInside == nil {
		t.Error("a transaction inside another got in: SQLite had to refuse it")
	}
	if took := time.Since(start); took > 20*time.Second {
		t.Errorf("it took %s: the turn left it waiting too long", took)
	}
	var rows int
	if err := store.Queries.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM queue_test`).Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("%d rows (%v), expected only the outer one's", rows, err)
	}
}
