//go:build !core

package db

// The moments a database keeps, all of them moved back at once
// (game/local_gmday.go): what "a day goes by" means for everything that was
// saved with the time it happened at, or with the start of the day, the week
// or the month it counts for.
//
// Nothing here knows the tables: a column added later moves with the others.
// A moment is an integer (seconds since 1970) within momentSpan of now, in a
// column or inside a JSON value, in anything but an id.

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// momentSpan is how far from now a number still reads as a moment. The server
// keeps nothing dated further away that a day could change, and the closer the
// limits, the fewer other numbers fall between them.
const momentSpan = 2 * 365 * 24 * time.Hour

// momentRange is the numbers read as moments.
type momentRange struct{ first, last int64 }

func momentsAround(now time.Time) momentRange {
	return momentRange{now.Add(-momentSpan).Unix(), now.Add(momentSpan).Unix()}
}

func (r momentRange) holds(value int64) bool { return value >= r.first && value <= r.last }

// momentColumn is a column that holds moments, as numbers or inside JSON.
type momentColumn struct {
	table, name    string // quoted
	numbers, texts bool
}

// RewindMoments moves every moment the database keeps back by back, in one
// transaction. then runs before it ends, for what has to change along with it:
// if it fails, nothing moved.
func (store *Store) RewindMoments(ctx context.Context, now time.Time, back time.Duration, then func() error) (err error) {
	defer store.turn.take()()
	// on the connection itself: these statements run once, there is no use in
	// keeping them prepared
	tx, err := store.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if rollback := tx.Rollback(); rollback != nil && !errors.Is(rollback, sql.ErrTxDone) {
			err = errors.Join(err, rollback)
		}
	}()
	moments, seconds := momentsAround(now), int64(back/time.Second)
	columns, err := momentColumns(ctx, tx, moments)
	if err != nil {
		return err
	}
	for _, column := range columns {
		if err := column.rewind(ctx, tx, moments, seconds); err != nil {
			return fmt.Errorf("%s.%s: %w", column.table, column.name, err)
		}
	}
	if err := then(); err != nil {
		return err
	}
	return tx.Commit()
}

// isID tells the name of a column or a JSON field that holds an id.
func isID(name string) bool {
	return name == "id" || strings.HasSuffix(name, "_id") || strings.HasSuffix(name, "ID")
}

// momentColumns finds the columns that hold a moment now.
func momentColumns(ctx context.Context, tx *sql.Tx, moments momentRange) ([]momentColumn, error) {
	rows, err := tx.QueryContext(ctx, `SELECT m.name, p.name FROM sqlite_master m, pragma_table_info(m.name) p
		WHERE m.type = 'table' AND m.name NOT LIKE 'sqlite_%' ORDER BY m.name, p.cid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tables, names := []string{}, map[string][]string{}
	for rows.Next() {
		var table, name string
		if err := rows.Scan(&table, &name); err != nil {
			return nil, err
		}
		if isID(name) {
			continue
		}
		if len(names[table]) == 0 {
			tables = append(tables, table)
		}
		names[table] = append(names[table], name)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var found []momentColumn
	for _, table := range tables {
		in, err := momentColumnsOf(ctx, tx, moments, table, names[table])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", table, err)
		}
		found = append(found, in...)
	}
	return found, nil
}

// shortestMoment is the length of the shortest text with a moment in it: a list of one,
// [1234567890], and in the settings the moment alone (LentCopiesSince). Elsewhere a text
// of ten digits is a name or an id.
func shortestMoment(table string) int {
	if table == strconv.Quote("settings") {
		return len("1234567890")
	}
	return len("[1234567890]")
}

// momentColumnsOf is the columns of a table that hold a moment, read in a
// single pass over it.
func momentColumnsOf(ctx context.Context, tx *sql.Tx, moments momentRange, table string, names []string) ([]momentColumn, error) {
	columns := make([]momentColumn, len(names))
	var asked []string
	into := make([]any, 0, 2*len(names))
	for i, name := range names {
		column := &columns[i]
		column.table, column.name = strconv.Quote(table), strconv.Quote(name)
		asked = append(asked,
			fmt.Sprintf("coalesce(max(typeof(%[1]s) = 'integer' AND %[1]s BETWEEN %[2]d AND %[3]d), 0)", column.name, moments.first, moments.last),
			fmt.Sprintf("coalesce(max(typeof(%[1]s) IN ('text', 'blob') AND length(%[1]s) >= %[2]d), 0)", column.name, shortestMoment(column.table)))
		into = append(into, &column.numbers, &column.texts)
	}
	if err := tx.QueryRowContext(ctx, "SELECT "+strings.Join(asked, ", ")+" FROM "+strconv.Quote(table)).Scan(into...); err != nil {
		return nil, err
	}
	var found []momentColumn
	for _, column := range columns {
		if column.numbers || column.texts {
			found = append(found, column)
		}
	}
	return found, nil
}

func (c momentColumn) rewind(ctx context.Context, tx *sql.Tx, moments momentRange, seconds int64) error {
	if c.numbers {
		// in two steps, through negative numbers: in a key, a day can be where
		// the one after it has to go
		for _, change := range []string{
			fmt.Sprintf("UPDATE %[1]s SET %[2]s = %[3]d - %[2]s WHERE typeof(%[2]s) = 'integer' AND %[2]s BETWEEN %[4]d AND %[5]d",
				c.table, c.name, seconds, moments.first, moments.last),
			fmt.Sprintf("UPDATE %[1]s SET %[2]s = -%[2]s WHERE typeof(%[2]s) = 'integer' AND %[2]s BETWEEN %[3]d AND %[4]d",
				c.table, c.name, seconds-moments.last, seconds-moments.first),
		} {
			if _, err := tx.ExecContext(ctx, change); err != nil {
				return err
			}
		}
	}
	if !c.texts {
		return nil
	}
	return c.rewindJSON(ctx, tx, moments, seconds)
}

func (c momentColumn) rewindJSON(ctx context.Context, tx *sql.Tx, moments momentRange, seconds int64) error {
	rows, err := tx.QueryContext(ctx, fmt.Sprintf(
		"SELECT DISTINCT %[2]s FROM %[1]s WHERE typeof(%[2]s) IN ('text', 'blob') AND length(%[2]s) >= %[3]d", c.table, c.name, shortestMoment(c.table)))
	if err != nil {
		return err
	}
	defer rows.Close()
	type change struct{ from, to any }
	var changes []change
	for rows.Next() {
		// as it is kept, a string for a text and bytes for a blob: one is not
		// equal to the other, nor is it read back the same
		var kept any
		if err := rows.Scan(&kept); err != nil {
			return err
		}
		switch value := kept.(type) {
		case string:
			if moved, changed := rewindJSON([]byte(value), moments, seconds); changed {
				changes = append(changes, change{value, string(moved)})
			}
		case []byte:
			if moved, changed := rewindJSON(value, moments, seconds); changed {
				changes = append(changes, change{value, moved})
			}
		}
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	for _, change := range changes {
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("UPDATE %[1]s SET %[2]s = ? WHERE %[2]s = ?", c.table, c.name), change.to, change.from); err != nil {
			return err
		}
	}
	return nil
}

// rewindJSON moves the moments inside a JSON value, the rest of it as it was.
// Anything that isn't JSON is left alone.
func rewindJSON(raw []byte, moments momentRange, seconds int64) (moved []byte, changed bool) {
	if !json.Valid(raw) {
		return nil, false
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	copied := 0
	field := "" // the last text read: the name of the field a number is the value of
	for {
		token, err := decoder.Token()
		if err != nil {
			if !errors.Is(err, io.EOF) || !changed {
				return nil, false
			}
			return append(moved, raw[copied:]...), true
		}
		switch token := token.(type) {
		case string:
			field = token
		case json.Number:
			value, err := token.Int64()
			if err != nil || !moments.holds(value) || isID(field) {
				continue
			}
			end := int(decoder.InputOffset())
			moved = append(moved, raw[copied:end-len(token)]...)
			moved = strconv.AppendInt(moved, value-seconds, 10)
			copied, changed = end, true
		}
	}
}
