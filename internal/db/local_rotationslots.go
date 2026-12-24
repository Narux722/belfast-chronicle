//go:build !core

package db

// Rotation slots (game/local_rotationswitch.go): the event state of a rotation
// the commander left is kept as a JSON value of the settings table until the
// rotation is the active one again. No schema change: rows are read and put
// back by column name, whatever the table.

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
)

// SlotRow is a table row, column -> value: integers as int64, texts as
// string, blobs as {"$bytes": base64}, nil for NULL.
type SlotRow = map[string]any

const slotBytesKey = "$bytes"

// slotChunk keeps an IN list under SQLite's parameter limit.
const slotChunk = 400

func slotPlaceholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

// HasTable tells whether the base has the table (an older base may lack one).
func (q *Queries) HasTable(ctx context.Context, table string) (bool, error) {
	var name string
	err := q.db.QueryRowContext(ctx, `SELECT name FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&name)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

// KeyColumns are the columns of the table's primary key.
func (q *Queries) KeyColumns(ctx context.Context, table string) ([]string, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT name FROM pragma_table_info(?) WHERE pk > 0 ORDER BY pk`, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, rows.Err()
}

// TakeRows reads the rows of table whose column is one of ids (and that pass
// keep, when given) and deletes them: they leave the live tables for a slot.
func (q *Queries) TakeRows(ctx context.Context, table, column string, ids []uint32, skip func(SlotRow) bool) ([]SlotRow, error) {
	var out []SlotRow
	for start := 0; start < len(ids); start += slotChunk {
		chunk := ids[start:min(start+slotChunk, len(ids))]
		args := make([]any, len(chunk))
		for i, id := range chunk {
			args[i] = id
		}
		rows, err := q.db.QueryContext(ctx, fmt.Sprintf(`SELECT rowid, * FROM %q WHERE %q IN (%s)`, table, column, slotPlaceholders(len(chunk))), args...)
		if err != nil {
			return nil, err
		}
		columns, err := rows.Columns()
		if err != nil {
			rows.Close()
			return nil, err
		}
		var rowids []any
		for rows.Next() {
			values := make([]any, len(columns))
			targets := make([]any, len(columns))
			for i := range values {
				targets[i] = &values[i]
			}
			if err := rows.Scan(targets...); err != nil {
				rows.Close()
				return nil, err
			}
			row := SlotRow{}
			for i, name := range columns[1:] {
				switch value := values[i+1].(type) {
				case []byte:
					row[name] = map[string]any{slotBytesKey: base64.StdEncoding.EncodeToString(value)}
				default:
					row[name] = value
				}
			}
			if skip != nil && skip(row) {
				continue
			}
			out = append(out, row)
			rowids = append(rowids, values[0])
		}
		// a read cut short must not delete the rows read so far as if they
		// were all of them
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
		for at := 0; at < len(rowids); at += slotChunk {
			part := rowids[at:min(at+slotChunk, len(rowids))]
			if _, err := q.db.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %q WHERE rowid IN (%s)`, table, slotPlaceholders(len(part))), part...); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// PutRows puts rows taken with TakeRows back into table, replacing a row
// with the same key that is there.
func (q *Queries) PutRows(ctx context.Context, table string, rows []SlotRow) error {
	for _, row := range rows {
		columns := make([]string, 0, len(row))
		args := make([]any, 0, len(row))
		for name, value := range row {
			columns = append(columns, fmt.Sprintf("%q", name))
			switch v := value.(type) {
			case map[string]any:
				text, _ := v[slotBytesKey].(string)
				raw, err := base64.StdEncoding.DecodeString(text)
				if err != nil {
					return fmt.Errorf("%s.%s: %w", table, name, err)
				}
				args = append(args, raw)
			case json.Number:
				// read with UseNumber: an integer of any size comes back exact
				if n, err := v.Int64(); err == nil {
					args = append(args, n)
				} else if f, err := v.Float64(); err == nil {
					args = append(args, f)
				} else {
					args = append(args, v.String())
				}
			case float64:
				// a JSON number: the base's integers come back whole
				if v == float64(int64(v)) {
					args = append(args, int64(v))
				} else {
					args = append(args, v)
				}
			default:
				args = append(args, v)
			}
		}
		query := fmt.Sprintf(`INSERT OR REPLACE INTO %q (%s) VALUES (%s)`, table, strings.Join(columns, ","), slotPlaceholders(len(columns)))
		if _, err := q.db.ExecContext(ctx, query, args...); err != nil {
			return fmt.Errorf("%s: %w", table, err)
		}
	}
	return nil
}

// ListChapterStateOwners are the commanders with a sortie under way.
func (q *Queries) ListChapterStateOwners(ctx context.Context) ([]uint32, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT commander_id FROM chapter_states`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []uint32
	for rows.Next() {
		var id uint32
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// LocalSettingKeys are the settings' keys that start with prefix.
func (q *Queries) LocalSettingKeys(ctx context.Context, prefix string) ([]string, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT key FROM settings WHERE substr(key, 1, ?) = ? ORDER BY key`, len(prefix), prefix)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var keys []string
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, err
		}
		keys = append(keys, key)
	}
	return keys, rows.Err()
}
