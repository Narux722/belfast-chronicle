//go:build !core

package db

// Hand-written queries of the shop refresh (local, single-player:
// internal/game/shoprefresh.go); sqlc isn't installed here.

import "context"

// ListShopPurchasesCounting is ListShopPurchases with each row's
// expires_at: the purchases still counting at now (none expired), so the
// ones bought before a shop's period was shortened can be told apart.
func (q *Queries) ListShopPurchasesCounting(ctx context.Context, commanderID uint32, now int64) ([]CommanderShopPurchase, error) {
	rows, err := q.db.QueryContext(ctx,
		`SELECT commander_id, shop_id, expires_at, count FROM commander_shop_purchases
		WHERE commander_id = ? AND (expires_at = 0 OR expires_at > ?) ORDER BY shop_id, expires_at`,
		commanderID, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []CommanderShopPurchase
	for rows.Next() {
		var i CommanderShopPurchase
		if err := rows.Scan(&i.CommanderID, &i.ShopID, &i.ExpiresAt, &i.Count); err != nil {
			return nil, err
		}
		items = append(items, i)
	}
	return items, rows.Err()
}

// ListShopGroupPurchasesCounting is ListShopGroupPurchases with each row's
// expires_at.
func (q *Queries) ListShopGroupPurchasesCounting(ctx context.Context, commanderID uint32, now int64) ([]CommanderShopGroupPurchase, error) {
	rows, err := q.db.QueryContext(ctx,
		`SELECT commander_id, group_id, expires_at, count FROM commander_shop_group_purchases
		WHERE commander_id = ? AND (expires_at = 0 OR expires_at > ?) ORDER BY group_id, expires_at`,
		commanderID, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []CommanderShopGroupPurchase
	for rows.Next() {
		var i CommanderShopGroupPurchase
		if err := rows.Scan(&i.CommanderID, &i.GroupID, &i.ExpiresAt, &i.Count); err != nil {
			return nil, err
		}
		items = append(items, i)
	}
	return items, rows.Err()
}
