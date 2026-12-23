// Package db is belfast's SQLite storage. The schema lives in numbered
// migrations/*.sql files, the queries in queries/*.sql, compiled to Go by sqlc
// (`make sqlc`); everything else in this package but open.go and types.go
// (column types sqlc maps to) is generated.
package db

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"

	_ "modernc.org/sqlite"
)

//go:generate sqlc generate

//go:embed migrations/*.sql
var migrations embed.FS

// Store is the generated queries plus the connection they run on.
type Store struct {
	*Queries
	conn  *sql.DB
	stmts *statements // motor: the prepared statement of each query text (prepared.go)
	turn  writeTurn   // motor: one transaction at a time asks for the write lock (writers.go)
}

// motor: keptConnections is how many idle connections stay open. The default of
// database/sql is 2, so with more queries than that at once most of them
// opened the file again, read the schema and prepared their statement, and
// closed it all at the end. There is no limit to the connections in use: a
// query made while another one's rows are open needs a second connection,
// and with a limit it could wait for itself.
const keptConnections = 16

// Open opens (creating it if needed) the database at path and applies the
// migrations it hasn't seen yet. Transactions take the write lock when they
// begin (_txlock=immediate): two commanders' requests that read then write
// the same rows (a guild's) wait on busy_timeout instead of one failing on
// a stale snapshot.
func Open(path string) (*Store, error) {
	conn, err := sql.Open("sqlite", databaseURI(path, "_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(5000)&_txlock=immediate")) // motor: databaseURI (uri.go)
	if err != nil {
		return nil, err
	}
	conn.SetMaxIdleConns(keptConnections) // motor: kept open for the next queries
	if err := migrate(conn); err != nil {
		conn.Close()
		return nil, err
	}
	// motor: the queries run through a statement prepared once for their
	// text, the migrations being over (prepared.go)
	stmts := &statements{conn: conn}
	turn := newWriteTurn() // motor: writers.go
	return &Store{Queries: New(preparedDB{stmts, turn}), conn: conn, stmts: stmts, turn: turn}, nil
}

// InTx runs fn in a transaction, committed if fn returns nil.
func (store *Store) InTx(ctx context.Context, fn func(*Queries) error) error {
	defer store.turn.take()() // motor: in its turn, without SQLite's sleeps (writers.go)
	tx, err := store.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	// motor: a panic in fn must not leave the transaction open: it holds the
	// write lock, and every later writer would wait for it and fail
	ended := false
	defer func() {
		if !ended {
			tx.Rollback()
		}
	}()
	if err := fn(New(&preparedTx{stmts: store.stmts, tx: tx})); err != nil { // motor: prepared.go
		ended = true // motor: rolled back here
		tx.Rollback()
		return err
	}
	ended = true // motor: committed, or failed to
	return tx.Commit()
}

// migrate applies migrations/NNNN_*.sql in order, each in its own
// transaction, tracking the last applied number in PRAGMA user_version.
func migrate(conn *sql.DB) error {
	var version int
	if err := conn.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	names, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(names)
	for _, name := range names {
		number, err := strconv.Atoi(strings.SplitN(strings.TrimPrefix(name, "migrations/"), "_", 2)[0])
		if err != nil {
			return fmt.Errorf("migration %s: name must start with its number", name)
		}
		if number <= version {
			continue
		}
		script, err := migrations.ReadFile(name)
		if err != nil {
			return err
		}
		tx, err := conn.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(string(script)); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %s: %w", name, err)
		}
		// PRAGMA doesn't take parameters
		if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", number)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}
