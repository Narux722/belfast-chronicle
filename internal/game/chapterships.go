package game

import (
	"encoding/json"
	"math/rand/v2"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// The ship a won campaign battle drops. Before, a
// boss always dropped one ship of the stage's whole list, whatever the
// score, and the other fleets never did.
//
//   - Which ships: the stage's list (chapter_template.awards' "Mystery
//     Ship" item, its display_icon), up to the rarity the fleet shows in
//     its award_display: 56000 "Chance to receive SR or lower ships",
//     56500 "Elite or lower", 56501 "R or lower", 56502 "Common ships";
//     a fleet showing none drops no ship (the cargo fleets) [client: the
//     item_virtual_data_statistics texts, expedition_data_template
//     award_display]. So the SR of a stage only come from its boss, as the
//     EN wiki's "boss only" lists say.
//   - When: a boss beaten with S always drops one [W EN: Combat §
//     End-of-Battle Screen, "S-Rank guaranteeing a ship drop from certain
//     nodes, such as the boss node"; W CN: "BOSS战S评价必掉落一艘船";
//     medium]. The other fleets, by their size: 30 to 33% a small one, 50 to
//     52% a medium one, 72 to 74% a large one and 73% an event's elite [W CN:
//     出击常去关卡收益分析, from the drop reports of LmeSzinc's bot; measured
//     apart in 炼金收益量化: 45 to 47% a common battle in 197 sortie of four, 47%
//     in 2-4 and 61 to 65% in 1050 battles of 7-2]. A boss beaten with less than
//     S may drop none [W JP: よくある質問] and nobody says how often: the local
//     layer does, else none.
//   - Which one: Common 80, Rare 16, Elite 4 and SR 1.5 in the Main Campaign, 1
//     in the events, and even odds among the ones of a rarity [the same pages].

// item_virtual_data_statistics "Mystery Ship" items capping a fleet's drop
// by rarity (ship_data_statistics rarity: 2 Common … 5 SR)
var mysteryShipCaps = map[uint32]uint32{56000: 5, 56500: 4, 56501: 3, 56502: 2}

// fleetShipCap is the highest rarity a fleet can drop, 0 when its
// award_display shows no ship.
func fleetShipCap(expedition expeditionTemplate) uint32 {
	var entries [][]uint32
	if json.Unmarshal(expedition.AwardDisplay, &entries) != nil {
		return 0
	}
	top := uint32(0)
	for _, entry := range entries {
		if len(entry) >= 2 {
			top = max(top, mysteryShipCaps[entry[1]])
		}
	}
	return top
}

// stageShips are the stage's droppable ships up to rarity top.
func stageShips(template *chapterTemplate, top uint32) []dropRef {
	var ships []dropRef
	for _, award := range template.awards {
		for _, ref := range dropPools[award] {
			if ref.kind == dropTypeShip && shipTemplateOf(ref.id).Rarity <= top {
				ships = append(ships, ref)
			}
		}
	}
	return ships
}

const (
	shipChanceElite = 73 // of an event's elite, in 100
	shipChanceOther = 32 // of a fleet of no size that shows a ship: a small one's
)

// shipChances are a common fleet's, by its size.
var shipChances = [commonFleetSizes]uint32{32, 51, 73}

// shipRarityWeights are the weights of the rarities a stage's ship is drawn by
// (ship_data_statistics rarity).
func shipRarityWeights(template *chapterTemplate) map[uint32]uint32 {
	weights := map[uint32]uint32{2: 160, 3: 32, 4: 8, 5: 2}
	if kind := chapterQuotaRules()[template.id].mapType; kind == mapTypeScenario || kind == mapTypeElite {
		weights[5] = 3
	}
	return weights
}

// shipChance is how many times in 100 a fleet beaten drops a ship.
func shipChance(expedition expeditionTemplate, score uint32) uint32 {
	switch {
	case expedition.isBoss() && score >= scoreS:
		return 100
	case expedition.isBoss():
		return 0
	case expedition.Type == expeditionTypeElite || expedition.Type == expeditionTypeEliteEvent:
		return shipChanceElite
	}
	if size, common := fleetSize(expedition.Type); common {
		return shipChances[size]
	}
	return shipChanceOther
}

// pickShip draws one of ships, a rarity by its weight and then any of it.
func pickShip(ships []dropRef, weights map[uint32]uint32) int {
	byRarity := map[uint32]uint32{}
	for _, ref := range ships {
		byRarity[shipTemplateOf(ref.id).Rarity]++
	}
	const whole = 1 << 12 // what a rarity's weight is split in among its ships
	total := uint32(0)
	shares := make([]uint32, len(ships))
	for i, ref := range ships {
		rarity := shipTemplateOf(ref.id).Rarity
		shares[i] = weights[rarity] * whole / byRarity[rarity]
		total += shares[i]
	}
	if total == 0 {
		return rand.IntN(len(ships))
	}
	roll := rand.Uint32N(total)
	for i, share := range shares {
		if roll < share {
			return i
		}
		roll -= share
	}
	return len(ships) - 1
}

// anyEnemy is one of the stage's common fleets, as its waves draw them.
func (template *chapterTemplate) anyEnemy() expeditionTemplate {
	pick := weightedPick(rand.Uint32N, template.enemies, func(enemy weightedExpedition) uint32 { return enemy.weight })
	if pick < 0 {
		return expeditionTemplate{}
	}
	return expeditionTemplates[template.enemies[pick].id]
}

// scenarioShipDrop is the ship a won battle of score against expedition
// drops, if any.
func scenarioShipDrop(template *chapterTemplate, expedition expeditionTemplate, score uint32) []*protobuf.DROPINFO {
	ships := stageShips(template, fleetShipCap(expedition))
	if len(ships) == 0 {
		return nil
	}
	chance := shipChance(expedition, score)
	if chance < 100 {
		chance = enemyShipChanceExt(expedition.isBoss(), chance) // motor: an extension point (motor_ext.go)
	}
	if rand.Uint32N(100) >= chance {
		return nil
	}
	draw := func() int {
		if pick := enemyShipPickExt(ships, expedition.isBoss()); pick >= 0 { // motor: an extension point (motor_ext.go)
			return pick
		}
		return pickShip(ships, shipRarityWeights(template))
	}
	pick := draw()
	if expedition.isBoss() && shipTemplateOf(ships[pick].id).Rarity < rarityOfSR && dropSupported(template.id, time.Now()) {
		pick = draw() // (dropsupport.go)
	}
	return []*protobuf.DROPINFO{dropInfo(dropTypeShip, ships[pick].id, 1)}
}
