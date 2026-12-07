package game

// The restaurants' sell price buffs (motor, buff audit of 2026-12-06: the
// island's buffs "que todos apliquen sus efectos"). The client prices a
// dish with them (IslandRestaurantPage:FlushAssistants and CaclGroupPrice:
// floor(order_price × factor × count × (1 + event + Σ price%)), the % from
// IslandBuffHelper.GetManageSellPriceBuffs) and shows that estimate; belfast
// paid without them. The buffs are the assistants' SHIP_MANAGE_SELL_PRICE
// (601) skill effects and running statuses and the island's
// GLOBAL_MANAGE_SELL_PRICE (603) ones (the skills of the characters in
// global_buff.forever_list, IslandGlobalBuffAgency), whose type_use
// [[restaurants], value] lists the restaurant.

import (
	"encoding/json"
	"slices"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// IslandBuffType.SHIP_MANAGE_SELL_PRICE
const islandBuffShipManageSellPrice = 601

// restaurantBuffValue is a buff's value for a restaurant: type_use[2] when
// type_use[1] lists it, 0 otherwise.
func restaurantBuffValue(id, restaurant uint32) float64 {
	var use []json.RawMessage
	if json.Unmarshal(islandBuffs[id].TypeUse, &use) != nil || len(use) < 2 {
		return 0
	}
	var places []uint32
	var value float64
	if json.Unmarshal(use[0], &places) != nil || json.Unmarshal(use[1], &value) != nil || !slices.Contains(places, restaurant) {
		return 0
	}
	return value
}

// restaurantPricePercent is Σ of the sell price buffs of a restaurant's
// opening with these assistants, in %.
func (state *islandState) restaurantPricePercent(assistants []*protobuf.PB_ISLAND_SHIP, restaurant uint32, now time.Time) float64 {
	total := 0.0
	for _, ship := range assistants {
		config := islandShipConfigs[ship.GetId()]
		for _, id := range config.skillEffects(ship) {
			if islandBuffs[id].BuffType == islandBuffShipManageSellPrice {
				total += restaurantBuffValue(id, restaurant)
			}
		}
		for _, status := range ship.GetBuffList() {
			if islandBuffs[status.GetId()].BuffType == islandBuffShipManageSellPrice && statusValid(status, now) {
				total += restaurantBuffValue(status.GetId(), restaurant)
			}
		}
	}
	ships := map[uint32]*protobuf.PB_ISLAND_SHIP{}
	for _, ship := range state.public().GetShipSys().GetShipList() {
		ships[ship.GetId()] = ship
	}
	for _, id := range state.private().GetGlobalBuff().GetForeverList() {
		ship := ships[id]
		if ship == nil {
			continue
		}
		for _, effect := range islandShipConfigs[id].skillEffects(ship) {
			if islandBuffs[effect].BuffType == islandBuffGlobalManageSellPrice {
				total += restaurantBuffValue(effect, restaurant)
			}
		}
	}
	return total
}
