//go:build !core

package db

// Hand-written query of the rotation's shop (game/shopscheme.go,
// entrypoint/shopreset.go).

import (
	"context"
	"strings"
)

// resetShopChunk is how many shop ids one statement deletes: far under
// SQLite's limit on a statement's parameters.
const resetShopChunk = 500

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
	for start := 0; start < len(packIDs); start += resetShopChunk {
		chunk := packIDs[start:min(start+resetShopChunk, len(packIDs))]
		params := make([]any, 0, len(chunk)+len(args))
		for _, id := range chunk {
			params = append(params, id)
		}
		params = append(params, args...)
		marks := strings.TrimSuffix(strings.Repeat("?,", len(chunk)), ",")
		res, err = s.conn.ExecContext(ctx, "DELETE FROM commander_shop_purchases WHERE shop_id IN ("+marks+")"+where, params...)
		if err != nil {
			return pay, gift, err
		}
		n, _ := res.RowsAffected()
		gift += n
	}
	return pay, gift, nil
}
