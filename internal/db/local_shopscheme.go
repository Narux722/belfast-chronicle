//go:build !core

package db

// Hand-written query of the rotation's shop (game/shopscheme.go,
// entrypoint/shopreset.go).

import (
	"context"
	"strconv"
	"strings"
)

// ResetShopPurchases forgets the packs bought: the real-money pack counts
// (commander_activity_key_values of activity 990000001) and the purchases of
// the shop_template rows packIDs. commanderID 0 is every commander.
func (s *Store) ResetShopPurchases(ctx context.Context, commanderID uint32, packIDs []uint32) (pay, gift int64, err error) {
	where, args := "", []any{}
	if commanderID > 0 {
		where, args = " AND commander_id = ?", []any{commanderID}
	}
	res, err := s.conn.ExecContext(ctx, "DELETE FROM commander_activity_key_values WHERE activity_id = 990000001"+where, args...)
	if err != nil {
		return 0, 0, err
	}
	pay, _ = res.RowsAffected()
	if len(packIDs) == 0 {
		return pay, 0, nil
	}
	ids := make([]string, len(packIDs))
	for i, id := range packIDs {
		ids[i] = strconv.FormatUint(uint64(id), 10)
	}
	res, err = s.conn.ExecContext(ctx, "DELETE FROM commander_shop_purchases WHERE shop_id IN ("+strings.Join(ids, ",")+")"+where, args...)
	if err != nil {
		return pay, 0, err
	}
	gift, _ = res.RowsAffected()
	return pay, gift, nil
}
