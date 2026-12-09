package db

import (
	"context"
	"testing"
	"time"
)

// TestEngine_Panic_DoesNotLeaveTheTransactionOpen: a panic inside a
// transaction rolls it back. Without that it stayed open with the write lock
// taken, and each following transaction waited for the cap and failed: the
// server kept running without being able to save anything.
func TestEngine_Panic_DoesNotLeaveTheTransactionOpen(t *testing.T) {
	store := openTest(t)
	ctx := context.Background()
	if _, err := store.Queries.db.ExecContext(ctx, `CREATE TABLE panic_test (value TEXT)`); err != nil {
		t.Fatal(err)
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("the panic did not leave the transaction")
			}
		}()
		store.InTx(ctx, func(tx *Queries) error {
			if _, err := tx.db.ExecContext(ctx, `INSERT INTO panic_test (value) VALUES ('halfway')`); err != nil {
				t.Fatal(err)
			}
			panic("on purpose")
		})
	}()
	start := time.Now()
	if err := store.InTx(ctx, func(tx *Queries) error {
		_, err := tx.db.ExecContext(ctx, `INSERT INTO panic_test (value) VALUES ('whole')`)
		return err
	}); err != nil {
		t.Fatalf("the transaction after a panic: %v", err)
	}
	if took := time.Since(start); took > time.Second {
		t.Errorf("the transaction after waited %s: the lock was still taken", took)
	}
	var rows int
	var value string
	if err := store.Queries.db.QueryRowContext(ctx, `SELECT COUNT(*), MAX(value) FROM panic_test`).Scan(&rows, &value); err != nil || rows != 1 || value != "whole" {
		t.Fatalf("%d rows, %q (%v): what was written before the panic had to be rolled back", rows, value, err)
	}
}
