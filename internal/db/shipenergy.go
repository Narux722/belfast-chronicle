package db

// Hand-written query of the ships' morale recovery (game/shipmorale.go).

import "context"

// SetShipEnergy sets a ship's morale.
func (q *Queries) SetShipEnergy(ctx context.Context, commanderID, shipID, energy uint32) error {
	_, err := q.db.ExecContext(ctx, `UPDATE ships SET energy = ? WHERE id = ? AND commander_id = ?`, energy, shipID, commanderID)
	return err
}
