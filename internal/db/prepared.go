package db

// Prepared statements: every query the server runs is one of a fixed set of
// texts, and each run compiled its text again. The statement of a text is
// prepared once for the database and reused, also inside transactions
// (tx.StmtContext), where nearly every query of a request runs.
//
// The schema only changes in the migrations, which run when the database is
// opened, before any statement is prepared. A text that can't be prepared
// runs as it did, so its error is the one the query itself gives.

import (
	"context"
	"database/sql"
	"strings"
	"sync"
	"sync/atomic"
)

// maxStatements bounds the statements kept: the queries are some 1 400
// texts, but a few are written for the number of values they take (a list of
// ids) and would add a text for every length.
const maxStatements = 4096

// statements are the prepared statements of a database, by query text.
type statements struct {
	conn  *sql.DB
	bySQL sync.Map // query text -> *sql.Stmt
	count atomic.Int32
}

// of is the statement of a query text, nil for one that is not kept: it
// holds several statements, can't be prepared, or the statements kept are
// maxStatements already.
func (s *statements) of(ctx context.Context, query string) *sql.Stmt {
	if kept, ok := s.bySQL.Load(query); ok {
		return kept.(*sql.Stmt)
	}
	if s.count.Load() >= maxStatements || severalStatements(query) {
		return nil
	}
	stmt, err := s.conn.PrepareContext(ctx, query)
	if err != nil {
		return nil
	}
	if kept, loaded := s.bySQL.LoadOrStore(query, stmt); loaded {
		stmt.Close()
		return kept.(*sql.Stmt)
	}
	s.count.Add(1)
	return stmt
}

// severalStatements tells a text with more than one statement, which is left
// to run as it is.
func severalStatements(query string) bool {
	return strings.Contains(strings.TrimRight(query, "; \t\r\n"), ";")
}

// preparedDB runs the queries made outside a transaction. One that writes
// is a transaction of its own: it waits for its turn like the others
// (writers.go).
type preparedDB struct {
	stmts *statements
	turn  writeTurn
}

func (p preparedDB) ExecContext(ctx context.Context, query string, args ...interface{}) (sql.Result, error) {
	defer p.turn.take()()
	if stmt := p.stmts.of(ctx, query); stmt != nil {
		return stmt.ExecContext(ctx, args...)
	}
	return p.stmts.conn.ExecContext(ctx, query, args...)
}

func (p preparedDB) PrepareContext(ctx context.Context, query string) (*sql.Stmt, error) {
	return p.stmts.conn.PrepareContext(ctx, query)
}

func (p preparedDB) QueryContext(ctx context.Context, query string, args ...interface{}) (*sql.Rows, error) {
	if stmt := p.stmts.of(ctx, query); stmt != nil {
		return stmt.QueryContext(ctx, args...)
	}
	return p.stmts.conn.QueryContext(ctx, query, args...)
}

func (p preparedDB) QueryRowContext(ctx context.Context, query string, args ...interface{}) *sql.Row {
	if stmt := p.stmts.of(ctx, query); stmt != nil {
		return stmt.QueryRowContext(ctx, args...)
	}
	return p.stmts.conn.QueryRowContext(ctx, query, args...)
}

// preparedTx runs the queries of a transaction. A request repeats the same
// few queries many times: the statement bound to the transaction is kept for
// the next run of its text.
type preparedTx struct {
	stmts *statements
	tx    *sql.Tx
	mu    sync.Mutex
	bound map[string]*sql.Stmt
}

// of is the statement of a query text bound to the transaction, nil for a
// text that is not kept.
func (p *preparedTx) of(ctx context.Context, query string) *sql.Stmt {
	p.mu.Lock()
	defer p.mu.Unlock()
	if stmt, ok := p.bound[query]; ok {
		return stmt
	}
	stmt := p.stmts.of(ctx, query)
	if stmt == nil {
		return nil
	}
	if p.bound == nil {
		p.bound = map[string]*sql.Stmt{}
	}
	// closed with the transaction
	stmt = p.tx.StmtContext(ctx, stmt)
	p.bound[query] = stmt
	return stmt
}

func (p *preparedTx) ExecContext(ctx context.Context, query string, args ...interface{}) (sql.Result, error) {
	if stmt := p.of(ctx, query); stmt != nil {
		return stmt.ExecContext(ctx, args...)
	}
	return p.tx.ExecContext(ctx, query, args...)
}

func (p *preparedTx) PrepareContext(ctx context.Context, query string) (*sql.Stmt, error) {
	return p.tx.PrepareContext(ctx, query)
}

func (p *preparedTx) QueryContext(ctx context.Context, query string, args ...interface{}) (*sql.Rows, error) {
	if stmt := p.of(ctx, query); stmt != nil {
		return stmt.QueryContext(ctx, args...)
	}
	return p.tx.QueryContext(ctx, query, args...)
}

func (p *preparedTx) QueryRowContext(ctx context.Context, query string, args ...interface{}) *sql.Row {
	if stmt := p.of(ctx, query); stmt != nil {
		return stmt.QueryRowContext(ctx, args...)
	}
	return p.tx.QueryRowContext(ctx, query, args...)
}
