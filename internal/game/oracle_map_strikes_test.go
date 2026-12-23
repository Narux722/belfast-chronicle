package game

// Tests of the map's attack strategies.

import (
	"context"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// mapWithSupport saves a sortie to the stage with a fleet (ships 1) and a
// support one (ship 2), their given strategies, and returns it.
func mapWithSupport(t *testing.T, game *Game, commanderID, stage uint32, cleared bool) *chapterSession {
	t.Helper()
	fleets := sortieFleets{
		main:    []sortieFleet{{team: &protobuf.TEAM_INFO{Id: proto.Uint32(1), ShipList: []uint32{1}}}},
		support: []sortieFleet{{team: &protobuf.TEAM_INFO{ShipList: []uint32{2, 3, 4}}}},
	}
	session := &chapterSession{template: chapterTemplateFor(stage, cleared)}
	session.info = newChapter(session.template, fleets, 0)
	for _, cell := range session.info.CellList { // the empty map
		setCell(cell, attachNone, 0, cellFlagActive)
	}
	setLoopMode(session.info, &protobuf.CS_13101{}, cleared)
	giveSupportStrategies(session)
	if err := session.save(context.Background(), game.DB.Queries, commanderID); err != nil {
		t.Fatal(err)
	}
	return session
}

// enemyIn places an enemy (or the boss) in the saved sortie.
func enemyIn(t *testing.T, game *Game, commanderID uint32, cells map[[2]uint32]uint32) {
	t.Helper()
	ctx := context.Background()
	session, _ := loadChapter(ctx, game.DB.Queries, commanderID)
	for pos, kind := range cells {
		cell := session.cell(pos[0], pos[1])
		if cell == nil {
			t.Fatalf("no cell %v", pos)
		}
		setCell(cell, kind, 1, cellFlagActive)
	}
	if err := session.save(ctx, game.DB.Queries, commanderID); err != nil {
		t.Fatal(err)
	}
}

// freeCells are walkable cells of the stage: a row with five consecutive
// columns and the one above.
func zoneOfAttack(t *testing.T, template *chapterTemplate) (uint32, uint32) {
	t.Helper()
	theWalkable := map[[2]uint32]bool{}
	for _, g := range template.grids {
		theWalkable[[2]uint32{g.row, g.column}] = g.walkable
	}
	for _, g := range template.grids {
		if g.row < 1 || g.column < 2 {
			continue
		}
		ok := true
		for dr := uint32(0); dr <= 1; dr++ {
			for c := g.column - 2; c <= g.column+2; c++ {
				ok = ok && theWalkable[[2]uint32{g.row - dr, c}]
			}
		}
		if ok {
			return g.row, g.column
		}
	}
	t.Fatal("no walkable 2 × 5 area")
	return 0, 0
}

// TestEngine_Map_SupportAir: 15-x's support fleet brings 2 airstrikes (1 in
// clearing mode) in box_strategy_list; each, with ActType TargetDown, takes
// 10 % HP (item_data + 1000) from each non-boss enemy in rows row-1 and row,
// columns column±2 (EN wiki, medium), sends them in map_update and spends a
// use; without uses, a refusal.
func TestEngine_Map_SupportAir(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, date(2026, 12, 2, 12, 0))
	session := mapWithSupport(t, game, c.ID, 1501, false)
	support := session.info.GetSupportGroupList()[0]
	if strategyList(support.GetBoxStrategyList())[strategyAirSupport] != airSupportUses || strategyList(support.GetBoxStrategyList())[strategyExpel] != expelMost {
		t.Fatalf("support fleet strategies: %v", support.GetBoxStrategyList())
	}
	row, column := zoneOfAttack(t, session.template)
	inside, aboveCell, outside, boss := [2]uint32{row, column + 2}, [2]uint32{row - 1, column - 2}, [2]uint32{row - 2, column}, [2]uint32{row, column}
	enemyIn(t, game, c.ID, map[[2]uint32]uint32{inside: attachEnemy, aboveCell: attachEnemy, boss: attachBoss})
	if cell := session.cell(outside[0], outside[1]); cell != nil && session.walkableCell(outside[0], outside[1]) {
		enemyIn(t, game, c.ID, map[[2]uint32]uint32{outside: attachEnemy})
	}
	attack := func() *protobuf.SC_13104 {
		return operation(t, game, c.ID, &protobuf.CS_13103{Act: proto.Uint32(opStrategy), GroupId: proto.Uint32(support.GetId()), ActArg_1: proto.Uint32(strategyAirSupport), ActArg_2: proto.Uint32(row), ActArg_3: proto.Uint32(column)})
	}
	r := attack()
	if r.GetResult() != 0 || len(r.GetAiActList()) != 1 || r.GetAiActList()[0].GetActType() != actTypeTargetDown {
		t.Fatalf("air support: result %d, ai_act_list %v", r.GetResult(), r.GetAiActList())
	}
	hit := map[[2]uint32]uint32{}
	for _, cell := range r.GetAiActList()[0].GetMapUpdate() {
		hit[[2]uint32{cell.GetPos().GetRow(), cell.GetPos().GetColumn()}] = cell.GetItemData()
	}
	if hit[inside] != airSupportDamage || hit[aboveCell] != airSupportDamage || len(hit) != 2 {
		t.Errorf("hit %v: they had to be %v and %v with 1000 (neither the boss nor the outside one)", hit, inside, aboveCell)
	}
	saved, _ := loadChapter(context.Background(), game.DB.Queries, c.ID)
	if saved.cell(boss[0], boss[1]).GetItemData() != 0 || saved.cell(inside[0], inside[1]).GetItemData() != airSupportDamage {
		t.Errorf("saved: boss %d, hit %d", saved.cell(boss[0], boss[1]).GetItemData(), saved.cell(inside[0], inside[1]).GetItemData())
	}
	if got := strategyList(saved.info.GetSupportGroupList()[0].GetBoxStrategyList())[strategyAirSupport]; got != airSupportUses-1 {
		t.Errorf("%d airstrikes left", got)
	}
	attack()
	if r := attack(); r.GetResult() == 0 {
		t.Error("one airstrike more than the support fleet's went through")
	}

	c2 := newTestCommander(t, game.DB, date(2026, 12, 2, 12, 0))
	if got := strategyList(mapWithSupport(t, game, c2.ID, 1501, true).info.GetSupportGroupList()[0].GetBoxStrategyList())[strategyAirSupport]; got != airSupportLoopUses {
		t.Errorf("in clearing mode the support fleet brings %d airstrikes", got)
	}
	// Tactical Isolation: chapter 15 in both modes, 16-3 and 16-4 in Clearing Mode
	for id, first := range map[uint32]uint32{1501: expelMost, 1504: expelMost, 1603: 0, 1604: 0} {
		for loop, want := range map[bool]uint32{false: first, true: expelMost} {
			c := newTestCommander(t, game.DB, date(2026, 12, 2, 12, 0))
			strategies := strategyList(mapWithSupport(t, game, c.ID, id, loop).info.GetSupportGroupList()[0].GetBoxStrategyList())
			if strategies[strategyExpel] != want || strategies[strategyAirSupport] == 0 {
				t.Errorf("%d, clearing %v: %v (%d isolations)", id, loop, strategies, want)
			}
		}
	}
	c3 := newTestCommander(t, game.DB, date(2026, 12, 2, 12, 0))
	if got := mapWithSupport(t, game, c3.ID, 1601, false).info.GetSupportGroupList()[0].GetBoxStrategyList(); len(got) != 0 {
		t.Errorf("16-1's support submarines bring strategies: %v", got)
	}
}

// expelMost are the Isolations of a whole support fleet, three carriers.
const expelMost = 2

// TestEngine_Map_IsolationPerCarrier: one support carrier brings the airstrike
// and no Isolation, two bring one and three two.
func TestEngine_Map_IsolationPerCarrier(t *testing.T) {
	official(t)
	for carriers, want := range map[int]uint32{1: 0, 2: 1, 3: 2} {
		session := &chapterSession{template: chapterTemplateFor(1501, false)}
		session.info = newChapter(session.template, sortieFleets{
			main:    []sortieFleet{{team: &protobuf.TEAM_INFO{Id: proto.Uint32(1), ShipList: []uint32{1}}}},
			support: []sortieFleet{{team: &protobuf.TEAM_INFO{ShipList: []uint32{2, 3, 4}[:carriers]}}},
		}, 0)
		giveSupportStrategies(session)
		strategies := strategyList(session.info.GetSupportGroupList()[0].GetBoxStrategyList())
		if strategies[strategyExpel] != want || strategies[strategyAirSupport] != airSupportUses {
			t.Errorf("%d carriers: %v", carriers, strategies)
		}
	}
}

// TestOracle_Map_Isolation: Tactical Isolation takes the enemy at
// (act_arg_2, act_arg_3) to the empty cell next to it (act_arg_4,
// act_arg_5) with its HP, answers ActType_Expel with the enemy on its new
// cell (ChapterExpelAIAction clears the old one) and spends a use; for the
// boss, far away or to an occupied cell, a refusal.
func TestOracle_Map_Isolation(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, date(2026, 12, 2, 12, 0))
	session := mapWithSupport(t, game, c.ID, 1501, false)
	support := session.info.GetSupportGroupList()[0]
	row, column := zoneOfAttack(t, session.template)
	origin, destination, far := [2]uint32{row, column}, [2]uint32{row, column + 1}, [2]uint32{row, column + 2}
	enemyIn(t, game, c.ID, map[[2]uint32]uint32{origin: attachEnemy})
	{
		s, _ := loadChapter(context.Background(), game.DB.Queries, c.ID)
		s.cell(origin[0], origin[1]).ItemData = proto.Uint32(1234)
		s.save(context.Background(), game.DB.Queries, c.ID)
	}
	move := func(of, a [2]uint32) *protobuf.SC_13104 {
		return operation(t, game, c.ID, &protobuf.CS_13103{Act: proto.Uint32(opStrategy), GroupId: proto.Uint32(support.GetId()), ActArg_1: proto.Uint32(strategyExpel), ActArg_2: proto.Uint32(of[0]), ActArg_3: proto.Uint32(of[1]), ActArg_4: proto.Uint32(a[0]), ActArg_5: proto.Uint32(a[1])})
	}
	if r := move(origin, far); r.GetResult() == 0 {
		t.Error("isolation two cells away went through")
	}
	r := move(origin, destination)
	if r.GetResult() != 0 || len(r.GetAiActList()) != 1 || r.GetAiActList()[0].GetActType() != actTypeExpel {
		t.Fatalf("isolation: result %d, %v", r.GetResult(), r.GetAiActList())
	}
	act := r.GetAiActList()[0]
	if act.GetAiPos().GetRow() != origin[0] || act.GetAiPos().GetColumn() != origin[1] || len(act.GetMapUpdate()) != 1 {
		t.Fatalf("ai_act %v", act)
	}
	if fresh := act.GetMapUpdate()[0]; fresh.GetPos().GetColumn() != destination[1] || fresh.GetItemType() != attachEnemy || fresh.GetItemData() != 1234 {
		t.Errorf("the moved enemy: %v", fresh)
	}
	saved, _ := loadChapter(context.Background(), game.DB.Queries, c.ID)
	if saved.cell(origin[0], origin[1]).GetItemType() != attachNone || saved.cell(destination[0], destination[1]).GetItemType() != attachEnemy {
		t.Errorf("saved: origin %v, destination %v", saved.cell(origin[0], origin[1]), saved.cell(destination[0], destination[1]))
	}
	if got := strategyList(saved.info.GetSupportGroupList()[0].GetBoxStrategyList())[strategyExpel]; got != expelMost-1 {
		t.Errorf("%d isolations left", got)
	}
	enemyIn(t, game, c.ID, map[[2]uint32]uint32{origin: attachBoss})
	if r := move(origin, [2]uint32{row - 1, column}); r.GetResult() == 0 {
		t.Error("isolating the boss went through")
	}
	enemyIn(t, game, c.ID, map[[2]uint32]uint32{origin: attachEnemy})
	if r := move(destination, origin); r.GetResult() == 0 {
		t.Error("isolating to an occupied cell went through")
	}
}

// sortieWithMissile sorties to 1-2 with a ship that brings the missile
// (strategy_list) and places an enemy and the boss on the map; gives the
// game, the commander and the two cells.
func sortieWithMissile(t *testing.T) (*Game, uint32, [2]uint32, [2]uint32) {
	t.Helper()
	ship, _ := shipWithStrategy(t, strategyMissile)
	game, cid, _ := sortieOfTest(t, 102, []uint32{ship}, 0)
	session, _ := loadChapter(context.Background(), game.DB.Queries, cid)
	var free [][2]uint32
	for _, cell := range session.info.CellList {
		if cell.GetItemType() == attachNone && session.walkableCell(cell.GetPos().GetRow(), cell.GetPos().GetColumn()) && !session.occupied(cell.GetPos().GetRow(), cell.GetPos().GetColumn()) {
			free = append(free, [2]uint32{cell.GetPos().GetRow(), cell.GetPos().GetColumn()})
		}
	}
	enemyIn(t, game, cid, map[[2]uint32]uint32{free[0]: attachEnemy, free[1]: attachBoss})
	return game, cid, free[0], free[1]
}

func missile(t *testing.T, game *Game, cid uint32, a [2]uint32) *protobuf.SC_13104 {
	return operation(t, game, cid, &protobuf.CS_13103{Act: proto.Uint32(opStrategy), GroupId: proto.Uint32(1), ActArg_1: proto.Uint32(strategyMissile), ActArg_2: proto.Uint32(a[0]), ActArg_3: proto.Uint32(a[1])})
}

// TestEngine_Map_Missile: the ship's missile explodes on the chosen cell: it
// takes from the enemy what the extension point says (here the test sets
// 10 %), from the boss nothing; it answers TargetDown and spends the ship's
// use (ship_strategy_list); without uses, a refusal.
func TestEngine_Map_Missile(t *testing.T) {
	official(t)
	withVariable(t, &missileDamageExt, func() uint32 { return fullHP / 10 })
	missileOfShip(t)
}

// missileOfShip is TestEngine_Map_Missile's body: it expects 10 % damage to
// the enemy.
func missileOfShip(t *testing.T) {
	t.Helper()
	game, cid, enemy, boss := sortieWithMissile(t)
	r := missile(t, game, cid, enemy)
	if r.GetResult() != 0 || len(r.GetAiActList()) != 1 || r.GetAiActList()[0].GetActType() != actTypeTargetDown {
		t.Fatalf("misil: result %d, %v", r.GetResult(), r.GetAiActList())
	}
	// the target loses 10 % (the other fleets of the 3×3, if any, too:
	// TestEngine_Map_MissileInArea)
	hit := false
	for _, cell := range r.GetAiActList()[0].GetMapUpdate() {
		if cell.GetPos().GetRow() == enemy[0] && cell.GetPos().GetColumn() == enemy[1] {
			hit = cell.GetItemData() == fullHP/10
		}
	}
	if !hit {
		t.Errorf("the missile on the enemy: %v (1000 at %v)", r.GetAiActList()[0].GetMapUpdate(), enemy)
	}
	saved, _ := loadChapter(context.Background(), game.DB.Queries, cid)
	if got := strategyList(saved.info.MainGroupList[0].GetShipStrategyList())[strategyMissile]; got != 1 {
		t.Errorf("ship_strategy_list[18] = %d", got)
	}
	if r := missile(t, game, cid, boss); r.GetResult() == 0 {
		t.Error("a second missile (the ship brings one) went through")
	}
	// the missile on the boss does it no damage (the 3×3 does reach another
	// fleet next to it, TestEngine_Map_MissileInArea)
	game, cid, _, boss = sortieWithMissile(t)
	r = missile(t, game, cid, boss)
	if r.GetResult() != 0 {
		t.Fatalf("the missile on the boss: result %d", r.GetResult())
	}
	for _, cell := range r.GetAiActList()[0].GetMapUpdate() {
		if cell.GetItemType() == attachBoss {
			t.Errorf("the missile damaged the boss: %v", cell)
		}
	}
}
