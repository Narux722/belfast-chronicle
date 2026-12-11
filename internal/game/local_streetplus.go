//go:build !core

package game

// The general (supply) shop's stock, larger (local). The engine draws 10
// goods each refresh (streetDraw), each sold once, while shop_template has
// 131 different goods of genre shopping_street: skill
// books, gear parts, tech packs, food, Wisdom Cubes and one Gear Skin Box
// per past event (Neptune, Kizuna AI, Hololive, Atelier Ryza...). The client
// shows whatever SC_22102 lists, with no date of its own to check
// (ShoppingStreet:Ctor, StreetShopPage), and lets each good be bought as many
// times as its buy_count says (BaseCommodity:canPurchase, buyCount > 0).
//
// With all_goods every one of them is in stock, the gold-priced row of each
// (the cheapest per unit when there are several), plus the running street
// activities' goods (streetActivityGoods) and extra_goods; without it, the
// engine's draw and extra_goods. Each can be bought "purchases" times
// between two refreshes (shop_refresh.json's street period).
//
// <data dir>/<region>/server/street_shop.json (off without it):
//
//	{"enabled": true, "all_goods": true, "purchases": 20, "extra_goods": []}

import (
	"fmt"
	"slices"
	"sort"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

var streetPlus struct {
	on        bool
	purchases uint32
	stock     [][2]uint32 // all_goods: shop_template id, discount
	extra     []uint32    // extra_goods
}

// loadStreetShop reads server/street_shop.json (off without it, or with an
// error in it: logged, the server starts anyway). It runs after the shop
// tables are loaded.
func loadStreetShop() error {
	streetPlus.on, streetPlus.purchases, streetPlus.stock, streetPlus.extra = false, 1, nil, nil
	raw, err := gamedata.ServerFile("street_shop.json")
	if err != nil || raw == nil {
		return err
	}
	file := struct {
		Enabled    bool     `json:"enabled"`
		AllGoods   bool     `json:"all_goods"`
		Purchases  uint32   `json:"purchases"`
		ExtraGoods []uint32 `json:"extra_goods"`
	}{}
	if err := gamedata.DecodeStrict(raw, &file); err != nil {
		logger.WithFields("StreetShop").Warn(fmt.Sprintf("street_shop.json: %v (off)", err))
		return nil
	}
	if !file.Enabled {
		logger.WithFields("StreetShop").Info("off")
		return nil
	}
	var stock [][2]uint32
	if file.AllGoods {
		stock = allStreetGoods()
	}
	var extra []uint32
	for _, id := range file.ExtraGoods {
		if _, ok := shopTemplate[id]; !ok {
			logger.WithFields("StreetShop").Warn(fmt.Sprintf("street_shop.json: extra goods %d isn't a shop_template row, left out", id))
			continue
		}
		extra = append(extra, id)
	}
	streetPlus.on, streetPlus.stock, streetPlus.extra = true, stock, extra
	streetPlus.purchases = max(file.Purchases, 1)
	logger.WithFields("StreetShop").Info(fmt.Sprintf("on: %d goods in the general shop (0: the drawn ten), %d extra, each %d times per refresh", len(stock), len(extra), streetPlus.purchases))
	return nil
}

// allStreetGoods is one shop_template row per good of genre shopping_street
// (same drop type and id): the gold-priced one, the cheapest per unit when
// there are several; another currency's when none is in gold. Sorted by id.
func allStreetGoods() [][2]uint32 {
	type key struct{ kind, target uint32 }
	best := map[key]uint32{}
	perUnit := func(goods shopGoods) float64 {
		return float64(goods.ResourceNum) / float64(max(goods.Num, 1))
	}
	better := func(a, b shopGoods) bool { // a better than b
		aGold, bGold := a.ResourceType == ResourceGold, b.ResourceType == ResourceGold
		if aGold != bGold {
			return aGold
		}
		return perUnit(a) < perUnit(b)
	}
	for id, goods := range shopTemplate {
		if goods.Genre != genreShoppingStreet || goods.target == 0 {
			continue
		}
		k := key{goods.Type, goods.target}
		if current, ok := best[k]; !ok || better(goods, shopTemplate[current]) || (!better(shopTemplate[current], goods) && id < current) {
			best[k] = id
		}
	}
	var stock [][2]uint32
	for _, id := range best {
		stock = append(stock, [2]uint32{id, 100})
	}
	sort.Slice(stock, func(i, j int) bool { return stock[i][0] < stock[j][0] })
	return stock
}

// streetStock is the general shop's stock at now: street_shop.json's goods
// (all_goods) or the engine's draw, with the running street activities' goods
// and extra_goods.
func streetStock(commanderID, flashes uint32, now time.Time) [][2]uint32 {
	if !streetPlus.on {
		return streetGoodsAt(commanderID, flashes, now)
	}
	var stock [][2]uint32
	if streetPlus.stock == nil {
		stock = streetGoodsAt(commanderID, flashes, now)
	} else {
		stock = slices.Clone(streetPlus.stock)
		for _, goods := range streetActivityGoods(now) {
			if !slices.ContainsFunc(stock, func(have [2]uint32) bool { return have[0] == goods[0] }) {
				stock = append(stock, goods)
			}
		}
	}
	for _, id := range streetPlus.extra {
		if !slices.ContainsFunc(stock, func(have [2]uint32) bool { return have[0] == id }) {
			stock = append(stock, [2]uint32{id, 100})
		}
	}
	return stock
}

// streetPurchaseLimit is how many times each good can be bought between
// two refreshes.
func streetPurchaseLimit() uint32 {
	if streetPlus.on {
		return streetPlus.purchases
	}
	return 1
}

// The layer comes in through the engine's extension points.
func init() {
	streetStockExt = streetStock
	streetPurchaseLimitExt = streetPurchaseLimit
}
