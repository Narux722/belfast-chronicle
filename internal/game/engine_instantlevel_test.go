package game

import (
	"context"
	"testing"
	"time"
)

// TestEngine_Drops_InstantCommanderLevel: an "Instant Commander Level N" item
// raises the commander to the start of its level, as the client does when it
// is given one (Player:addExpToLevel), and does nothing past it.
func TestEngine_Drops_InstantCommanderLevel(t *testing.T) {
	if len(packageLevels()) == 0 {
		t.Fatal("gameset package_lv lists no level")
	}
	game := newGame(t)
	for id, target := range packageLevels() {
		c := newTestCommander(t, game.DB, time.Now())
		given := func() (uint32, uint32) {
			t.Helper()
			inTx(t, game, c.ID, func(tx *Tx) error { return tx.grantDrops(configDrops([][]uint32{{dropTypeVItem, id, 1}})) })
			row, err := game.DB.GetCommander(context.Background(), c.ID)
			if err != nil {
				t.Fatal(err)
			}
			return row.Level, row.Exp
		}
		inTx(t, game, c.ID, func(tx *Tx) error { return addCommanderExp(tx, 7) })
		if level, exp := given(); level != target || exp != 0 {
			t.Errorf("%d: level %d and %d exp, not the start of level %d", id, level, exp, target)
		}
		inTx(t, game, c.ID, func(tx *Tx) error { return addCommanderExp(tx, commanderLevels[target].Exp+7) })
		if level, exp := given(); level != target+1 || exp != 7 {
			t.Errorf("%d: past its level, it left level %d and %d exp", id, level, exp)
		}
	}
}
