package game

import (
	"math"
	"math/rand/v2"
)

// The coins a won campaign battle drops, by the fleet fought. The amounts
// are server-side. The CN wiki (石油、物资和心智魔方的粗略汇总计算 § 出击掉落物资,
// from players' measures; weak) gives the coins a battle is worth, the
// ships it drops retired included: small, medium and large fleets 14,
// 17.5 and 21 with 0.32, 0.5 and 0.73 ships, event elites 25 with 0.73,
// the boss 65 with one, the cargo fleets 35, 38.5 and 42 with none. A ship
// retires for 10 to 26 coins by its type (ship_data_by_type), about 16:
// so the common fleets drop about 9 coins whatever their size, as the
// capture did (scenarioGold), the boss about 44 (scenarioBossGold), an
// elite about 13, and the cargo fleets their whole amount.

// expedition_data_template types of the fleets whose coins differ: the
// small, medium and large cargo fleets, the elite ones
const (
	expeditionTypeCargoSmall  = 10
	expeditionTypeCargoMedium = 11
	expeditionTypeCargoLarge  = 12
	expeditionTypeEliteEvent  = 95
	expeditionTypeElite       = 98
)

// fleetGold are a fleet type's coins on average, where they aren't
// scenarioGold.
var fleetGold = map[uint32]float64{
	expeditionTypeCargoSmall:  35,
	expeditionTypeCargoMedium: 38.5,
	expeditionTypeCargoLarge:  42,
	expeditionTypeEliteEvent:  13,
	expeditionTypeElite:       13,
}

// battleGold is the coins a won battle against a non-boss fleet drops.
func battleGold(expedition expeditionTemplate) uint32 {
	gold, ok := fleetGold[expedition.Type]
	if !ok {
		return scenarioGold
	}
	whole := math.Floor(gold)
	if rand.Float64() < gold-whole {
		whole++
	}
	return uint32(whole)
}
