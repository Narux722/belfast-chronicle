package game

// How much a restaurant sells (engine, 2026-12-22). The client counts it for
// each dish and shows the range as its estimate
// (IslandRestaurantPage:CaclBaseSaleCnt and FlushEstimate): the dish's appeal
// (manage_influence, more with the day's event), times the assistants' Business
// and the dish's second attribute (sub_attribute: the attribute, its weight),
// each by the grade they have (island_chara_att manage_effect), times the
// restaurant's rank, plus one of the rank's random_range. BWIKI's page of the
// island says the same of the rank ("a coefficient, over 1.6, of what sells").

import (
	"math"
	"math/rand/v2"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// IslandShipAttr.MANAGE_KEY
const islandAttrManage = 5

// manageFactors is the assistants' effect on a restaurant's sales by an
// attribute (IslandRestaurantPage.CaclShipAttrFactors).
func manageFactors(assistants []*protobuf.PB_ISLAND_SHIP, attribute uint32) float64 {
	total := 0.0
	for _, ship := range assistants {
		total += float64(statGrade(shipStat(ship, attribute)).ManageEffect) / 10000
	}
	return total
}

// dishAppeal is how many of a dish a restaurant sells before the luck of the
// day (CaclBaseSaleCnt), multiplied in the client's order: it rounds down.
func (state *islandState) dishAppeal(trade *protobuf.PB_ISLAND_TRADE, assistants []*protobuf.PB_ISLAND_SHIP, dish uint32) int {
	config := islandOrderItems[dish]
	constant := func(key string) float64 { return float64(islandSetInt(key)) / 100 }
	influence := float64(config.ManageInfluence) / 100
	if state.dishBonus(trade.GetId(), dish) > 0 {
		influence += float64(islandManageEvents[state.public().GetTradeSys().GetTodayEvent()].InfluenceBonus) / 100
	}
	business := constant("island_manage_sale_coefficient_a") + manageFactors(assistants, islandAttrManage)
	second := constant("island_manage_sale_coefficient_b")
	if len(config.SubAttribute) == 2 {
		second += manageFactors(assistants, config.SubAttribute[0]) * (float64(config.SubAttribute[1]) / 100)
	}
	rank := constant("island_manage_sale_coefficient_c") + float64(islandManageRanks[trade.GetLv()].BonusCoefficient)/100
	return int(math.Floor(influence * business * second * rank / constant("island_manage_sale_constant")))
}

// dishSold draws how many of the stock of a dish an opening sells: at least
// island_manage_sale_limit, all of them at most. no source: a draw for each
// dish, any of the rank's random_range alike.
func (state *islandState) dishSold(trade *protobuf.PB_ISLAND_TRADE, assistants []*protobuf.PB_ISLAND_SHIP, dish, stock uint32) uint32 {
	sold := state.dishAppeal(trade, assistants, dish)
	if luck := islandManageRanks[trade.GetLv()].RandomRange; len(luck) > 0 {
		sold += luck[rand.IntN(len(luck))]
	}
	return min(uint32(max(sold, int(islandSetInt("island_manage_sale_limit")))), stock)
}
