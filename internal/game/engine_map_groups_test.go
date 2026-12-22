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
// handleFinishStage and handleChapterBattleResult do.
func beatCell(t *testing.T, session *chapterSession, group *protobuf.GROUPINCHAPTER_P13, row, column uint32) []*protobuf.CHAPTERCELLINFO_P13 {
	t.Helper()
	group.Pos = cellPos(row, column)
	cell := session.enemyAt(row, column)
	if cell == nil {
		t.Fatalf("%d: nothing to fight on (%d, %d)", session.template.id, row, column)
	}
	session.mapFleetBattleWon(cell)
	session.gainVisibility(group, cell)
	if cell.GetItemType() == attachAmbush {
		setCell(cell, attachNone, 0, 0)
	} else {
		cell.ItemFlag = proto.Uint32(cellFlagDisabled)
	}
	group.KillCount = proto.Uint32(group.GetKillCount() + 1)
	session.info.KillCount = proto.Uint32(session.info.GetKillCount() + 1)
	came := session.spawnWave()
	came = append(came, session.followingBoss()...)
	if boss := session.spawnBoss(); boss != nil {
		came = append(came, boss)
	}
	return came
}

// reach is what a fleet can go and fight from where it stands, nearest
// first: enemies are fought where the walk ends, not walked through.
func (session *chapterSession) reach(group *protobuf.GROUPINCHAPTER_P13) (enemies [][2]uint32, cells map[[2]uint32]int) {
	walkable := map[[2]uint32]bool{}
	for _, grid := range session.template.grids {
		walkable[[2]uint32{grid.row, grid.column}] = grid.walkable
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
		for _, delta := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
			next := [2]uint32{uint32(int(at[0]) + delta[0]), uint32(int(at[1]) + delta[1])}
			if _, seen := cells[next]; !seen && walkable[next] {
				cells[next] = cells[at] + 1
				queue = append(queue, next)
			}
		}
	}
	return enemies, cells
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

// TestEngine_Map_FogSpawns: 16-3 and 16-4 open with a fleet on every spawn
// cell of the wikis' maps, 12 and 13, in both modes, all on walkable cells;
// the boss's cell is then 5 and 4 battles away, the least the wikis give; and
// clearing the map takes 12 and 14 battles, 16-4's last fleet coming when no
// other is left.
func TestEngine_Map_FogSpawns(t *testing.T) {
	official(t)
	for _, stage := range []struct {
		id                    uint32
		cells, toBoss, battle int
	}{{1603, 12, 5, 12}, {1604, 13, 4, 14}} {
		for _, loop := range []bool{false, true} {
			t.Run(strconv.Itoa(int(stage.id))+" loop "+strconv.FormatBool(loop), func(t *testing.T) {
				session := stageLaidOut(t, stage.id, loop)
				standing := escortCells(session)
				if len(standing) != stage.cells {
					t.Fatalf("%d fleets on the map that opens (%d)", len(standing), stage.cells)
				}
				for _, at := range standing {
					if !session.walkableCell(at[0], at[1]) {
						t.Errorf("a fleet on %v, which isn't walkable", at)
					}
					if !slices.ContainsFunc(session.template.enemies, func(enemy weightedExpedition) bool {
						return enemy.id == session.cell(at[0], at[1]).GetItemId()
					}) {
						t.Errorf("fleet %d isn't in expedition_id_weight_list", session.cell(at[0], at[1]).GetItemId())
					}
				}
				if got := battlesToBossCell(session); got != stage.toBoss {
					t.Errorf("%d battles in the way of the boss (%d)", got, stage.toBoss)
				}
				total := 0
				for left := standing; len(left) > 0; left = escortCells(session) {
					beatCell(t, session, session.info.MainGroupList[0], left[0][0], left[0][1])
					total++
				}
				if total != stage.battle {
					t.Errorf("%d battles to clear the map (%d)", total, stage.battle)
				}
			})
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
