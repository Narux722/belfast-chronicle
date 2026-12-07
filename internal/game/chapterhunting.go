package game

import (
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// A submarine fleet's hunting range and Unrestricted Support.
//
// The client [cliente: model/vo/ship.lua getHuntingLv, getHuntingRange,
// getMaxHuntingLv; model/vo/chaptercell/chapterfleet.lua getHuntingRange;
// model/vo/chapterleveldata.lua writeBack]:
//   - a ship's hunting level is its huntingrange_level, plus effect[2] of
//     its active benefit skills (IsBenefitSkillActive, BENEFIT_SKILL or
//     BENEFIT_EQUIP), plus its active equipment's equip_parameters.hunting_lv,
//     at most #hunting_range;
//   - its range at a level is hunting_range[1] plus the rows 2 to that level,
//     [row, column] offsets;
//   - the fleet's range is its first submarine's (getShipsByTeam(Submarine,
//     true)[1]: sunk or not) at its level plus the fleet's cats' TypeHuntingLv
//     skills, around the fleet's startPos;
//   - a battle the submarine aided (submarineAid) out of that range takes one
//     StrategyCallSubOutofRange (10) of the submarine fleet
//     (consumeOneStrategy): the client only lets it aid there with one.
// The server keeps that use (ship_strategy_list) so a login gives back the
// client's count. The cats' hunting skills aren't in the engine's data: with
// a cat in the submarine fleet its range may be wider than the engine's, so
// then no use is taken (the client's count may stay one ahead until the
// next login).

// StrategyCallSubOutofRange ("Unrestricted Support")
const strategyCallSubOutOfRange = 10

// shipHuntingLv is Ship:getHuntingLv for a ship with skills, the equipment
// in its slots and teamShips ships of its team type in its fleet.
func shipHuntingLv(ship db.Ship, skills []db.ShipSkill, slots []uint32, teamShips int) int {
	stats := shipStatistics[ship.TemplateID]
	level := int(stats.HuntingRangeLevel)
	for _, benefit := range activeBenefits(skills, slots, teamShips) {
		level += int(benefit.hunting)
	}
	for _, equip := range activeEquipments(slots) {
		level += int(equipEvasions[equip].huntingLv)
	}
	return min(level, len(stats.HuntingRange))
}

// huntingRange is Ship:getHuntingRange(level) around center.
func huntingRange(ship db.Ship, level int, center *protobuf.CHAPTERCELLPOS_P13) map[[2]int]bool {
	cells := map[[2]int]bool{}
	for _, cell := range huntingRangeCells(ship, level, center) {
		cells[cell] = true
	}
	return cells
}

// huntingRangeCells is Ship:getHuntingRange(level) around center in its
// order: hunting_range[1], then the rows 2 to level (the order a submarine
// in Attack Mode searches it, chaptersubai.go).
func huntingRangeCells(ship db.Ship, level int, center *protobuf.CHAPTERCELLPOS_P13) [][2]int {
	rows := shipStatistics[ship.TemplateID].HuntingRange
	var cells [][2]int
	for i, row := range rows {
		if i > 0 && i >= level {
			break
		}
		for _, offset := range row {
			cells = append(cells, [2]int{int(center.GetRow()) + offset[0], int(center.GetColumn()) + offset[1]})
		}
	}
	return cells
}

