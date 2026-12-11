package game

import (
	"maps"
	"slices"
	"testing"
)

// TestEngine_Auction_FallbackItemRepeats: a lot that draws no item gets the
// lowest rarity's first item, the same in every draw (it used to be the
// first pool in a map's order, which changes from one run to the next).
func TestEngine_Auction_FallbackItemRepeats(t *testing.T) {
	if len(auction.byRarity) == 0 {
		t.Fatal("auction_collection: no item loaded")
	}
	lowest := slices.Min(slices.Collect(maps.Keys(auction.byRarity)))
	want := auction.byRarity[lowest][0]
	// a value of 0 and no rarity to draw from: nothing is added
	session := auctionSessionConfig{values: []auctionValueRange{{lo: 0, hi: 0, weight: 1}}}
	for range 50 {
		if ids := drawAuctionItems(session); len(ids) != 1 || ids[0] != want {
			t.Fatalf("the lot with nothing drawn has %v, [%d] expected", ids, want)
		}
	}
}
