package db

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
)

func openTest(t *testing.T) *Store {
	t.Helper()
	store, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.conn.Close() })
	return store
}

// saved says how many prepared statements the database keeps and whether one
// is that text's.
func saved(store *Store, text string) (int, bool) {
	_, this := store.stmts.bySQL.Load(text)
	return int(store.stmts.count.Load()), this
}

// TestPerf_SQL_StatementsPrepared: the queries run through a statement
// prepared once per text, outside and inside a transaction, and give the
// same as without it: a transaction sees what it wrote and leaves nothing if
// rolled back, the statements serve all the following transactions without
// piling up, they keep working after a schema change, a text with several
// statements runs whole without being kept and one that cannot be prepared
// gives the query's error.
func TestPerf_SQL_StatementsPrepared(t *testing.T) {
	store := openTest(t)
	ctx := context.Background()
	q := store.Queries
	const (
		insertStmt = `INSERT INTO perf_test (value) VALUES (?)`
		countSQL   = `SELECT COUNT(*) FROM perf_test`
		listStmt   = `SELECT id, value FROM perf_test WHERE id > ? ORDER BY id`
	)
	countRows := func(db DBTX) int {
		t.Helper()
		var n int
		if err := db.QueryRowContext(ctx, countSQL).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if _, err := q.db.ExecContext(ctx, `CREATE TABLE perf_test (id INTEGER PRIMARY KEY, value TEXT)`); err != nil {
		t.Fatal(err)
	}
	before, _ := saved(store, insertStmt)
	for i := range 50 {
		if _, err := q.db.ExecContext(ctx, insertStmt, fmt.Sprint("row ", i)); err != nil {
			t.Fatal(err)
		}
	}
	if n, this := saved(store, insertStmt); !this || n != before+1 {
		t.Fatalf("the same text 50 times: %d statements kept (there were %d), the text's: %v", n, before, this)
	}
	if n := countRows(q.db); n != 50 {
		t.Fatalf("%d rows, expected 50", n)
	}
	rows, err := q.db.QueryContext(ctx, listStmt, 45)
	if err != nil {
		t.Fatal(err)
	}
	var ids []int
	for rows.Next() {
		var id int
		var value string
		if err := rows.Scan(&id, &value); err != nil {
			t.Fatal(err)
		}
		if value != fmt.Sprint("row ", id-1) {
			t.Errorf("row %d: %q", id, value)
		}
		ids = append(ids, id)
	}
	if err := rows.Close(); err != nil || fmt.Sprint(ids) != "[46 47 48 49 50]" {
		t.Fatalf("list: %v (%v)", ids, err)
	}

	// a transaction sees what it wrote, with the same texts, and rolled back leaves nothing
	undo := errors.New("deshacer")
	err = store.InTx(ctx, func(tx *Queries) error {
		for range 3 {
			if _, err := tx.db.ExecContext(ctx, insertStmt, "in the transaction"); err != nil {
				return err
			}
		}
		if n := countRows(tx.db); n != 53 {
			t.Errorf("inside the transaction: %d rows, expected 53", n)
		}
		return undo
	})
	if !errors.Is(err, undo) {
		t.Fatal(err)
	}
	if n := countRows(q.db); n != 50 {
		t.Fatalf("after the rollback: %d rows, expected 50", n)
	}

	// many transactions with the same texts: the statements do not pile up
	stable, _ := saved(store, insertStmt)
	for i := range 300 {
		if err := store.InTx(ctx, func(tx *Queries) error {
			if _, err := tx.db.ExecContext(ctx, insertStmt, "another"); err != nil {
				return err
			}
			if n := countRows(tx.db); n != 51+i {
				t.Errorf("transaction %d: %d rows", i, n)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	if n, _ := saved(store, insertStmt); n != stable {
		t.Errorf("300 transactions left %d statements kept, there were %d", n, stable)
	}

	// a schema change: the kept statements keep working
	if _, err := q.db.ExecContext(ctx, `ALTER TABLE perf_test ADD COLUMN extra INTEGER NOT NULL DEFAULT 7`); err != nil {
		t.Fatal(err)
	}
	if _, err := q.db.ExecContext(ctx, insertStmt, "after the change"); err != nil {
		t.Fatalf("the kept statement after a schema change: %v", err)
	}
	if n := countRows(q.db); n != 351 {
		t.Fatalf("%d rows, expected 351", n)
	}

	// several statements in one text: they all run and the text is not kept
	const two = `INSERT INTO perf_test (value) VALUES ('a'); INSERT INTO perf_test (value) VALUES ('b')`
	if _, err := q.db.ExecContext(ctx, two); err != nil {
		t.Fatal(err)
	}
	if err := store.InTx(ctx, func(tx *Queries) error {
		_, err := tx.db.ExecContext(ctx, two)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if n := countRows(q.db); n != 355 {
		t.Errorf("two statements in one text, outside and inside a transaction: %d rows, expected 355", n)
	}
	if _, this := saved(store, two); this {
		t.Error("a text with two statements was kept")
	}

	// a text that cannot be prepared: the query's error, and it is not kept
	const bad = `SELECT nothing FROM missing_table WHERE id = ?`
	if _, err := q.db.ExecContext(ctx, bad, 1); err == nil {
		t.Error("a query to a table that does not exist gave no error")
	}
	var nothing int
	if err := q.db.QueryRowContext(ctx, bad, 1).Scan(&nothing); err == nil {
		t.Error("a query to a table that does not exist gave no error (one row)")
	}
	if err := store.InTx(ctx, func(tx *Queries) error {
		_, err := tx.db.QueryContext(ctx, bad, 1)
		return err
	}); err == nil {
		t.Error("a query to a table that does not exist gave no error (in a transaction)")
	}
	if _, this := saved(store, bad); this {
		t.Error("a text that cannot be prepared was kept")
	}
	// and the database keeps working after those errors
	if n := countRows(q.db); n != 355 {
		t.Errorf("after the errors: %d rows", n)
	}
}

// TestPerf_SQL_PreparedAtOnce: reads and transactions at once through the
// same kept statements give the exact count.
func TestPerf_SQL_PreparedAtOnce(t *testing.T) {
	store := openTest(t)
	ctx := context.Background()
	if _, err := store.Queries.db.ExecContext(ctx, `CREATE TABLE perf_test (id INTEGER PRIMARY KEY, value TEXT)`); err != nil {
		t.Fatal(err)
	}
	const (
		insertStmt = `INSERT INTO perf_test (value) VALUES (?)`
		countSQL   = `SELECT COUNT(*) FROM perf_test`
	)
	var group sync.WaitGroup
	errors := make(chan error, 16)
	for range 16 {
		group.Add(1)
		go func() {
			defer group.Done()
			for range 25 {
				if err := store.InTx(ctx, func(tx *Queries) error {
					if _, err := tx.db.ExecContext(ctx, insertStmt, "x"); err != nil {
						return err
					}
					var n int
					return tx.db.QueryRowContext(ctx, countSQL).Scan(&n)
				}); err != nil {
					errors <- err
					return
				}
				var n int
				if err := store.Queries.db.QueryRowContext(ctx, countSQL).Scan(&n); err != nil {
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
	var n int
	if err := store.Queries.db.QueryRowContext(ctx, countSQL).Scan(&n); err != nil || n != 400 {
		t.Fatalf("%d rows (%v), expected 400", n, err)
	}
}

// TestPerf_SQL_CapOfStatements: the kept statements have a cap, for the texts
// written for the number of values they carry; past the cap a new text runs
// anyway, without being kept.
func TestPerf_SQL_CapOfStatements(t *testing.T) {
	store := openTest(t)
	ctx := context.Background()
	initial, _ := saved(store, "")
	for i := initial; i < maxStatements+10; i++ {
		var one int
		if err := store.Queries.db.QueryRowContext(ctx, fmt.Sprintf("SELECT %d", i)).Scan(&one); err != nil || one != i {
			t.Fatalf("text %d: %d, %v", i, one, err)
		}
	}
	if n, _ := saved(store, ""); n != maxStatements {
		t.Fatalf("%d statements kept, the cap is %d", n, maxStatements)
	}
}

// BenchmarkPerf_SQL_WritersAtOnce: short transactions that write, from four
// places at once, like a client's requests and the server's background work.
// The time is that of one transaction.
func BenchmarkPerf_SQL_WritersAtOnce(b *testing.B) {
	store, err := Open(filepath.Join(b.TempDir(), "test.db"))
	if err != nil {
		b.Fatal(err)
	}
	defer store.conn.Close()
	ctx := context.Background()
	if _, err := store.Queries.db.ExecContext(ctx, `CREATE TABLE perf_test (id INTEGER PRIMARY KEY, value INTEGER)`); err != nil {
		b.Fatal(err)
	}
	if _, err := store.Queries.db.ExecContext(ctx, `INSERT INTO perf_test (id, value) VALUES (1, 0)`); err != nil {
		b.Fatal(err)
	}
	b.SetParallelism(4)
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			if err := store.InTx(ctx, func(tx *Queries) error {
				_, err := tx.db.ExecContext(ctx, `UPDATE perf_test SET value = value + 1 WHERE id = 1`)
				return err
			}); err != nil {
				b.Error(err)
				return
			}
		}
	})
}
