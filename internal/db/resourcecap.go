package db

// Hand-written queries of the engine: a resource added up to a top.

import "context"

// AddResourceCapped gives the commander amount of a player_resource, leaving
// at most top: what is held becomes min(held + amount, top), so an amount
// already past the top comes down to it, as the client's Player:addResources
// does with what it is given.
func (q *Queries) AddResourceCapped(ctx context.Context, commanderID, resourceID, amount, top uint32) error {
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO commander_resources (commander_id, resource_id, amount) VALUES (?1, ?2, min(?3, ?4))
		ON CONFLICT (commander_id, resource_id) DO UPDATE SET amount = min(amount + ?3, ?4)`,
		commanderID, resourceID, amount, top)
	return err
}
