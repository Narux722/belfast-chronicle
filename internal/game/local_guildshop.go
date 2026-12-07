//go:build !core

package game

// The guild shop, larger (local). guildset store_goods_quantity puts 10 of
// the 21 guild_store goods in a stock (the ensured ones, the rest drawn by
// weight), each with its goods_purchase_limit (1 to 5). The client shows
// the stock SC_60034 sends and lets a goods be bought as many times as its
// count says (GuildGoods:CanPurchase / GetMaxCnt / CanPurchaseCnt read the
// server's count; goods_purchase_limit is only shown).
//
// With all_goods every guild_store goods is in each stock, by id; each can
// be bought purchase_multiplier times its goods_purchase_limit before the
// stock refreshes (shop_refresh.json's guild period).
//
// <data dir>/<region>/server/guild_shop.json (off without it):
//
//	{"enabled": true, "all_goods": true, "purchase_multiplier": 10}

import (
	"fmt"
	"maps"
	"slices"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

var guildShopPlus struct {
	on, allGoods bool
	multiplier   uint32
}

// loadGuildShopPlus reads server/guild_shop.json (off without it, or with an
// error in it: logged, the server starts anyway).
func loadGuildShopPlus() error {
	guildShopPlus.on, guildShopPlus.allGoods, guildShopPlus.multiplier = false, false, 1
	raw, err := gamedata.ServerFile("guild_shop.json")
	if err != nil || raw == nil {
		return err
	}
	file := struct {
		Enabled            bool   `json:"enabled"`
		AllGoods           bool   `json:"all_goods"`
		PurchaseMultiplier uint32 `json:"purchase_multiplier"`
	}{}
	if err := gamedata.DecodeStrict(raw, &file); err != nil {
		logger.WithFields("GuildShop").Warn(fmt.Sprintf("guild_shop.json: %v (off)", err))
		return nil
	}
	if !file.Enabled {
		logger.WithFields("GuildShop").Info("off")
		return nil
	}
	guildShopPlus.on, guildShopPlus.allGoods = true, file.AllGoods
	guildShopPlus.multiplier = max(file.PurchaseMultiplier, 1)
	logger.WithFields("GuildShop").Info(fmt.Sprintf("on: every goods in stock: %v (%d), purchase limits x%d", file.AllGoods, len(guildGoods), guildShopPlus.multiplier))
	return nil
}

// guildShopAllGoods is every guild_store goods, by id, when all_goods is on.
func guildShopAllGoods() ([]uint32, bool) {
	if !guildShopPlus.on || !guildShopPlus.allGoods {
		return nil, false
	}
	return slices.Sorted(maps.Keys(guildGoods)), true
}

// guildGoodsLimit is how many times goods can be bought from a stock.
func guildGoodsLimit(goods guildGoodsConfig) uint32 {
	if guildShopPlus.on {
		return goods.PurchaseLimit * guildShopPlus.multiplier
	}
	return goods.PurchaseLimit
}

// The layer comes in through the engine's extension points.
func init() {
	guildShopGoodsExt = guildShopAllGoods
	guildGoodsLimitExt = guildGoodsLimit
}
