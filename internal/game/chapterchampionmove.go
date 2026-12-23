package game

// The enemy fleets that chase the player's fleets on the map. JP wiki, event 22 (凛冽なりし冬の王冠),
// "移動の法則": once the friendly fleet's move ends, each time the friendly
// moves counted from the sortie reach a multiple of N, the elite fleet moves,
// in principle, 2 cells toward the nearest friendly fleet; N is 2 for the
// Scavenger and 3 for the others, which is the ai_mov of their
// expedition_data_template rows (ai 3; the Scavengers of 1210002 have 2, the
// Chasers, Navigators, Smashers and Conductors 3; 1000 and the "Test AI Ship"
// with ai 1 never move). A move stopped by an ambush is a move that ended. The
// elite moves like a fleet: it can stop on a plain cell, a "?" cell (left as
// it is), a fleet's cell (the fleet is then engaged) and a wreck; it goes
// through an enemy not engaged, but doesn't stop there; it neither goes
// through nor stops on an enemy a fleet is engaged with, and doesn't stop on
// the cell the boss is known to spawn on (CN wiki, 刷怪点: "精英舰队不会去真的
// BOSS点", a fleet standing on it isn't chased; known here: the boss standing,
// or the map's only boss cell). It takes the way it would with nobody on the
// map, vertical steps first, and doesn't go around: an enemy a fleet is engaged
// with on that way holds it, however near another way is. CN wiki: in Clearing Mode the elite fleets
// don't chase. The client plays the
// move from ai_act_list (ChapterAIAction: ai_pos and move_path, each cell
// walkable) and moves the fleet's champion there (applyToChampion): only the
// AI fleets (ai_list) can move.
//
// On some 60 stages the common fleets move too: the rows of their
// expedition_id_weight_list and elite_expedition_list have the ai 3 the
// Siren fleets have, with ai_mov 2 (0 on the other stages), and is_ai is 1.
// They are the ones the wikis tell of: Tower of Transcendence [W JP,
// セイレーン追撃: "all the mass-produced fleets move toward yours, but only 1
// cell each time you act twice, half of what the elite ones do"] and
// Confluence of Nothingness [W EN, Hunter's Tactic: "Mob fleets will approach
// your closest fleet to them at a rate of 1 step per 2 turns"], and neither
// in Clearing Mode. So a fleet that moves comes out as an AI fleet, whichever
// wave or event brings it (putFleet).

import (
	"slices"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	championChaseAI    = 3 // expedition_data_template.ai of a chasing fleet
	championChaseSteps = 2 // cells a move goes, "原則2マス"
	commonChaseSteps   = 1 // a common fleet's, "1マス"
	championNoMove     = 1000

	commonFleetTypes = 12 // expedition_data_template.type up to it: the common fleets
)

// fleetMoves is whether a fleet of that expedition goes about the stage's
// map: the stage lets them (is_ai, never in Clearing Mode) and it has a pace.
func (template *chapterTemplate) fleetMoves(expedition uint32) bool {
	return template.isAI && championPeriod(expedition) > 0
}

// putFleet puts an enemy fleet on cell: in ai_list when it moves or can't be
// attacked, else as the cell's own. It is what map_update has to tell, nil when ai_list does.
func (session *chapterSession) putFleet(cell *protobuf.CHAPTERCELLINFO_P13, expedition uint32) *protobuf.CHAPTERCELLINFO_P13 {
	if !session.template.fleetMoves(expedition) && expeditionTemplates[expedition].Type != expeditionTypeUntouchable {
		setCell(cell, attachEnemy, expedition, cellFlagActive)
		return cell
	}
	session.addChampion(cell.GetPos().GetRow(), cell.GetPos().GetColumn(), expedition)
	return nil
}

// friendlyMoves are the moves the player's fleets have made, as one ends: the
// map's round counts them and the enemy's turn after each [client: model/vo/
// chapterleveldata.lua getRound, getRoundNum, IncreaseRound].
func (session *chapterSession) friendlyMoves() uint32 {
	return (session.info.GetRound() + 1) / 2
}

// nameStrategies gives every act its strategy, 0 for none. The client compares it
// without looking whether it came [client: view/level/chapteractions/
// chapteraiaction.lua: stgId > 0], and its release keeps the error quiet: it leaves
// the acts there, and a fleet the server moved stays where it was on the screen
// until the next login.
func nameStrategies(reply *protobuf.SC_13104) {
	for _, act := range reply.GetAiActList() {
		if act.StrategyId == nil {
			act.StrategyId = proto.Uint32(0)
		}
	}
}

// chaseSteps is how many cells a fleet goes in a move.
func chaseSteps(expedition uint32) int {
	if kind := expeditionTemplates[expedition].Type; kind > 0 && kind <= commonFleetTypes {
		return commonChaseSteps
	}
	return championChaseSteps
}

// championPeriod is every how many friendly moves a Siren fleet moves (0:
// never).
func championPeriod(expedition uint32) uint32 {
	row, ok := expeditionTemplates[expedition]
	if !ok || row.AIMov >= championNoMove {
		return 0
	}
	switch row.AI {
	case championChaseAI:
		if row.AIMov > 1 {
			return row.AIMov
		}
	case harbourAI, lairAI: // chapterharbour.go
		return row.AIMov
	}
	return 0
}

// chaseCells says, for a cell, whether a chasing fleet may go through it and
// whether it may stop on it.
func (session *chapterSession) chaseCells(walkable map[[2]uint32]bool, self *protobuf.CHAPTERCELLINFO_P13) (pass, stop func([2]uint32) bool) {
	engaged := func(at [2]uint32) bool {
		return session.occupied(at[0], at[1]) && session.enemyAt(at[0], at[1]) != nil
	}
	bossCells := map[[2]uint32]bool{}
	var bossGrids [][2]uint32
	for _, grid := range session.template.grids {
		if grid.kind == gridBoss {
			bossGrids = append(bossGrids, [2]uint32{grid.row, grid.column})
		}
		if cell := session.cell(grid.row, grid.column); cell != nil && cell.GetItemType() == attachBoss && cell.GetItemFlag() != cellFlagDisabled {
			bossCells[[2]uint32{grid.row, grid.column}] = true
		}
	}
	if len(bossGrids) == 1 {
		bossCells[bossGrids[0]] = true
	}
	session.chaseBossCells = bossCells
	otherChampion := func(at [2]uint32) bool {
		champion := session.champion(at[0], at[1])
		return champion != nil && champion != self
	}
	pass = func(at [2]uint32) bool {
		return walkable[at] && !engaged(at)
	}
	stop = func(at [2]uint32) bool {
		if !pass(at) || otherChampion(at) || bossCells[at] {
			return false
		}
		if session.occupied(at[0], at[1]) {
			return true
		}
		cell := session.cell(at[0], at[1])
		if cell == nil || cell.GetItemFlag() == cellFlagDisabled {
			return true
		}
		switch cell.GetItemType() {
		case attachNone, attachBox:
			return true
		}
		return false
	}
	return pass, stop
}

// chasePath is the cells a fleet at from walks toward the nearest of the
// player's that isn't engaged this move: the start of the shortest path there is
// without fleets, up to chaseSteps cells, cut where it can't go through and back
// to the last one it may stop on. With a harbour to go to, that is
// where it walks, and a fleet of the player's in the way stops it.
func (session *chapterSession) chasePath(from [2]uint32, self *protobuf.CHAPTERCELLINFO_P13, harbour *[2]uint32) [][2]uint32 {
	walkable := map[[2]uint32]bool{}
	for _, grid := range session.template.grids {
		walkable[[2]uint32{grid.row, grid.column}] = grid.walkable && !session.blocked(grid.row, grid.column) // chapterevents.go
	}
	pass, stop := session.chaseCells(walkable, self)
	previous := map[[2]uint32][2]uint32{from: from}
	queue := [][2]uint32{from}
	var goal *[2]uint32
	for len(queue) > 0 && goal == nil {
		current := queue[0]
		queue = queue[1:]
		for _, delta := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
			next := [2]uint32{uint32(int(current[0]) + delta[0]), uint32(int(current[1]) + delta[1])}
			if _, seen := previous[next]; seen || !walkable[next] {
				continue
			}
			previous[next] = current
			if harbour != nil && next == *harbour || harbour == nil && session.occupied(next[0], next[1]) && pass(next) && !session.chaseBossCells[next] {
				goal = &next
				break
			}
			queue = append(queue, next)
		}
	}
	if goal == nil {
		return nil
	}
	var path [][2]uint32
	for at := *goal; at != from; at = previous[at] {
		path = append([][2]uint32{at}, path...)
	}
	path = path[:min(len(path), chaseSteps(self.GetItemId()))]
	if at := slices.IndexFunc(path, func(step [2]uint32) bool { return !pass(step) }); at >= 0 {
		path = path[:at]
	}
	if harbour != nil {
		if at := slices.IndexFunc(path, func(step [2]uint32) bool { return session.occupied(step[0], step[1]) }); at >= 0 {
			path = path[:at+1]
		}
	}
	for len(path) > 0 && !stop(path[len(path)-1]) && (harbour == nil || path[len(path)-1] != *harbour) {
		path = path[:len(path)-1]
	}
	return path
}

// chaseFleets moves, after a friendly move (reply is its SC_13104), the enemy
// fleets whose turn it is toward the nearest fleet, and tells the client in
// ai_act_list.
func (session *chapterSession) chaseFleets(reply *protobuf.SC_13104) {
	if reply.GetResult() != 0 || !session.template.isAI {
		return
	}
	moves := session.friendlyMoves()
	port := session.harbourCell() // chapterharbour.go
	for _, champion := range slices.Clone(session.info.GetAiList()) {
		if champion.GetItemFlag() == cellFlagDisabled {
			continue
		}
		period := championPeriod(champion.GetItemId())
		at := [2]uint32{champion.GetPos().GetRow(), champion.GetPos().GetColumn()}
		if period == 0 || moves == 0 || moves%period != 0 || session.occupied(at[0], at[1]) {
			continue
		}
		if expeditionTemplates[champion.GetItemId()].AI == lairAI {
			if act := session.launch(champion); act != nil { // chapterharbour.go
				reply.AiActList = append(reply.AiActList, act)
			}
			continue
		}
		var harbour *[2]uint32
		if expeditionTemplates[champion.GetItemId()].AI == harbourAI {
			if port == nil {
				continue
			}
			harbour = &[2]uint32{port.GetPos().GetRow(), port.GetPos().GetColumn()}
		}
		path := session.chasePath(at, champion, harbour)
		if len(path) == 0 {
			continue
		}
		act := &protobuf.AI_ACT_P13{AiPos: cellPos(at[0], at[1])}
		for _, step := range path {
			act.MovePath = append(act.MovePath, cellPos(step[0], step[1]))
		}
		last := path[len(path)-1]
		champion.Pos = cellPos(last[0], last[1])
		reply.AiActList = append(reply.AiActList, act)
		if harbour != nil && last == *harbour {
			reply.AiActList = append(reply.AiActList, session.raidHarbour(port, champion))
		}
	}
	reply.AiActList = append(reply.AiActList, session.fireGuns()...)
}
