package game

import (
	"time"
)

// The cruise shop: the shop page of the cruise pass screen
// (WorldCruiseShopPage), which sells the ship skins and the gear skins of
// past passes for gems. Its goods are shop_template rows of two genres of
// their own, bought like any other with CS_16001 (ShoppingCommand, which adds
// what drop_list brings):
//
//   - cruise_skin: a ship skin (type 6, effect_args the skin), limit_args
//     {"time", 1};
//   - cruise_gearskin: a gear skin (type 9, effect_args the skin),
//     limit_args {"time", 9}, all in one group of 4 purchases a month
//     (group, group_limit, group_type 3).
//
// The limit of "time" is not a number of purchases: the client offers a good
// while the commander owns fewer than that of it, however they were got
// (CommonCommodity.canPurchase, Goods.TYPE_CRUISE: getLimitCount less
// Drop:getOwnedCount). The server checks the same. The page opens at a pass
// level the client reads from its own tables; nothing is sent for it.
// [client 9.3.397: model/vo/shop/cruiseshop.lua,
// model/vo/shop/commodity/commoncommodity.lua,
// view/activity/worldcruise/pages/worldcruiseshoppage.lua,
// controller/command/shop/shoppingcommand.lua]

const (
	genreCruiseSkin     = "cruise_skin"
	genreCruiseGearSkin = "cruise_gearskin"
)

// canBuyCruiseGoods tells whether the commander may buy count of a cruise
// shop row: one at a time, a skin the tables know, and fewer of it owned than
// the row's limit.
func (tx *Tx) canBuyCruiseGoods(goods shopGoods, count uint32, now time.Time) error {
	if count != 1 {
		return refusal{"the cruise shop sells one at a time", resultFailed}
	}
	owned := uint32(0)
	switch {
	case goods.Genre == genreCruiseSkin && goods.Type == shopTypeSkin:
		if _, ok := shipSkins[goods.target]; !ok {
			return refusal{"not a ship skin", resultFailed}
		}
		skins, err := ownedSkins(tx.ctx, tx.Queries, tx.commanderID, now)
		if err != nil {
			return err
		}
		if end, ok := skins[goods.target]; ok && end == 0 {
			owned = 1
		}
	case goods.Genre == genreCruiseGearSkin && goods.Type == dropTypeEquipSkin:
		if _, ok := equipSkins[goods.target]; !ok {
			return refusal{"not a gear skin", resultFailed}
		}
		rows, err := tx.ListEquipSkins(tx.ctx, tx.commanderID)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if row.SkinID == goods.target {
				owned = row.Count
			}
		}
	default:
		return refusal{"not a cruise shop row", resultFailed}
	}
	if goods.times > 0 && owned >= goods.times {
		return refusal{"owns as many as the row allows", resultFailed}
	}
	return nil
}
