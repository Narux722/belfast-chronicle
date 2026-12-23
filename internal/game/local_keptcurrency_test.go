//go:build !core

package game

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// TestLocal_KeptCurrency: the UR vouchers the missions of Turmoil in the Ninja
// Castle gave as virtual items come as the ones those missions pay now.
func TestLocal_KeptCurrency(t *testing.T) {
	for old, now := range keptCurrencies {
		if !currencyFaces()[old] {
			t.Errorf("%d isn't a currency's face", old)
		}
		// a mission pays the new one, and none the old
		tasks, err := gamedata.Table[struct {
			Award [][3]json.Number `json:"award_display"`
		}]("task_data_template")
		if err != nil {
			t.Fatal(err)
		}
		pays := 0
		for id := uint32(10000); id < 100000; id++ {
			for _, award := range tasks[id].Award {
				if award[0] == "8" && award[1] == json.Number(itoa(now)) {
					pays++
				}
				if award[0] == "8" && award[1] == json.Number(itoa(old)) {
					t.Errorf("mission %d still pays %d", id, old)
				}
			}
		}
		if pays == 0 {
			t.Errorf("no mission pays %d", now)
		}
		game := newGame(t)
		c := newTestCommander(t, game.DB, dayShop)
		inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddVirtualItem(old, 105) })
		inTx(t, game, c.ID, func(tx *Tx) error {
			_, err := tx.convertMysteryItems()
			return err
		})
		held, err := game.DB.AdminListVirtualItems(context.Background(), c.ID)
		if err != nil {
			t.Fatal(err)
		}
		have := map[uint32]uint32{}
		for _, row := range held {
			have[row.ItemID] = row.Amount
		}
		if have[now] != 105 || have[old] != 0 {
			t.Errorf("%d of %d and %d of %d, want 105 and none", have[now], now, have[old], old)
		}
	}
}
