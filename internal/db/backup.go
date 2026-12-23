package db

import (
	"context"
	"database/sql"
	"fmt"
	"os"
)

// A copy of the database made while the server runs.

// Backup writes a copy of the database at source into target, a new file,
// as it was at one moment. The server may be running: SQLite's VACUUM INTO
// reads a snapshot, so a transaction is in the copy whole or not at all, and
// it leaves a single file without a write-ahead log. No migration is
// applied to source: a newer binary can copy the database of an older
// server. The copy is checked (PRAGMA integrity_check) before Backup returns
// its size.
func Backup(ctx context.Context, source, target string) (int64, error) {
	if _, err := os.Stat(source); err != nil {
		return 0, err
	}
	if _, err := os.Stat(target); err == nil {
		return 0, fmt.Errorf("%s exists already", target)
	}
	conn, err := sql.Open("sqlite", databaseURI(source, "_pragma=busy_timeout(5000)"))
	if err != nil {
		return 0, err
	}
	_, err = conn.ExecContext(ctx, "VACUUM INTO ?", target)
	conn.Close()
	if err != nil {
		return 0, fmt.Errorf("copying %s: %w", source, err)
	}
	check, err := sql.Open("sqlite", databaseURI(target, "mode=ro"))
	if err != nil {
		return 0, err
	}
	defer check.Close()
	var result string
	if err := check.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&result); err != nil {
		return 0, fmt.Errorf("checking %s: %w", target, err)
	}
	if result != "ok" {
		return 0, fmt.Errorf("the copy %s is damaged: %s", target, result)
	}
	info, err := os.Stat(target)
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}
