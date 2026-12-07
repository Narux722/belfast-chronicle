//go:build !core

package db

// Hand-written queries of the local (single-player) features: sqlc isn't
// installed here, so they live outside the generated files.

import "context"

// CountLockedShipsOfGroup counts the commander's locked ships of a ship
// group (template_id / 10: every star and retrofit of the same ship).
func (q *Queries) CountLockedShipsOfGroup(ctx context.Context, commanderID, group uint32) (int64, error) {
	var count int64
	err := q.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM ships WHERE commander_id = ? AND is_locked = 1 AND template_id / 10 = ?`,
		commanderID, group).Scan(&count)
	return count, err
}
