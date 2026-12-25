package game

// The stages whose enemies come by groups of cells: 14-4
// (chapter_group_refresh) and 16-3 and 16-4 (map_spawns.json).

import (
	"slices"
	"strconv"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// stageLaidOut lays out a stage with two surface fleets on its starts, on its
// Clearing Mode row when loop.
func stageLaidOut(t *testing.T, id uint32, loop bool) *chapterSession {
	t.Helper()
	template := chapterTemplateFor(id, loop)
	if template == nil {
		t.Fatalf("no template %d", id)
	}
	session := &chapterSession{template: template}
	session.info = newChapter(template, mainFleets([]*protobuf.TEAM_INFO{{Id: proto.Uint32(1), ShipList: []uint32{1}}, {Id: proto.Uint32(2), ShipList: []uint32{2}}}), 0)
	session.startWaves()
	if loop {
		session.info.LoopFlag = proto.Uint32(1)
	}
	session.mendVisibility() // the first level each
	return session
}

// escortCells are the cells an enemy fleet stands on, by row and column.
func escortCells(session *chapterSession) [][2]uint32 {
	var cells [][2]uint32
	for _, cell := range session.info.GetCellList() {
		if cell.GetItemType() == attachEnemy && cell.GetItemFlag() == cellFlagActive {
			cells = append(cells, [2]uint32{cell.GetPos().GetRow(), cell.GetPos().GetColumn()})
		}
	}
	slices.SortFunc(cells, func(a, b [2]uint32) int { return slices.Compare(a[:], b[:]) })
	return cells
}

// beatCell wins the battle of group on what stands on (row, column), as
// handleFinishStage and handleChapterBattleResult do; a decoy is only taken
// off the map.
func beatCell(t *testing.T, session *chapterSession, group *protobuf.GROUPINCHAPTER_P13, row, column uint32) []*protobuf.CHAPTERCELLINFO_P13 {
	t.Helper()
	group.Pos = cellPos(row, column)
	cell := session.enemyAt(row, column)
	if cell == nil {
		t.Fatalf("%d: nothing to fight on (%d, %d)", session.template.id, row, column)
	}
	if isDecoy(cell.GetItemId()) {
		if reply := session.clearDecoy(group.GetId()); reply.GetResult() != 0 || session.enemyAt(row, column) != nil {
			t.Fatalf("%d: the decoy on (%d, %d) stays", session.template.id, row, column)
		}
		return nil
	}
	winBattle(session, group, cell)
	return session.advance()
}

// winBattle leaves a battle won by group against cell as handleFinishStage does,
// before the client asks for what it brings.
func winBattle(session *chapterSession, group *protobuf.GROUPINCHAPTER_P13, cell *protobuf.CHAPTERCELLINFO_P13) {
	session.mapFleetBattleWon(cell)
	session.gainVisibility(group, cell)
	if cell.GetItemType() == attachAmbush {
		setCell(cell, attachNone, 0, 0)
	} else {
		cell.ItemFlag = proto.Uint32(cellFlagDisabled)
	}
	group.KillCount = proto.Uint32(group.GetKillCount() + 1)
	session.info.KillCount = proto.Uint32(session.info.GetKillCount() + 1)
}

// reach is what a fleet can go and fight from where it stands, nearest
// first: enemies are fought where the walk ends, not walked through. A portal
// leads to its other side.
func (session *chapterSession) reach(group *protobuf.GROUPINCHAPTER_P13) (enemies [][2]uint32, cells map[[2]uint32]int) {
	walkable, closed := map[[2]uint32]bool{}, map[[2]uint32]uint8{}
	for _, grid := range session.template.grids {
		walkable[[2]uint32{grid.row, grid.column}] = grid.walkable && !session.blocked(grid.row, grid.column)
		closed[[2]uint32{grid.row, grid.column}] = grid.closed
	}
	start := [2]uint32{group.GetPos().GetRow(), group.GetPos().GetColumn()}
	cells = map[[2]uint32]int{start: 0}
	for queue := [][2]uint32{start}; len(queue) > 0; queue = queue[1:] {
		at := queue[0]
		if session.enemyAt(at[0], at[1]) != nil {
			enemies = append(enemies, at)
			if at != start {
				continue
			}
		}
		if at != start && session.unread(at[0], at[1]) {
			continue
		}
		var next [][2]uint32
		for i, delta := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
			if closed[at]&[]uint8{wallUp, wallDown, wallLeft, wallRight}[i] == 0 {
				next = append(next, [2]uint32{uint32(int(at[0]) + delta[0]), uint32(int(at[1]) + delta[1])})
			}
		}
		if portal := session.portal(at[0], at[1]); portal != nil && portal.jump != nil {
			next = append(next, *portal.jump)
		}
		for _, next := range next {
			if _, seen := cells[next]; !seen && walkable[next] {
				cells[next] = cells[at] + 1
				queue = append(queue, next)
			}
		}
	}
	return enemies, cells
}

// travel takes a fleet to a cell it can reach, through the portals on the way and
// stopping where a coastal gun reaches.
// A wall that turns up in it (the labyrinth's), or a fleet a gun brings, ends the trip
// there.
func travel(t *testing.T, session *chapterSession, group *protobuf.GROUPINCHAPTER_P13, target [2]uint32) {
	t.Helper()
	for range 20 {
		if group.GetPos().GetRow() == target[0] && group.GetPos().GetColumn() == target[1] {
			return
		}
		goal, least := target, -1
		if session.findPath(group.GetPos().GetRow(), group.GetPos().GetColumn(), target[0], target[1]) == nil {
			// the portal it can walk to from whose other side the target is nearest
			for _, event := range session.template.events {
				if event.jump == nil || session.findPath(group.GetPos().GetRow(), group.GetPos().GetColumn(), event.at[0], event.at[1]) == nil {
					continue
				}
				beyond := &protobuf.GROUPINCHAPTER_P13{Pos: cellPos(event.jump[0], event.jump[1])}
				if _, far := session.reach(beyond); far[target] > 0 && (least < 0 || far[target] < least) {
					goal, least = event.at, far[target]
				}
			}
			// or the cell under a gun it can walk to from which the target is nearest
			for at := range session.underGuns() {
				if session.findPath(group.GetPos().GetRow(), group.GetPos().GetColumn(), at[0], at[1]) == nil {
					continue
				}
				if _, far := session.reach(&protobuf.GROUPINCHAPTER_P13{Pos: cellPos(at[0], at[1])}); far[target] > 0 && (least < 0 || far[target] < least) {
					goal, least = at, far[target]
				}
			}
			if _, far := session.reach(group); least < 0 && far[target] == 0 && (session.hasWalls() || len(session.template.landBases) > 0) {
				return
			}
			if least < 0 {
				t.Fatalf("%d: no way from %v to %v", session.template.id, group.GetPos(), target)
			}
		}
		reply := session.move(group.GetId(), goal[0], goal[1], encounterOdds{})
		if reply.GetResult() != 0 {
			t.Fatalf("%d: the move to %v was refused", session.template.id, goal)
		}
		session.endMove(group)
		session.meetLandBases(group, reply)
		session.springAfterMove()
		session.info.Round = proto.Uint32(session.info.GetRound() + 1) // the enemy's turn
	}
	t.Fatalf("%d: %v never got to %v", session.template.id, group.GetPos(), target)
}

// bossCell is where a boss stands, if one came.
func (session *chapterSession) bossCell() ([2]uint32, bool) {
	for _, cell := range session.info.GetCellList() {
		if (cell.GetItemType() == attachBoss || earlierBoss(cell)) && cell.GetItemFlag() != cellFlagDisabled {
			return [2]uint32{cell.GetPos().GetRow(), cell.GetPos().GetColumn()}, true
		}
	}
	return [2]uint32{}, false
}

// TestOracle_Map_GroupTable: chapter_group_refresh as the client has it, its
// only stage 14-4, which draws from the same list of fleets as
// chapter_template's.
func TestOracle_Map_GroupTable(t *testing.T) {
	client := tableClient(t, "chapter_group_refresh")
	if engine := tableEngine(t, "chapter_group_refresh"); !normalEqual(engine, client) {
		t.Errorf("the engine has %v, the client %v", engine, client)
	}
	if engine, client := tableEngine(t, "chapter_model_fog"), tableClient(t, "chapter_model_fog"); !normalEqual(engine, client) {
		t.Errorf("chapter_model_fog: the engine has %v, the client %v", engine, client)
	}
	chapters := tableClient(t, "chapter_template")
	for id, row := range client {
		if want := chapters[id].(map[string]any)["expedition_id_weight_list"]; !normalEqual(row.(map[string]any)["expedition_id_weight_list"], want) {
			t.Errorf("%s draws from another list than chapter_template's", id)
		}
	}
	if len(client) != 1 || client["1404"] == nil {
		t.Errorf("chapter_group_refresh has %d stages, 14-4 among them: %v", len(client), client["1404"] != nil)
	}
}

// TestEngine_Map_GroupWaves: 14-4 brings its fleets by groups of cells, 2, 3,
// 2, 2, 1 and 1 (chapter_group_refresh; the wiki's MobSpawnOrder), each wave
// on its own group after each battle won, and the boss after the 7th
// (boss_refresh), in both modes; outside Clearing Mode one more fleet, a
// Large Reconnaissance Fleet, stands on (8, 2) from the start.
func TestEngine_Map_GroupWaves(t *testing.T) {
	official(t)
	groups := [][][2]uint32{
		{{2, 3}, {3, 4}, {4, 4}, {8, 8}, {7, 9}},
		{{1, 1}, {2, 2}, {6, 2}, {7, 3}},
		{{5, 6}, {4, 7}, {6, 7}, {8, 9}, {9, 10}},
		{{2, 6}, {1, 7}, {2, 8}, {4, 11}, {5, 11}},
		{{5, 3}, {6, 3}, {5, 4}},
		{{8, 5}, {8, 7}},
	}
	counts := []int{2, 3, 2, 2, 1, 1}
	special := [2]uint32{8, 2}
	for _, loop := range []bool{false, true} {
		t.Run("loop "+strconv.FormatBool(loop), func(t *testing.T) {
			for range 20 {
				session := stageLaidOut(t, 1404, loop)
				standing := escortCells(session)
				if at := slices.Index(standing, special); (at >= 0) == loop {
					t.Fatalf("a fleet of its own on (8, 2): %v", at >= 0)
				} else if at >= 0 {
					if got := session.cell(8, 2).GetItemId(); expeditionTemplates[got].Type != 3 {
						t.Errorf("fleet %d on (8, 2), not a Large Reconnaissance Fleet", got)
					}
					standing = slices.Delete(standing, at, at+1)
				}
				group, total := session.info.MainGroupList[0], 0
				came := standing
				for battle := 0; ; battle++ {
					if battle < len(counts) {
						if len(came) != counts[battle] {
							t.Fatalf("wave %d: %d fleets came (%d)", battle+1, len(came), counts[battle])
						}
						for _, at := range came {
							if !slices.Contains(groups[battle], at) {
								t.Errorf("wave %d: a fleet on %v, out of its group", battle+1, at)
							}
						}
					} else if len(came) > 0 {
						t.Errorf("after battle %d %v came: there are no more waves", battle, came)
					}
					if _, there := session.bossCell(); there != (battle >= 7) {
						t.Fatalf("the boss there after %d battles: %v (from 7 on)", battle, there)
					}
					left := escortCells(session)
					if len(left) == 0 {
						break
					}
					total++
					// the wave's cells stay free of the fleet: it fights from the far start
					came = nil
					for _, cell := range beatCell(t, session, group, left[0][0], left[0][1]) {
						if cell.GetItemType() == attachEnemy {
							came = append(came, [2]uint32{cell.GetPos().GetRow(), cell.GetPos().GetColumn()})
						}
					}
				}
				if want := map[bool]int{false: 12, true: 11}[loop]; total != want {
					t.Errorf("%d battles to clear the map (%d)", total, want)
				}
			}
		})
	}
}

// TestEngine_Map_FogSpawns: 16-3 and 16-4 bring their fleets after the
// battles won, 3, 6 and 3 and 5, 3 and 5, each of the kind and size of the
// community's spawn maps, in both modes; with all of them there the boss's
// cell is 5 and 4 battles away, the least the wikis give.
func TestEngine_Map_FogSpawns(t *testing.T) {
	official(t)
	large := []uint32{3, 6, 9, 12} // the large fleets' types
	for id, want := range map[uint32]struct {
		waves  []map[[2]uint32][]uint32 // by cell, the types it may be
		toBoss int
	}{
		1603: {[]map[[2]uint32][]uint32{
			{{1, 1}: {2}, {2, 2}: {5}, {5, 3}: {2}},
			{{1, 5}: {5}, {2, 3}: {6}, {2, 5}: {3}, {2, 7}: {3}, {3, 6}: {2}, {5, 4}: {5}},
			{{0, 7}: large, {3, 7}: {3}, {4, 5}: {6}},
		}, 5},
		1604: {[]map[[2]uint32][]uint32{
			{{1, 0}: {2}, {2, 2}: {5}, {3, 3}: {5}, {4, 3}: {2}, {6, 3}: {5}},
			{{4, 5}: {6}, {4, 8}: large, {5, 7}: large},
			{{0, 7}: large, {1, 6}: large, {2, 7}: {6}, {3, 6}: {3}, {5, 8}: large},
		}, 4},
	} {
		for _, loop := range []bool{false, true} {
			session := stageLaidOut(t, id, loop)
			all := stageLaidOut(t, id, loop)
			came, total := escortCells(session), 0
			for wave := 0; ; wave++ {
				if wave < len(want.waves) {
					if len(came) != len(want.waves[wave]) {
						t.Fatalf("%d loop %v after %d battles: fleets on %v (%d)", id, loop, wave, came, len(want.waves[wave]))
					}
					for _, at := range came {
						cell := session.cell(at[0], at[1])
						if types := want.waves[wave][at]; !slices.Contains(types, expeditionTemplates[cell.GetItemId()].Type) {
							t.Errorf("%d loop %v: a fleet of type %d on %v (%v)", id, loop, expeditionTemplates[cell.GetItemId()].Type, at, types)
						}
						if !session.walkableCell(at[0], at[1]) {
							t.Errorf("a fleet on %v, which isn't walkable", at)
						}
						setCell(all.cell(at[0], at[1]), attachEnemy, cell.GetItemId(), cellFlagActive)
					}
				} else if len(came) > 0 {
					t.Errorf("%d loop %v: more fleets after %d battles, on %v", id, loop, wave, came)
				}
				left := escortCells(session)
				if len(left) == 0 {
					break
				}
				total++
				came = nil
				for _, cell := range beatCell(t, session, session.info.MainGroupList[0], left[0][0], left[0][1]) {
					if cell.GetItemType() == attachEnemy {
						came = append(came, [2]uint32{cell.GetPos().GetRow(), cell.GetPos().GetColumn()})
					}
				}
			}
			fleets := 0
			for _, wave := range want.waves {
				fleets += len(wave)
			}
			if total != fleets {
				t.Errorf("%d loop %v: %d battles to clear the map (%d)", id, loop, total, fleets)
			}
			if got := battlesToBossCell(all); got != want.toBoss {
				t.Errorf("%d loop %v: %d battles in the way of the boss (%d)", id, loop, got, want.toBoss)
			}
		}
	}
}

// battlesToBossCell is the least number of enemy fleets a walk from the first
// fleet's start to the boss's cell goes through.
func battlesToBossCell(session *chapterSession) int {
	walkable, boss := map[[2]uint32]bool{}, [2]uint32{}
	for _, grid := range session.template.grids {
		walkable[[2]uint32{grid.row, grid.column}] = grid.walkable
		if grid.kind == gridBoss {
			boss = [2]uint32{grid.row, grid.column}
		}
	}
	pos := session.info.MainGroupList[0].GetPos()
	start := [2]uint32{pos.GetRow(), pos.GetColumn()}
	battles := map[[2]uint32]int{start: 0}
	for level := [][2]uint32{start}; len(level) > 0; {
		var next [][2]uint32 // the cells one battle further
		for i := 0; i < len(level); i++ {
			at := level[i]
			for _, delta := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
				to := [2]uint32{uint32(int(at[0]) + delta[0]), uint32(int(at[1]) + delta[1])}
				if _, seen := battles[to]; seen || !walkable[to] {
					continue
				}
				battles[to] = battles[at]
				if session.enemyAt(to[0], to[1]) != nil {
					battles[to]++
					next = append(next, to)
				} else {
					level = append(level, to)
				}
			}
		}
		level = next
	}
	return battles[boss]
}

// hasWalls is whether the stage's walls change with the moves.
func (session *chapterSession) hasWalls() bool {
	return slices.ContainsFunc(session.template.events, func(event *stageEvent) bool { return event.spring.when == springMoves })
}

// wander makes a move while the walls are in the way of everything: the first
// fleet goes on toward the nearest enemy, as far as the wall that stops it,
// and waits there while another moves.
func wander(t *testing.T, session *chapterSession) {
	t.Helper()
	groups := session.info.GetMainGroupList()
	far := -1
	way := session.wayPastWalls(groups[0])
	for i, at := range way {
		if session.blocked(at[0], at[1]) {
			break
		}
		if !session.occupied(at[0], at[1]) {
			far = i
		}
	}
	if far >= 0 {
		travel(t, session, groups[0], way[far])
		return
	}
	for _, group := range slices.Backward(groups) {
		for _, delta := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
			row, column := uint32(int(group.GetPos().GetRow())+delta[0]), uint32(int(group.GetPos().GetColumn())+delta[1])
			if session.walkableCell(row, column) && !session.blocked(row, column) && session.enemyAt(row, column) == nil && !session.occupied(row, column) {
				travel(t, session, group, [2]uint32{row, column})
				return
			}
		}
	}
}

// wayPastWalls is the way of a fleet to beside the nearest enemy if no wall
// were up.
func (session *chapterSession) wayPastWalls(group *protobuf.GROUPINCHAPTER_P13) [][2]uint32 {
	start := [2]uint32{group.GetPos().GetRow(), group.GetPos().GetColumn()}
	from := map[[2]uint32][2]uint32{start: start}
	for queue := [][2]uint32{start}; len(queue) > 0; queue = queue[1:] {
		at := queue[0]
		if at != start && session.enemyAt(at[0], at[1]) != nil {
			var way [][2]uint32
			for at = from[at]; at != start; at = from[at] {
				way = append([][2]uint32{at}, way...)
			}
			return way
		}
		for _, delta := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
			next := [2]uint32{uint32(int(at[0]) + delta[0]), uint32(int(at[1]) + delta[1])}
			if _, seen := from[next]; !seen && session.walkableCell(next[0], next[1]) {
				from[next] = at
				queue = append(queue, next)
			}
		}
	}
	return nil
}
