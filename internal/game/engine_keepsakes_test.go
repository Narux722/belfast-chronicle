package game

import (
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
)

// TestEngine_Retrofit_KeepsakeTheSecondTime: a retrofit item had already, in the bag or
// on the ship, comes as its keepsake; the first time, as it is.
func TestEngine_Retrofit_KeepsakeTheSecondTime(t *testing.T) {
	game := newGame(t)
	give := func(commander, item uint32) uint32 {
		t.Helper()
		drops := configDrops([][]uint32{{dropTypeItem, item, 1}})
		inTx(t, game, commander, func(tx *Tx) error { return tx.grantDrops(drops) })
		return drops[0].GetId()
	}
	for item, keepsake := range retrofitKeepsakes {
		if !itemExists(keepsake) || len(keepsakeTransforms()[item]) != 1 {
			t.Fatalf("%d: keepsake %d, retrofits %v", item, keepsake, keepsakeTransforms()[item])
		}
		c := newTestCommander(t, game.DB, time.Now())
		if got := give(c.ID, item); got != item {
			t.Errorf("the first %d comes as %d", item, got)
		}
		if got := give(c.ID, item); got != keepsake {
			t.Errorf("the second %d comes as %d, want %d", item, got, keepsake)
		}
		fitted := newTestCommander(t, game.DB, time.Now())
		ship := transforms[keepsakeTransforms()[item][0]].ShipID[0][1]
		inTx(t, game, fitted.ID, func(tx *Tx) error {
			row, err := tx.AddShip(ship)
			if err != nil {
				return err
			}
			return tx.SetShipTransform(tx.ctx, db.SetShipTransformParams{ShipID: row.GetId(), TransformID: keepsakeTransforms()[item][0], Level: 1})
		})
		if got := give(fitted.ID, item); got != keepsake {
			t.Errorf("with the ship retrofitted, %d comes as %d, want %d", item, got, keepsake)
		}
	}
}
