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
//     medium]. Any other chance has no source: the local layer gives it
// else none.
//   - Which one: no source either; the layer's rarity weights, else even
//     odds over the list.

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

// scenarioShipDrop is the ship a won battle of score against expedition
// drops, if any.
func scenarioShipDrop(template *chapterTemplate, expedition expeditionTemplate, score uint32) []*protobuf.DROPINFO {
	ships := stageShips(template, fleetShipCap(expedition))
	if len(ships) == 0 {
		return nil
	}
	sure := expedition.isBoss() && score >= scoreS
	if !sure && !enemyShipRollExt(expedition.isBoss()) { // motor: an extension point (motor_ext.go)
		return nil
	}
	draw := func() int {
		if pick := enemyShipPickExt(ships, expedition.isBoss()); pick >= 0 { // motor: an extension point (motor_ext.go)
			return pick
		}
		return rand.IntN(len(ships))
	}
	pick := draw()
	if expedition.isBoss() && shipTemplateOf(ships[pick].id).Rarity < rarityOfSR && dropSupported(template.id, time.Now()) {
		pick = draw() // (dropsupport.go)
	}
	return []*protobuf.DROPINFO{dropInfo(dropTypeShip, ships[pick].id, 1)}
}
