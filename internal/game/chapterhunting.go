package game

import (
	"context"
	"slices"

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

// subInHuntingRange tells whether (row, column) is in the submarine fleet's
// range (ChapterFleet:inHuntingRange without the cats).
func subInHuntingRange(ctx context.Context, queries *db.Queries, commanderID uint32, sub *protobuf.GROUPINCHAPTER_P13, row, column uint32) (bool, error) {
	cells, err := subHuntingCells(ctx, queries, commanderID, sub)
	if err != nil {
		return false, err
	}
	return slices.Contains(cells, [2]int{int(row), int(column)}), nil
}

// subHuntingCells is the submarine fleet's range in getHuntingRange's order
// (ChapterFleet:getHuntingRange without the cats), none without ships.
func subHuntingCells(ctx context.Context, queries *db.Queries, commanderID uint32, sub *protobuf.GROUPINCHAPTER_P13) ([][2]int, error) {
	if len(sub.GetShipList()) == 0 {
		return nil, nil
	}
	first := sub.GetShipList()[0].GetId()
	var ids []uint32
	for _, ship := range sub.GetShipList() {
		ids = append(ids, ship.GetId())
	}
	ships, err := shipsByID(ctx, queries, commanderID, ids)
	if err != nil {
		return nil, err
	}
	ship, ok := ships[first]
	if !ok {
		return nil, nil
	}
	skills, err := queries.ListShipSkillsByID(ctx, db.ListShipSkillsByIDParams{CommanderID: commanderID, Ids: []uint32{first}})
	if err != nil {
		return nil, err
	}
	rows, err := queries.ListShipEquipments(ctx, ship.ID)
	if err != nil {
		return nil, err
	}
	slots := make([]uint32, shipEquipSlots)
	for _, row := range rows {
		if row.Pos >= 1 && row.Pos <= shipEquipSlots {
			slots[row.Pos-1] = row.EquipID
		}
	}
	team := shipTeams[shipTemplateOf(ship.TemplateID).Type]
	teamShips := 0
	for _, other := range ships {
		if shipTeams[shipTemplateOf(other.TemplateID).Type] == team {
			teamShips++
		}
	}
	level := shipHuntingLv(ship, skills, slots, teamShips)
	cats, err := readFleetCats(ctx, queries, commanderID, sub, true) // motor: the cats' hunt_lv (fleetcatskills.go)
	if err != nil {
		return nil, err
	}
	level += int((*chapterSession)(nil).catSum(cats, catSkillHuntLv)) // motor: (fleetcatskills.go)
	return huntingRangeCells(ship, level, sub.GetStartPos()), nil
}

// useUnrestrictedSupport takes the submarine fleet's Unrestricted Support
// when it aided (aiding: its ships in the battle's statistics) a battle of
// the fleet at pos out of its range.
func (game *Game) useUnrestrictedSupport(ctx context.Context, commanderID uint32, session *chapterSession, pos *protobuf.CHAPTERCELLPOS_P13, aiding map[uint32]db.Ship) error {
	sub := session.submarineGroup()
	if sub == nil || len(aiding) == 0 || len(sub.GetCommanderList()) > 0 {
		return nil
	}
	inRange, err := subInHuntingRange(ctx, game.DB.Queries, commanderID, sub, pos.GetRow(), pos.GetColumn())
	if err != nil || inRange {
		return err
	}
	ships, err := groupShips(ctx, game.DB.Queries, commanderID, sub)
	if err != nil {
		return err
	}
	consumeStrategy(sub, ownStrategies(sub, ships), strategyCallSubOutOfRange)
	return nil
}
