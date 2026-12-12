//go:build !core

package db

// Hand-written query of the local morale refill (game/infiniteresources.go).

import "context"

// RaiseShipEnergy brings every ship of the commander below energy up to it
// (morale is never lowered). It returns the ids of the ships changed.
func (q *Queries) RaiseShipEnergy(ctx context.Context, commanderID, energy uint32) ([]uint32, error) {
	rows, err := q.db.QueryContext(ctx,
		`UPDATE ships SET energy = ? WHERE commander_id = ? AND energy < ? RETURNING id`,
		energy, commanderID, energy)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []uint32
	for rows.Next() {
		var id uint32
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
