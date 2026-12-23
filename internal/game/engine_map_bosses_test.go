package game

// The stages with several bosses (15-3, 15-4), the fleets chapters 14 and 15
// open with and the waves past enemy_refresh.

import (
	"context"
	"slices"
	"strconv"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestOracle_Map_BossTable: chapter_model_multistageboss as the client has
// it, its stages the ones without a boss of their own in chapter_template.
func TestOracle_Map_BossTable(t *testing.T) {
	client := tableClient(t, "chapter_model_multistageboss")
	if engine := tableEngine(t, "chapter_model_multistageboss"); !normalEqual(engine, client) {
		t.Errorf("the engine has %v, the client %v", engine, client)
	}
	for id := range client {
		number, err := strconv.Atoi(id)
		if err != nil {
			t.Fatal(err)
		}
		template := chapterTemplates[uint32(number)]
		if len(template.bosses) != 0 || len(template.stageBosses) != len(listLua(client[id].(map[string]any)["boss_expedition_id"])) {
			t.Errorf("%s: %d bosses of its own, %d one after another", id, len(template.bosses), len(template.stageBosses))
		}
	}
}

// TestEngine_Map_StageBosses: 15-3 and 15-4, in both modes, bring their
// bosses one after another on their cells: after 3 battles the first, then
// each after the ones it takes since the one before fell (2, and 1), which
// brings as many fleets; the ones before the last are enemies with a boss's
// expedition, and only the last one, the stage's boss, wins the sortie.
// Clearing the map takes the 11 and 14 battles the CN wiki counts besides the
// bosses.
func TestEngine_Map_StageBosses(t *testing.T) {
	official(t)
	for _, stage := range []struct {
		id      uint32
		cells   [][2]uint32
		battles []int
		total   int
	}{{1503, [][2]uint32{{6, 8}, {4, 8}}, []int{3, 2}, 11}, {1504, [][2]uint32{{5, 8}, {3, 4}, {9, 1}}, []int{3, 2, 1}, 14}} {
		for _, loop := range []bool{false, true} {
			t.Run(strconv.Itoa(int(stage.id))+" loop "+strconv.FormatBool(loop), func(t *testing.T) {
				session := stageLaidOut(t, stage.id, loop)
				group, total := session.info.MainGroupList[0], 0
				standingBoss := func() *protobuf.CHAPTERCELLINFO_P13 {
					for _, cell := range session.info.GetCellList() {
						if cell.GetItemFlag() != cellFlagDisabled && (cell.GetItemType() == attachBoss || earlierBoss(cell)) {
							return cell
						}
					}
					return nil
				}
				// an escort in the way of what the test counts isn't on a boss's cell
				beatEscort := func() {
					t.Helper()
					for _, at := range escortCells(session) {
						if !earlierBoss(session.cell(at[0], at[1])) {
							beatCell(t, session, group, at[0], at[1])
							total++
							return
						}
					}
					t.Fatalf("no escort left after %d battles", total)
				}
				for i, battles := range stage.battles {
					for range battles {
						if boss := standingBoss(); boss != nil {
							t.Fatalf("boss %d came before its battles: %v", i+1, boss)
						}
						beatEscort()
					}
					boss := standingBoss()
					if boss == nil {
						t.Fatalf("boss %d didn't come after %d battles", i+1, battles)
					}
					at := [2]uint32{boss.GetPos().GetRow(), boss.GetPos().GetColumn()}
					if at != stage.cells[i] {
						t.Errorf("boss %d on %v (%v)", i+1, at, stage.cells[i])
					}
					last := i == len(stage.battles)-1
					if (boss.GetItemType() == attachBoss) != last {
						t.Errorf("boss %d of %d with item_type %d", i+1, len(stage.battles), boss.GetItemType())
					}
					if strikable(boss) {
						t.Errorf("a strike reaches boss %d", i+1)
					}
					before := len(escortCells(session)) // itself too, but the last
					beatCell(t, session, group, at[0], at[1])
					if session.won() != last {
						t.Errorf("boss %d of %d down: won %v", i+1, len(stage.battles), session.won())
					}
					if !last {
						if came := len(escortCells(session)) - (before - 1); came != stage.battles[i+1] {
							t.Errorf("boss %d down: %d fleets came (%d)", i+1, came, stage.battles[i+1])
						}
					}
				}
				for len(escortCells(session)) > 0 {
					beatEscort()
				}
				if total != stage.total {
					t.Errorf("%d battles besides the bosses to clear the map (%d)", total, stage.total)
				}
			})
		}
	}
}

// TestEngine_Map_StageBossNearby: a fleet pushed onto a boss's cell makes it
// come out next to it.
func TestEngine_Map_StageBossNearby(t *testing.T) {
	official(t)
	session := stageLaidOut(t, 1503, false)
	setCell(session.cell(6, 8), attachEnemy, session.template.enemies[0].id, cellFlagActive)
	session.info.KillCount = proto.Uint32(3)
	boss := session.spawnBoss()
	if boss == nil {
		t.Fatal("no boss after 3 battles")
	}
	if pos := boss.GetPos(); absDiff(pos.GetRow(), 6)+absDiff(pos.GetColumn(), 8) != 1 {
		t.Errorf("the boss came out on (%d, %d), not next to (6, 8)", pos.GetRow(), pos.GetColumn())
	}
}

// TestEngine_Map_StageBossesCount: beating the first boss of 15-3 counts as an
// escort for the stage's stars (the client's writeBack), the last one as its
// boss.
func TestEngine_Map_StageBossesCount(t *testing.T) {
	official(t)
	ctx := context.Background()
	template := chapterTemplates[1503]
	ambush, airAttack := template.isAmbush, template.isAirAttack
	template.isAmbush, template.isAirAttack = false, false
	t.Cleanup(func() { template.isAmbush, template.isAirAttack = ambush, airAttack })
	game, cmd, fleet := sortieOfTest(t, 1503, []uint32{101171, 101031}, 0)
	bosses, escorts := uint32(0), uint32(0)
	for battle := 0; battle < 20; battle++ {
		session, err := loadChapter(ctx, game.DB.Queries, cmd)
		if err != nil {
			t.Fatal(err)
		}
		if session.won() {
			break
		}
		enemies, _ := session.reach(session.info.MainGroupList[0])
		slices.SortStableFunc(enemies, func(a, b [2]uint32) int { // a boss first
			rank := func(at [2]uint32) int {
				if cell := session.cell(at[0], at[1]); cell.GetItemType() == attachBoss || earlierBoss(cell) {
					return 0
				}
				return 1
			}
			return rank(a) - rank(b)
		})
		if len(enemies) == 0 {
			t.Fatal("nothing within reach")
		}
		if session.cell(enemies[0][0], enemies[0][1]).GetItemType() == attachBoss {
			bosses++
		} else {
			escorts++
		}
		winAt(t, game, cmd, fleet, enemies[0])
		progress, err := chapterProgress(ctx, game.DB.Queries, cmd, 1503)
		if err != nil {
			t.Fatal(err)
		}
		if progress.KillBossCount != bosses || progress.KillEnemyCount != escorts {
			t.Fatalf("battle %d: %d bosses and %d escorts counted (%d and %d)", battle+1, progress.KillBossCount, progress.KillEnemyCount, bosses, escorts)
		}
	}
	if bosses != 1 {
		t.Errorf("the sortie isn't won: %d bosses", bosses)
	}
}

// TestEngine_Map_OpeningFleets: the fleets 14-3, 14-4 and chapter 15 open
// with, on their cells (which no wave uses), and what Clearing Mode makes of
// them; with them, the battles of each stage are the ones the CN wiki counts.
func TestEngine_Map_OpeningFleets(t *testing.T) {
	official(t)
	const recon, aviation, special = 3, 9, "jingrui_hm1" // expedition types, and the Special Aviation Fleet's icon
	for id, want := range map[uint32]struct {
		cells  map[[2]uint32]uint32
		clear  int // battles to clear it, the bosses aside
		inLoop bool
	}{
		1403: {map[[2]uint32]uint32{{7, 8}: recon}, 11, false},
		1404: {map[[2]uint32]uint32{{8, 2}: recon}, 12, false},
		1501: {map[[2]uint32]uint32{{2, 2}: aviation, {3, 3}: recon, {4, 2}: recon}, 8, true},
		1502: {map[[2]uint32]uint32{{8, 7}: aviation, {7, 9}: recon, {9, 6}: recon}, 9, true},
		1503: {map[[2]uint32]uint32{{2, 1}: aviation, {4, 2}: recon}, 11, true},
		1504: {map[[2]uint32]uint32{{1, 1}: aviation, {9, 11}: aviation, {8, 10}: recon}, 14, true},
	} {
		for _, loop := range []bool{false, true} {
			session := stageLaidOut(t, id, loop)
			for at, kind := range want.cells {
				cell := session.cell(at[0], at[1])
				if there := cell.GetItemType() == attachEnemy; there != (!loop || want.inLoop) {
					t.Errorf("%d loop %v: a fleet on %v: %v", id, loop, at, there)
					continue
				} else if !there {
					continue
				}
				expedition := expeditionTemplates[cell.GetItemId()]
				if expedition.Type != kind {
					t.Errorf("%d loop %v: an expedition of type %d on %v (%d)", id, loop, expedition.Type, at, kind)
				}
				common := slices.ContainsFunc(session.template.enemies, func(enemy weightedExpedition) bool { return enemy.id == cell.GetItemId() })
				if kind == aviation && common != loop {
					t.Errorf("%d loop %v: fleet %d on %v, the %s one: %v", id, loop, cell.GetItemId(), at, special, !common)
				}
			}
			if loop {
				continue
			}
			total := 0
			for group := session.info.MainGroupList[0]; ; {
				standing := escortCells(session)
				if len(standing) == 0 {
					break
				}
				at := standing[0]
				if !earlierBoss(session.cell(at[0], at[1])) {
					total++
				}
				beatCell(t, session, group, at[0], at[1])
			}
			if total != want.clear {
				t.Errorf("%d: %d battles to clear it (%d)", id, total, want.clear)
			}
		}
	}
}

// TestEngine_Map_EnemyAirSupport: chapter 15 has the enemy's air support
// status (101, strategy 94) until its Special Aviation Fleet is down; 15-4,
// with two, goes to the other status of that strategy (103) after the first.
// Clearing Mode, without them, has none.
func TestEngine_Map_EnemyAirSupport(t *testing.T) {
	official(t)
	effects := tableClient(t, "chapter_status_effect")
	for _, status := range []string{"101", "103"} {
		if effect := effects[status].(map[string]any); effect["strategy"].(float64) != 94 {
			t.Errorf("status %s is strategy %v", status, effect["strategy"])
		}
	}
	for id, stage := range map[uint32]struct {
		fleets [][2]uint32
		status [][]uint32 // with that many of them down
	}{
		1501: {[][2]uint32{{2, 2}}, [][]uint32{{101}, nil}},
		1502: {[][2]uint32{{8, 7}}, [][]uint32{{101}, nil}},
		1503: {[][2]uint32{{2, 1}}, [][]uint32{{101}, nil}},
		1504: {[][2]uint32{{1, 1}, {9, 11}}, [][]uint32{{101}, {103}, nil}},
	} {
		if got := stageLaidOut(t, id, true).info.GetExtraFlagList(); len(got) != 0 {
			t.Errorf("%d: the statuses %v in Clearing Mode", id, got)
		}
		session := stageLaidOut(t, id, false)
		session.statusNews() // told as the map opened
		for down := 0; ; down++ {
			if got := session.info.GetExtraFlagList(); !slices.Equal(got, stage.status[down]) {
				t.Errorf("%d with %d of its aviation fleets down: the statuses %v (%v)", id, down, got, stage.status[down])
			}
			if down == len(stage.fleets) {
				break
			}
			at := stage.fleets[down]
			beatCell(t, session, session.info.MainGroupList[0], at[0], at[1])
			added, removed := session.statusNews()
			if !slices.Equal(added, stage.status[down+1]) || !slices.Equal(removed, stage.status[down]) {
				t.Errorf("%d: aviation fleet %d down, the client gets %v and loses %v", id, down+1, added, removed)
			}
		}
	}
}

// TestEngine_Map_WavesPastEnemyRefresh: the stage with enemy_refresh 1,
// elite_refresh 0, 1 and ai_refresh 0, 0, 1 brings a fleet, an elite and a
// Siren fleet, one after each battle, and the boss after the three.
func TestEngine_Map_WavesPastEnemyRefresh(t *testing.T) {
	official(t)
	session := stageLaidOut(t, 2100327, false)
	template := session.template
	if !slices.Equal(template.enemyRefresh, []int{1}) || !slices.Equal(template.eliteRefresh, []int{0, 1}) || !slices.Equal(template.aiRefresh, []int{0, 0, 1}) {
		t.Fatalf("the stage changed: %v, %v, %v", template.enemyRefresh, template.eliteRefresh, template.aiRefresh)
	}
	group := session.info.MainGroupList[0]
	for battle, sirens := range []int{0, 0, 1} {
		if got := session.championsLeft(); got != sirens {
			t.Fatalf("after %d battles: %d Siren fleets (%d)", battle, got, sirens)
		}
		var at [2]uint32
		if sirens > 0 {
			pos := session.info.GetAiList()[0].GetPos()
			at = [2]uint32{pos.GetRow(), pos.GetColumn()}
		} else {
			standing := escortCells(session)
			if len(standing) != 1 {
				t.Fatalf("after %d battles: %d fleets (1)", battle, len(standing))
			}
			at = standing[0]
		}
		beatCell(t, session, group, at[0], at[1])
	}
	if _, there := session.bossCell(); !there {
		t.Error("no boss after the three")
	}
}

// TestEngine_Map_StageBossStanding: while a boss stands, winning other battles
// brings neither the fleets it leaves nor the next one; they come as it falls,
// on the enemies' cells.
func TestEngine_Map_StageBossStanding(t *testing.T) {
	official(t)
	for id, next := range map[uint32]int{1503: 2, 1504: 2} {
		session := stageLaidOut(t, id, false)
		group := session.info.MainGroupList[0]
		escort := func() [2]uint32 {
			t.Helper()
			for _, at := range escortCells(session) {
				if !earlierBoss(session.cell(at[0], at[1])) {
					return at
				}
			}
			t.Fatalf("%d: no escort left", id)
			return [2]uint32{}
		}
		for range 3 {
			at := escort()
			beatCell(t, session, group, at[0], at[1])
		}
		boss, there := session.bossCell()
		if !there {
			t.Fatalf("%d: no boss after 3 battles", id)
		}
		at, before := escort(), len(escortCells(session))
		if came := beatCell(t, session, group, at[0], at[1]); len(came) != 0 || len(escortCells(session)) != before-1 {
			t.Errorf("%d: with the first boss standing, another battle brought %v", id, came)
		}
		came := beatCell(t, session, group, boss[0], boss[1])
		if len(came) != next {
			t.Errorf("%d: the first boss left %d fleets (%d)", id, len(came), next)
		}
		for _, cell := range came {
			for _, grid := range session.template.grids {
				if grid.row == cell.GetPos().GetRow() && grid.column == cell.GetPos().GetColumn() && grid.kind != gridEnemy {
					t.Errorf("%d: a fleet on (%d, %d), which isn't an enemy's cell but of kind %d", id, grid.row, grid.column, grid.kind)
				}
			}
		}
	}
}

// TestEngine_Map_NearestFree: what comes out next to its cell takes the
// nearest one a fleet can sail to with nobody and nothing on it; a sunk
// enemy's is free.
func TestEngine_Map_NearestFree(t *testing.T) {
	const enemy = 1
	session := &chapterSession{template: &chapterTemplate{}, info: &protobuf.CURRENTCHAPTERINFO{}}
	for row := uint32(1); row <= 5; row++ {
		for column := uint32(1); column <= 5; column++ {
			session.template.grids = append(session.template.grids, chapterGrid{row: row, column: column, walkable: row != 2 || column != 3})
			cell := &protobuf.CHAPTERCELLINFO_P13{Pos: cellPos(row, column)}
			setCell(cell, attachNone, 0, cellFlagActive)
			session.info.CellList = append(session.info.CellList, cell)
		}
	}
	at := [2]uint32{3, 3}
	nearest := func(want [2]uint32, why string) {
		t.Helper()
		pos := session.nearestFree(at).GetPos()
		if got := [2]uint32{pos.GetRow(), pos.GetColumn()}; got != want {
			t.Errorf("%s: %v (%v)", why, got, want)
		}
	}
	nearest(at, "nobody there")
	// (2, 3) is land; the others beside it, the player's, a Siren fleet's, an
	// enemy's and a box's
	session.info.MainGroupList = []*protobuf.GROUPINCHAPTER_P13{{Id: proto.Uint32(1), Pos: cellPos(3, 3)}, {Id: proto.Uint32(2), Pos: cellPos(3, 2)}}
	siren := &protobuf.CHAPTERCELLINFO_P13{Pos: cellPos(3, 4)}
	setCell(siren, attachChampion, enemy, cellFlagActive)
	session.info.AiList = []*protobuf.CHAPTERCELLINFO_P13{siren}
	setCell(session.cell(4, 3), attachEnemy, enemy, cellFlagActive)
	pos := session.nearestFree(at).GetPos()
	if absDiff(pos.GetRow(), 3)+absDiff(pos.GetColumn(), 3) != 2 {
		t.Errorf("with the cells beside it taken: (%d, %d)", pos.GetRow(), pos.GetColumn())
	}
	setCell(session.cell(4, 3), attachEnemy, enemy, cellFlagDisabled)
	nearest([2]uint32{4, 3}, "a sunk enemy's cell beside it")
	setCell(session.cell(4, 3), attachBox, enemy, cellFlagActive)
	if session.nearestFree(at) == session.cell(4, 3) {
		t.Error("on the cell of a box")
	}
}
