package db

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Check opens the database at path without migrating it and runs SQLite's
// quick check. It returns the schema version the database is at (the number
// of its last migration).
func Check(ctx context.Context, path string) (int, error) {
	if _, err := os.Stat(path); err != nil {
		return 0, err
	}
	conn, err := sql.Open("sqlite", databaseURI(path, "_pragma=busy_timeout(5000)"))
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	var result string
	if err := conn.QueryRowContext(ctx, "PRAGMA quick_check").Scan(&result); err != nil {
		return 0, err
	}
	if result != "ok" {
		return 0, fmt.Errorf("damaged: %s", result)
	}
	var version int
	err = conn.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version)
	return version, err
}

// SchemaVersion is the schema version this binary brings a database to: the
// number of its last migration.
func SchemaVersion() int {
	last := 0
	names, _ := migrations.ReadDir("migrations")
	for _, entry := range names {
		if number, err := strconv.Atoi(strings.SplitN(entry.Name(), "_", 2)[0]); err == nil && number > last {
			last = number
		}
	}
	return last
}
