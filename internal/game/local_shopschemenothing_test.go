//go:build !core

package game

import (
	"testing"
	"time"
)

// TestLocal_ShopScheme_NothingToDeliverIsNotSold: with the packs' delivery off (a broken
// free_packs.json) a pack the shop shows free is refused, and isn't counted as bought.
func TestLocal_ShopScheme_NothingToDeliverIsNotSold(t *testing.T) {
	state := shopScheme()
	if state == nil || len(state.pay) == 0 {
		t.Skip("the shop sells no real-money packs with this data")
	}
	on := freePacksOn
	freePacksOn = false
	t.Cleanup(func() { freePacksOn = on })
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now()).ID
	client := fakeClient(commander)
	for _, id := range state.pay {
		handled, res := game.shopSchemeCharge(client, id)
		if !handled || res == 0 {
			t.Errorf("the pack %d, with nothing to give: handled %t, result %d", id, handled, res)
		}
	}
	for _, list := range []uint32{payCountAll, payCountDay} {
		counts, err := game.DB.ActivityKeyList(t.Context(), commander, shopSchemeActivity, list)
		if err != nil {
			t.Fatal(err)
		}
		if len(counts) != 0 {
			t.Errorf("they were counted: %v", counts)
		}
	}
}
