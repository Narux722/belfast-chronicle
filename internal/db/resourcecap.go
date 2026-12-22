package db

// Hand-written queries of the engine: a resource or an item added up to a top.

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

// AddItemCapped gives the commander count of an item, up to top held: one
// already past it stays as it is, as the client leaves its bag.
func (q *Queries) AddItemCapped(ctx context.Context, commanderID, itemID, count, top uint32) error {
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO commander_items (commander_id, item_id, count) VALUES (?1, ?2, min(?3, ?4))
		ON CONFLICT (commander_id, item_id) DO UPDATE SET count = max(count, min(count + ?3, ?4))`,
		commanderID, itemID, count, top)
	return err
}
