package game

// Waves per battle and the area missile (JP wiki 効率的な海域攻略 and the official JP notes of 2022-01-27).

import (
	"context"
	"slices"
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// mapBuilt is the session of a freshly built sortie, as the sortie builds it.
func mapBuilt(t *testing.T, id uint32) *chapterSession {
	t.Helper()
	template := chapterTemplates[id]
	if template == nil {
		t.Fatalf("no template %d", id)
	}
	session := &chapterSession{template: template, info: newChapter(template, sortieFleets{}, 0)}
	session.startWaves()
	return session
}

// enemiesOfMap counts the enemies placed on enemy and elite cells: those
// still standing and all of them.
func enemiesOfMap(session *chapterSession) (standing, all int) {
	for _, grid := range session.template.grids {
		if grid.kind != gridEnemy && grid.kind != gridElite {
			continue
		}
		if cell := session.cell(grid.row, grid.column); cell != nil && cell.GetItemType() == attachEnemy {
			all++
			if cell.GetItemFlag() != cellFlagDisabled {
				standing++
			}
		}
	}
	return
}

// winAgainst wins the battle against a standing enemy, like battle.go.
func winAgainst(t *testing.T, session *chapterSession) {
	t.Helper()
	for _, grid := range session.template.grids {
		if grid.kind != gridEnemy && grid.kind != gridElite {
			continue
		}
		if cell := session.cell(grid.row, grid.column); cell != nil && cell.GetItemType() == attachEnemy && cell.GetItemFlag() != cellFlagDisabled {
			session.mapFleetBattleWon(cell)
			cell.ItemFlag = protoU32(cellFlagDisabled)
			return
		}
	}
	t.Fatal("there is no standing enemy")
}

func protoU32(v uint32) *uint32 { return &v }

// TestEngine_Map_WaveAfterEachBattle: in 2-1 (enemy_refresh 2, 2, 2) wave n
// arrives after the n-th won battle even if an enemy of the previous one is
// still standing: 2 at the start, 2 more after the first, 2 more after the
// second; then, nothing more (the JP wiki's table for 2-1).
func TestEngine_Map_WaveAfterEachBattle(t *testing.T) {
	session := mapBuilt(t, 201)
	if standing, all := enemiesOfMap(session); standing != 2 || all != 2 {
		t.Fatalf("at the start: %d standing of %d (2)", standing, all)
	}
	winAgainst(t, session)
	if got := len(session.spawnWave()); got != 2 {
		t.Errorf("after the 1st battle %d arrived (2), with one of wave 0 standing", got)
	}
	if standing, all := enemiesOfMap(session); standing != 3 || all != 4 {
		t.Errorf("after the 1st: %d standing of %d (3 of 4)", standing, all)
	}
	if got := len(session.spawnWave()); got != 0 {
		t.Errorf("without another battle %d arrived (0)", got)
	}
	winAgainst(t, session)
	if got := len(session.spawnWave()); got != 2 {
		t.Errorf("after the 2nd battle %d arrived (2)", got)
	}
	winAgainst(t, session)
	if got := len(session.spawnWave()); got != 0 {
		t.Errorf("after the 3rd battle %d arrived: no waves are left", got)
	}
	if _, all := enemiesOfMap(session); all != 6 {
		t.Errorf("%d in all (6, the sum of enemy_refresh)", all)
	}
}

// TestEngine_Map_EliteWithoutCell: 4-1 (enemy_refresh 2, 2, 1, 1;
// elite_refresh 1, 0, 0) has no elite cells: wave 0 counts as placed and the
// first battle brings wave 1, not 0 again.
func TestEngine_Map_EliteWithoutCell(t *testing.T) {
	session := mapBuilt(t, 401)
	winAgainst(t, session)
	session.spawnWave()
	if n, _ := session.marker(markWaves); n != 2 {
		t.Errorf("waves placed %d (2)", n)
	}
	// a sortie from before the markers counts it by the cells
	session.ambushed = nil
	if got := session.wavesPlaced(); got != 2 {
		t.Errorf("%d waves deduced (2): the elite without a cell does not count", got)
	}
	if got := session.mapFleetBattles(); got != 1 {
		t.Errorf("deducted %d battles (1)", got)
	}
}

// TestEngine_Map_MissileInArea: the missile damages each fleet of the 3×3
// around the cell, once per fleet, never the boss or outside the area, for 10 %
// of its HP.
func TestEngine_Map_MissileInArea(t *testing.T) {
	official(t)
	session := mapBuilt(t, 201)
	for _, cell := range session.info.CellList {
		setCell(cell, attachNone, 0, 0)
	}
	in := func(r, c, kind uint32) *protobuf.CHAPTERCELLINFO_P13 {
		cell := session.cell(r, c)
		if cell == nil {
			t.Fatalf("no cell %d,%d", r, c)
		}
		setCell(cell, kind, 1, cellFlagActive)
		return cell
	}
	var cells [][2]uint32
	for _, cell := range session.info.CellList {
		cells = append(cells, [2]uint32{cell.GetPos().GetRow(), cell.GetPos().GetColumn()})
	}
	// a center with its eight neighbors and a cell two away
	var center [2]uint32
	there := map[[2]uint32]bool{}
	for _, p := range cells {
		there[p] = true
	}
	found := false
	for _, p := range cells {
		if p[0] == 0 || p[1] < 1 {
			continue
		}
		if there[[2]uint32{p[0] - 1, p[1] - 1}] && there[[2]uint32{p[0] + 1, p[1] + 1}] && there[[2]uint32{p[0], p[1] + 2}] && there[[2]uint32{p[0] - 1, p[1]}] {
			center, found = p, true
			break
		}
	}
	if !found {
		t.Skip("2-1 without a complete 3×3")
	}
	r, c := center[0], center[1]
	diagonal := in(r-1, c-1, attachEnemy)
	side := in(r+1, c+1, attachEnemy)
	boss := in(r-1, c, attachBoss)
	far := in(r, c+2, attachEnemy)
	got := session.missileStrike(r, c).GetAiActList()[0].GetMapUpdate()
	if len(got) != 2 {
		t.Errorf("the missile damaged %d fleets (2: the two of the 3×3)", len(got))
	}
	if diagonal.GetItemData() == 0 || side.GetItemData() == 0 {
		t.Error("a fleet of the 3×3 was left without damage")
	}
	if boss.GetItemData() != 0 || far.GetItemData() != 0 {
		t.Error("it damaged the boss or a fleet outside the 3×3")
	}
	before := diagonal.GetItemData()
	if again := session.missileStrike(r, c).GetAiActList()[0].GetMapUpdate(); len(again) != 0 || diagonal.GetItemData() != before {
		t.Errorf("a second missile damaged the same fleets again: %d", len(again))
	}
}

// TestEngine_Map_AmbushNotCounted: an ambush won, by the messages of the
// battle, counts neither for the star of sinking fleets nor for the boss, which
// comes out after boss_refresh fleets of the map all the same. The sortie's
// kill_count has it, as the client's own.
func TestEngine_Map_AmbushNotCounted(t *testing.T) {
	official(t)
	game, cid, fleet := sortieOfTest(t, 304, []uint32{101171, 102051}, 0) // 3-4
	ctx := context.Background()
	load := func() *chapterSession {
		session, err := loadChapter(ctx, game.DB.Queries, cid)
		if err != nil {
			t.Fatal(err)
		}
		return session
	}
	freeCells := func(session *chapterSession) [][2]uint32 {
		at := session.info.GetMainGroupList()[0].GetPos()
		return slices.DeleteFunc(session.wayOut([2]uint32{at.GetRow(), at.GetColumn()}), func(way [2]uint32) bool { return session.enemyAt(way[0], way[1]) != nil })
	}
	for try := 0; len(freeCells(load())) == 0; try++ { // the draw may leave the fleet with an enemy at every side
		if try == 20 {
			t.Fatal("no free cell next to the fleet in 20 sorties")
		}
		game, cid, fleet = sortieOfTest(t, 304, []uint32{101171, 102051}, 0)
	}
	enemies := func() uint32 {
		progress, err := chapterProgress(ctx, game.DB.Queries, cid, 304)
		if err != nil {
			t.Fatal(err)
		}
		return progress.KillEnemyCount
	}
	for ambush := uint32(1); ambush <= 2; ambush++ {
		session := load()
		free := freeCells(session)
		if len(free) == 0 {
			t.Fatal("no free cell next to the fleet")
		}
		setCell(session.cell(free[0][0], free[0][1]), attachAmbush, session.template.ambushes[0], cellFlagActive)
		if err := session.save(ctx, game.DB.Queries, cid); err != nil {
			t.Fatal(err)
		}
		winAt(t, game, cid, fleet, free[0])
		if session = load(); session.info.GetKillCount() != ambush || enemies() != 0 {
			t.Errorf("after %d ambushes: kill_count %d, %d fleets for the star", ambush, session.info.GetKillCount(), enemies())
		}
	}
	for won := uint32(1); ; won++ {
		session := load()
		var at [2]uint32
		for _, cell := range session.fleetsOnMap() {
			if isFleetCell(cell) {
				at = [2]uint32{cell.GetPos().GetRow(), cell.GetPos().GetColumn()}
			}
		}
		// beside it: what is in between is no matter here
		session.info.GetMainGroupList()[0].Pos = cellPos(at[0], at[1])
		for _, way := range session.wayOut(at) {
			if session.enemyAt(way[0], way[1]) == nil {
				session.info.GetMainGroupList()[0].Pos = cellPos(way[0], way[1])
			}
		}
		if err := session.save(ctx, game.DB.Queries, cid); err != nil {
			t.Fatal(err)
		}
		winAt(t, game, cid, fleet, at)
		session = load()
		if enemies() != won {
			t.Errorf("%d fleets sunk and %d for the star", won, enemies())
		}
		if _, out := session.bossCell(); out != (won >= session.template.bossRefresh) {
			t.Errorf("after %d fleets and 2 ambushes the boss is out: %v (boss_refresh %d)", won, out, session.template.bossRefresh)
		} else if out {
			return
		}
	}
}
