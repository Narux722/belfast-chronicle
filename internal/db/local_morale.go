//go:build !core

package db

// Hand-written query of the local morale refill (game/infiniteresources.go).

import "context"

// RaiseShipEnergy brings every ship of the commander below energy up to it
// (morale is never lowered). It returns the ships changed.
func (q *Queries) RaiseShipEnergy(ctx context.Context, commanderID, energy uint32) (int64, error) {
	result, err := q.db.ExecContext(ctx,
		`UPDATE ships SET energy = ? WHERE commander_id = ? AND energy < ?`,
		energy, commanderID, energy)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}
