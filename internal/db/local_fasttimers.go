//go:build !core

package db

// Hand-written queries of the fast timers (local, single-player:
// internal/game/fasttimers.go); sqlc isn't installed here.

import "context"

// SetBuildTimes sets a build's duration and finish time (a build running at
// login shortened, its queued successors moved up).
func (q *Queries) SetBuildTimes(ctx context.Context, id, duration uint32, finishTime int64) error {
	_, err := q.db.ExecContext(ctx, `UPDATE builds SET duration = ?, finish_time = ? WHERE id = ?`, duration, finishTime, id)
	return err
}
