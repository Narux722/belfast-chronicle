package game

import (
	"math"
	"math/rand/v2"
)

// The coins a won campaign battle drops, by the fleet fought. The amounts are
// server-side: 14, 17.5 and 21 on average for a small, a medium and a large
// fleet, 25 for an event's elite, 65 for the boss, and 35, 38.5 and 42 for the
// cargo fleets [W CN: 出击常去关卡收益分析 and 石油、物资和心智魔方的粗略汇总计算, both
// from the drop reports of LmeSzinc's bot]. They are the coins alone, which the
// first page adds the ships' to; measured apart [W CN: 炼金收益量化]: 17.7 a
// common battle and 62.8 the boss in 74 sorties to 2-4, 18.9 a common battle in
// 1050 of 7-2, and 141.9 a sortie of four and the boss in 125.

// expedition_data_template types of the fleets that aren't common ones: the
// small, medium and large cargo fleets, the elite ones
const (
	expeditionTypeCargoSmall  = 10
	expeditionTypeCargoMedium = 11
	expeditionTypeCargoLarge  = 12
	expeditionTypeEliteEvent  = 95
	expeditionTypeElite       = 98

	commonFleetSizes = 3 // types 1 to 9 are three kinds of fleet, small, medium and large each
	commonFleetKinds = 9
)

// fleetSize is a common fleet's size, 0 small, 1 medium and 2 large.
func fleetSize(kind uint32) (int, bool) {
	if kind == 0 || kind > commonFleetKinds {
		return 0, false
	}
	return int(kind-1) % commonFleetSizes, true
}

// fleetGold are the coins on average of the fleets that aren't common ones.
var fleetGold = map[uint32]float64{
	expeditionTypeCargoSmall:  35,
	expeditionTypeCargoMedium: 38.5,
	expeditionTypeCargoLarge:  42,
	expeditionTypeEliteEvent:  25,
	expeditionTypeElite:       25,
}

// commonGold are a common fleet's, by its size.
var commonGold = [commonFleetSizes]float64{14, 17.5, 21}

// battleGold is the coins a won battle against a non-boss fleet drops.
func battleGold(expedition expeditionTemplate) uint32 {
	gold, ok := fleetGold[expedition.Type]
	if size, common := fleetSize(expedition.Type); common {
		gold = commonGold[size]
	} else if !ok {
		return scenarioGold
	}
	whole := math.Floor(gold)
	if rand.Float64() < gold-whole {
		whole++
	}
	return uint32(whole)
}
