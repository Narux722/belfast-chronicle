package game

// Tope mensual de Specialized Core.

import (
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestOracle_Ships_CapSpecializedCore: the type 20 virtual drop gives min(cap
// − the month's, amount) of the limit's item (model/vo/drop.lua, type 20,
// with gameset urpt_chapter_max [59010, 5000]) and counts it; the game reads
// the count from SC_15001.limit_list and sets it to 0 when the month changes
// (shopsproxy.lua).
func TestOracle_Ships_CapSpecializedCore(t *testing.T) {
	official(t)
	capOfCores(t, nil)
}

// capOfCores checks the monthly cap with a new commander; afterwards (if not
// nil) it goes on from that state, with the same helpers.
func capOfCores(t *testing.T, after func(give func(uint32) uint32, limit func(time.Time) uint32)) {
	t.Helper()
	if specializedCoreCap != [2]uint32{59010, 5000} || itemSpecializedCore != 59010 {
		t.Fatalf("urpt_chapter_max %v, item %d; client 9.3.397 has [59010, 5000]", specializedCoreCap, itemSpecializedCore)
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	ctx := t.Context()
	has := func() uint32 {
		items, err := game.DB.ListItems(ctx, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range items {
			if it.ItemID == itemSpecializedCore {
				return it.Count
			}
		}
		return 0
	}
	give := func(n uint32) uint32 {
		before := has()
		inTx(t, game, c.ID, func(tx *Tx) error {
			return tx.grantDrops([]*protobuf.DROPINFO{dropInfo(dropTypeVItem, vitemSpecializedCore, n)})
		})
		return has() - before
	}
	limit := func(now time.Time) uint32 {
		list, err := specializedCoreLimitList(ctx, game.DB.Queries, c.ID, now)
		if err != nil || len(list) != 1 || list[0].GetId() != 59010 {
			t.Fatalf("limit_list %v (%v)", list, err)
		}
		return list[0].GetCount()
	}
	for i, tc := range []struct{ asks, gives uint32 }{{4000, 4000}, {2000, 1000}, {500, 0}} {
		if got := give(tc.asks); got != tc.gives {
			t.Errorf("delivery %d (%d): %d were given, the client gives %d", i, tc.asks, got, tc.gives)
		}
	}
	if got := limit(time.Now()); got != 5000 {
		t.Errorf("limit_list: %d, expected 5000", got)
	}
	if got := limit(time.Now().AddDate(0, 1, 0)); got != 0 {
		t.Errorf("next month: %d, the game starts from 0", got)
	}
	if after != nil {
		after(give, limit)
	}
}
