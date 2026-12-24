package game

import (
	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// The attack strategies: before, OpStrategy answered 0 with
// no effect and the client spent the strategy for nothing.
//
// What the client fixes [client: controller/command/stage/
// chapteroproutine.lua doStrategy, doCollectAI; view/level/levelstageview.lua
// SwitchMissileBottomStagePanel, SwitchAirSupportBottomStagePanel; view/
// level/levelgrid.lua OnAirExpelSelect, ShowAirSupportAimingMark; view/
// level/chapteractions/chaptermissileexplodeaction.lua,
// chapterairsupportaiaction.lua, chapterexpelaiaction.lua]:
//   - who sends it: the missile (18, StgTypeConsume) the active fleet, with
//     act_arg_2/3 the target; the support carriers' strikes
//     (StgTypeBindSupportConsume) the support fleet: the airstrike (1000)
//     with the target, Tactical Isolation (1001) with the enemy's cell and
//     the empty cell next to it (Manhattan 1, considerAsStayPoint), never a
//     boss nor an enemy a fleet is fighting;
//   - the reply: ai_act_list with ActType_TargetDown (3) for a strike, its
//     map_update the enemies hit with their new item_data (the HP an enemy
//     lost, in ten-thousandths: the battle starts it at 1 - data/10000,
//     Chapter:getRepressInfo; the client shows the difference / 100 as
//     "-N%"), a boss only plays a hit (PlayShellFx); ActType_Expel (4) for
//     Isolation, its map_update the enemy on its new cell (the client
//     clears the old one);
//   - the missile's explosion is drawn on the target cell
//     (PlayMissileExplodAnim on targetLine); its damage reaches the 3×3
//     around it, each fleet once, never a boss (the official notes of
//     2022-01-27); the airstrike's mark stands half a row above the target
//     (GetLinePosition(row - 0.5, column)): two rows, the target's and the
//     one above.
//
// The support carriers' strategies come from no ship's strategy_list, so
// only the server gives them, in the support fleet's box_strategy_list (the
// client's stgPicked). What they are is the wiki's [W EN: Chapter 15 §
// Notes, Chapter 16 § Allied Support Carriers; medium]: in 15-x, 16-3 and
// 16-4, 2 airstrikes (1 in Clearing Mode) over a 2 × 5 area, each -10% HP to
// every non-boss enemy fleet in it, and up to 2 Isolations: none with one
// carrier, one with two and two with three [official notes, JP 2023-10-19: "with
// two or more"; W JP: 第十五章: "twice with three"]. 16-3 and 16-4 only
// have them in Clearing Mode [the EN page; the official notes of chapter 15
// name both (CN, 2023-10-19) and those of chapter 16 only "2 airstrikes" (CN,
// 2026-01-08)]. In the fog (16-3, 16-4) the airstrike reaches only what a fleet
// uncovers, and destroys the land bases there (chapterfog.go). The missile
// takes 10% of their HP from the fleets it hits, once each [W CN: 5B5的其他研究合集,
// "fixed at 10%", and no more with a second one; a JP player's measures come to
// the submarine's formula, chaptersubai.go, with 10% at the most, which any
// fleet with such a destroyer is past; medium].

const (
	strategyMissile    = 18   // ChapterConst.StrategyMissileStrike
	strategyAirSupport = 1000 // ChapterConst.StrategyAirSupport
	strategyExpel      = 1001 // ChapterConst.StrategyExpel

	actTypeTargetDown = 3 // ChapterConst.ActType_TargetDown
	actTypeExpel      = 4 // ChapterConst.ActType_Expel

	airSupportDamage   = fullHP / 10 // -10% (W EN)
	shipMissileDamage  = fullHP / 10 // -10% (W CN)
	airSupportUses     = 2
	airSupportLoopUses = 1
	strikeHPFloor      = fullHP - 1 // a strike never sinks an enemy
)

// giveSupportStrategies puts the support carriers' strategies in the
// support fleets' box_strategy_list (not for the support submarines of
// 16-1 and 16-2).
func giveSupportStrategies(session *chapterSession) {
	if session.template.submarineSupport {
		return
	}
	air := uint32(airSupportUses)
	if session.loopMode() {
		air = airSupportLoopUses
	}
	for _, group := range session.info.GetSupportGroupList() {
		setStrategy(&group.BoxStrategyList, strategyAirSupport, air)
		if !session.template.fog { // 16-3's and 16-4's first clear
			if carriers := len(group.GetShipList()); carriers > 1 {
				setStrategy(&group.BoxStrategyList, strategyExpel, uint32(carriers-1))
			}
		}
	}
}

// supportGroupByID is the sortie's support fleet with that id.
func (session *chapterSession) supportGroupByID(id uint32) *protobuf.GROUPINCHAPTER_P13 {
	for _, group := range session.info.GetSupportGroupList() {
		if group.GetId() == id {
			return group
		}
	}
	return nil
}

// strikable is an enemy a strike hurts: an active non-boss enemy fleet.
func strikable(cell *protobuf.CHAPTERCELLINFO_P13) bool {
	return isFleetCell(cell) && cell.GetItemType() != attachBoss && !earlierBoss(cell) && !untouchable(cell)
}

// damageEnemy takes amount ten-thousandths more of the enemy's HP, never
// all of it.
func damageEnemy(cell *protobuf.CHAPTERCELLINFO_P13, amount uint32) {
	cell.ItemData = proto.Uint32(min(cell.GetItemData()+amount, strikeHPFloor))
}

// strikeReply is a strike's ActType_TargetDown on (row, column).
func strikeReply(row, column uint32, hit []*protobuf.CHAPTERCELLINFO_P13) *protobuf.SC_13104 {
	reply := opReply(nil)
	act := &protobuf.AI_ACT_P13{AiPos: cellPos(row, column), ActType: proto.Uint32(actTypeTargetDown)}
	for _, cell := range hit {
		act.MapUpdate = append(act.MapUpdate, proto.CloneOf(cell))
	}
	reply.AiActList = []*protobuf.AI_ACT_P13{act}
	return reply
}

// missileStrike is the missile (18) on (row, column): every enemy fleet in the 3×3 around the cell, each once,
// never a boss (motor: the official notes, chapterwaves.go).
func (session *chapterSession) missileStrike(row, column uint32) *protobuf.SC_13104 {
	var hit []*protobuf.CHAPTERCELLINFO_P13
	damage := missileDamageExt() // motor: an extension point (motor_ext.go)
	if damage == 0 {
		return strikeReply(row, column, hit)
	}
	for _, cell := range session.fleetsOnMap() {
		r, c := int(cell.GetPos().GetRow()), int(cell.GetPos().GetColumn())
		if r < int(row)-1 || r > int(row)+1 || c < int(column)-1 || c > int(column)+1 || !strikable(cell) || session.missiled(cell) {
			continue
		}
		damageEnemy(cell, damage)
		session.setMissiled(cell)
		hit = append(hit, cell)
	}
	return strikeReply(row, column, hit)
}

// airSupport is the airstrike (1000) on (row, column): rows row - 1 and
// row, columns column - 2 to column + 2. A land base in the area goes down
// (the client shows the difference of item_data as what it lost: -100%);
// what the fog covers isn't reached (chapterfog.go).
func (session *chapterSession) airSupport(row, column uint32) *protobuf.SC_13104 {
	var hit []*protobuf.CHAPTERCELLINFO_P13
	for _, cell := range session.fleetsOnMap() {
		r, c := int(cell.GetPos().GetRow()), int(cell.GetPos().GetColumn())
		if r < int(row)-1 || r > int(row) || c < int(column)-2 || c > int(column)+2 || !session.uncovered(cell.GetPos().GetRow(), cell.GetPos().GetColumn()) {
			continue
		}
		if cell.GetItemType() == attachLandBase && cell.GetItemFlag() != cellFlagDisabled {
			cell.ItemFlag, cell.ItemData = proto.Uint32(cellFlagDisabled), proto.Uint32(fullHP)
			hit = append(hit, cell)
			continue
		}
		if !strikable(cell) {
			continue
		}
		damageEnemy(cell, airSupportDamage)
		hit = append(hit, cell)
	}
	reply := strikeReply(row, column, hit)
	reply.AddFlagList, reply.DelFlagList = session.updateBaseStatus()
	return reply
}

// walkableCell is whether chapter_template.grids makes (row, column)
// walkable.
func (session *chapterSession) walkableCell(row, column uint32) bool {
	for _, grid := range session.template.grids {
		if grid.row == row && grid.column == column {
			return grid.walkable
		}
	}
	return false
}

// emptySea is whether an enemy can be left on cell: nothing on it but, at the
// most, the wreck of a fleet [client: considerAsStayPoint(SubjectChampion): a
// cell without an attachment, or with a disabled one].
func emptySea(cell *protobuf.CHAPTERCELLINFO_P13) bool {
	switch cell.GetItemType() {
	case attachNone:
		return true
	case attachEnemy, attachElite:
		return cell.GetItemFlag() == cellFlagDisabled
	}
	return false
}

// expel is Tactical Isolation (1001): the enemy on from to the empty cell
// to next to it.
func (session *chapterSession) expel(from, to [2]uint32) *protobuf.SC_13104 {
	source, target := session.cell(from[0], from[1]), session.cell(to[0], to[1])
	distance := absDiff(from[0], to[0]) + absDiff(from[1], to[1])
	if !strikable(source) || session.occupied(from[0], from[1]) || distance != 1 ||
		target == nil || !emptySea(target) || session.blocked(to[0], to[1]) || session.champion(to[0], to[1]) != nil ||
		session.occupied(to[0], to[1]) || !session.walkableCell(to[0], to[1]) {
		return opReply(errRefused)
	}
	setCell(target, source.GetItemType(), source.GetItemId(), source.GetItemFlag())
	target.ItemData = proto.Uint32(source.GetItemData())
	setCell(source, attachNone, 0, cellFlagActive)
	reply := opReply(nil)
	reply.AiActList = []*protobuf.AI_ACT_P13{{
		AiPos:     cellPos(from[0], from[1]),
		ActType:   proto.Uint32(actTypeExpel),
		MapUpdate: []*protobuf.CHAPTERCELLINFO_P13{proto.CloneOf(target)},
	}}
	return reply
}
