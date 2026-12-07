package game

// The Siren fleets that chase the player's fleets on the map (motor,
// 2026-12-07). JP wiki, event 22 (凛冽なりし冬の王冠),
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
// or the map's only boss cell). CN wiki: in Clearing Mode the elite fleets
// don't chase. Only the AI fleets (ai_list) move: the
// common enemies have ai and ai_mov too and stand still. The client plays the
// move from ai_act_list (ChapterAIAction: ai_pos and move_path, each cell
// walkable) and moves the fleet's champion there (applyToChampion).

import (
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	championChaseAI    = 3 // expedition_data_template.ai of a chasing fleet
	championChaseSteps = 2 // cells a move goes, "原則2マス"
	championNoMove     = 1000
)

// championPeriod is every how many friendly moves a Siren fleet moves (0:
// never).
func championPeriod(expedition uint32) uint32 {
	row, ok := expeditionTemplates[expedition]
	if !ok || row.AI != championChaseAI || row.AIMov <= 1 || row.AIMov >= championNoMove {
		return 0
	}
	return row.AIMov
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

// chasePath is the cells a Siren fleet at from walks toward the nearest
// fleet this move: the start of a shortest path, up to championChaseSteps
// cells, cut back to the last one it may stop on.
func (session *chapterSession) chasePath(from [2]uint32, self *protobuf.CHAPTERCELLINFO_P13) [][2]uint32 {
	walkable := map[[2]uint32]bool{}
	for _, grid := range session.template.grids {
		walkable[[2]uint32{grid.row, grid.column}] = grid.walkable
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
			if _, seen := previous[next]; seen || !pass(next) {
				continue
			}
			previous[next] = current
			if session.occupied(next[0], next[1]) && !session.chaseBossCells[next] {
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
	path = path[:min(len(path), championChaseSteps)]
	for len(path) > 0 && !stop(path[len(path)-1]) {
		path = path[:len(path)-1]
	}
	return path
}

// chaseFleets moves, after a friendly move (reply is its SC_13104), the Siren
// fleets whose turn it is toward the nearest fleet, and tells the client in
// ai_act_list.
func (session *chapterSession) chaseFleets(reply *protobuf.SC_13104) {
	if reply.GetResult() != 0 || session.info.GetLoopFlag() == 1 {
		return
	}
	moves := session.info.GetRound()
	for _, champion := range session.info.GetAiList() {
		if champion.GetItemFlag() == cellFlagDisabled {
			continue
		}
		period := championPeriod(champion.GetItemId())
		at := [2]uint32{champion.GetPos().GetRow(), champion.GetPos().GetColumn()}
		if period == 0 || moves == 0 || moves%period != 0 || session.occupied(at[0], at[1]) {
			continue
		}
		path := session.chasePath(at, champion)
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
	}
}
