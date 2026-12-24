package game

import (
	"slices"
	"testing"
	"time"
)

// TestEngine_Street_Draw: the general shop sells ten different goods of its
// list, three of them on sale (between 90 % and 10 % of the price), no gear
// skin box among them; the stock stays the same until a refresh, a manual
// refresh draws another, and a commander's stock isn't another's.
func TestEngine_Street_Draw(t *testing.T) {
	if len(streetPool()) < streetGoodsNum*3 {
		t.Fatalf("the list holds %d goods", len(streetPool()))
	}
	for _, id := range streetPool() {
		if itemTypes()[shopTemplate[id].target] == itemTypeGearSkinBox {
			t.Fatalf("%d, a gear skin box, is in the list", id)
		}
	}
	next := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	stock := streetDraw(1, 0, next)
	if len(stock) != streetGoodsNum {
		t.Fatalf("%d goods, expected %d", len(stock), streetGoodsNum)
	}
	sale, ids := 0, []uint32{}
	for _, goods := range stock {
		if !slices.Contains(streetPool(), goods[0]) || slices.Contains(ids, goods[0]) {
			t.Errorf("%d: not in the list or twice", goods[0])
		}
		ids = append(ids, goods[0])
		if goods[1] < 100 {
			sale++
			if goods[1] < 10 || goods[1]%10 != 0 {
				t.Errorf("%d at %d %%", goods[0], goods[1])
			}
		}
	}
	if sale > streetSpecialGoods {
		t.Errorf("%d goods on sale, at most %d", sale, streetSpecialGoods)
	}
	if again := streetDraw(1, 0, next); !slices.Equal(again, stock) {
		t.Error("the same refresh drew another stock")
	}
	if manual := streetDraw(1, 1, next); slices.Equal(manual, stock) {
		t.Error("a manual refresh kept the stock")
	}
	if other := streetDraw(2, 0, next); slices.Equal(other, stock) {
		t.Error("another commander got the same stock")
	}
	if later := streetDraw(1, 0, next.Add(6*time.Hour)); slices.Equal(later, stock) {
		t.Error("the next refresh kept the stock")
	}
	discounted := 0
	for seed := range uint32(300) {
		for _, goods := range streetDraw(seed, 0, next) {
			if goods[1] < 100 {
				discounted++
			}
		}
	}
	if discounted != 300*streetSpecialGoods {
		t.Errorf("%d goods on sale in 300 draws, expected %d", discounted, 300*streetSpecialGoods)
	}
}

// TestEngine_StreetDraw_Sale: while a sale of the general shop runs every good drawn
// takes part in the discounts, and only the usual ones after it.
func TestEngine_StreetDraw_Sale(t *testing.T) {
	const sale = 30048
	discounted := func() int {
		n := 0
		for _, goods := range streetDraw(1, 0, time.Now().Add(time.Hour)) {
			if goods[1] < 100 {
				n++
			}
		}
		return n
	}
	before := discounted()
	t.Run("on", func(t *testing.T) {
		openTestActivity(t, sale, activityTypeStreetSale)
		if got := discounted(); got <= streetSpecialGoods || got <= before {
			t.Errorf("%d goods at a discount in the sale, %d without it", got, before)
		}
	})
	if got := discounted(); got != before {
		t.Errorf("%d goods at a discount after the sale, %d before", got, before)
	}
}
