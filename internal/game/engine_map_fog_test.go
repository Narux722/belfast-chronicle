package game

// The fog of war of 16-3 and 16-4: the visibility a fleet enters with, how it
// grows, the boss it brings, what it uncovers and the land bases.

import (
	"context"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Map_FogStartVisibility: the level a fleet enters with is the
// client's by its aviation (chapter_model_fog.attr_air; the wikis' 0 to 800,
// 801 to 1700 and 1701 on).
func TestEngine_Map_FogStartVisibility(t *testing.T) {
	for aviation, want := range map[float64]uint32{0: 1, 800: 1, 801: 2, 1700: 2, 1701: 3, 5000: 3, 200000: 3} {
		if got := startVisibility(aviation); got != want {
			t.Errorf("aviation %v: level %d (%d)", aviation, got, want)
		}
	}
}

// TestEngine_Map_FogStartVisibilityOfFleets: a sortie's fleets enter the fog
// with the level of the aviation the formation screen shows, their augments'
// included; outside the fog, and in Clearing Mode, they have none.
func TestEngine_Map_FogStartVisibilityOfFleets(t *testing.T) {
	official(t)
	ctx := context.Background()
	game := newGame(t)
	cmd := newTestCommander(t, game.DB, time.Now()).ID
	laffey := newShips(t, game, cmd, 1)[0]
	// three of the carrier with the most aviation at level 125 that alone
	// stays under 801
	carrier, most := uint32(0), 0.0
	for id := range ownableShips {
		air := shipReconProperty(reconShip{ship: db.Ship{TemplateID: id, Level: 125, Intimacy: 5000}, slots: make([]uint32, shipEquipSlots)}, nil, nil, reconAir)
		if air > most && air < 700 {
			carrier, most = id, air
		}
	}
	var carriers []uint32
	inTx(t, game, cmd, func(tx *Tx) error {
		for range 3 {
			ship, err := tx.AddShip(carrier)
			if err != nil {
				return err
			}
			carriers = append(carriers, ship.GetId())
			if err := tx.UpdateShipBattleState(ctx, db.UpdateShipBattleStateParams{Level: 125, Intimacy: 5000, Energy: 150, ID: ship.GetId(), CommanderID: cmd}); err != nil {
				return err
			}
		}
		return nil
	})
	// a carrier's aviation as it stands, with the gear it comes with
	row, err := game.DB.GetShip(ctx, db.GetShipParams{ID: carriers[0], CommanderID: cmd})
	if err != nil {
		t.Fatal(err)
	}
	gear, err := game.DB.ListShipEquipments(ctx, carriers[0])
	if err != nil {
		t.Fatal(err)
	}
	slots := make([]uint32, shipEquipSlots)
	for _, piece := range gear {
		slots[piece.Pos-1] = piece.EquipID
	}
	best := math.Floor(shipReconProperty(reconShip{ship: row, slots: slots}, nil, nil, reconAir))
	if best > 800 || 3*best <= 800 {
		t.Fatalf("a carrier (%d) of %v aviation: this needs one under 801 and three over it", carrier, best)
	}
	enter := func(id uint32, loop bool, fleets ...[]uint32) []uint32 {
		t.Helper()
		session := stageLaidOut(t, id, loop)
		session.info.MainGroupList = nil
		for i, ships := range fleets {
			session.info.MainGroupList = append(session.info.MainGroupList, newGroup(&protobuf.TEAM_INFO{ShipList: ships}, uint32(i)+1, cellPos(4, 0), 5))
		}
		if err := game.setStartVisibility(ctx, cmd, session); err != nil {
			t.Fatal(err)
		}
		var levels []uint32
		for _, group := range session.info.MainGroupList {
			levels = append(levels, group.GetVisionLv())
		}
		return levels
	}
	if got := enter(1603, false, []uint32{laffey}, carriers); !slices.Equal(got, []uint32{1, startVisibility(3 * best)}) || got[1] < 2 {
		t.Errorf("a destroyer alone and three carriers of %v: levels %v", best, got)
	}
	if got := enter(1603, true, carriers); got[0] != 0 {
		t.Errorf("a visibility of %d in Clearing Mode, which has no fog", got[0])
	}
	if got := enter(1602, false, carriers); got[0] != 0 {
		t.Errorf("a visibility of %d on 16-2, which has no fog", got[0])
	}

	// an augment's aviation counts: one that takes the carrier past 800
	template := uint32(0)
	for id, config := range spweapons {
		if config.Attribute1 == attributeAir && (template == 0 || config.Value1 > spweapons[template].Value1) {
			template = id
		}
	}
	rolled := uint32(801 - best)
	augment, err := game.DB.CreateSpWeapon(ctx, db.CreateSpWeaponParams{CommanderID: cmd, TemplateID: template, Attr1: rolled})
	if err != nil {
		t.Fatal(err)
	}
	if got := enter(1603, false, carriers[:1]); got[0] != 1 {
		t.Fatalf("a carrier of %v alone enters with level %d", best, got[0])
	}
	if err := game.DB.EquipSpWeapon(ctx, db.EquipSpWeaponParams{ShipID: carriers[0], SpweaponID: augment.ID}); err != nil {
		t.Fatal(err)
	}
	if got := enter(1603, false, carriers[:1]); got[0] != 2 {
		t.Errorf("with an augment of %v + %d the carrier of %v enters with level %d (2)", spweapons[template].Value1, rolled, best, got[0])
	}
}

// TestEngine_Map_FogBoss: in the fog the boss comes when the fleets'
// visibility together reaches boss_refresh, 9 on 16-3 and 10 on 16-4: with
// both fleets at level 3, after 3 and 4 battles, whoever fights them; an
// ambush gives no visibility. In Clearing Mode there is no fog and it comes
// after 5 and 4 battles.
func TestEngine_Map_FogBoss(t *testing.T) {
	official(t)
	for _, stage := range []struct {
		id      uint32
		loop    bool
		levels  [2]uint32
		battles int
	}{
		{1603, false, [2]uint32{3, 3}, 3}, {1604, false, [2]uint32{3, 3}, 4},
		{1603, false, [2]uint32{1, 1}, 7}, {1604, false, [2]uint32{1, 2}, 7},
		{1603, true, [2]uint32{0, 0}, 5}, {1604, true, [2]uint32{0, 0}, 4},
	} {
		session := stageLaidOut(t, stage.id, stage.loop)
		groups := session.info.MainGroupList
		for i, group := range groups {
			group.VisionLv = proto.Uint32(stage.levels[i])
		}
		if !stage.loop {
			// an ambush won first: it counts as a battle and gives no visibility
			ambush := session.cell(0, 0)
			setCell(ambush, attachAmbush, session.template.ambushes[0], cellFlagActive)
			beatCell(t, session, groups[0], 0, 0)
			if got := groups[0].GetVisionLv(); got != stage.levels[0] {
				t.Errorf("%d: an ambush left the visibility at %d (%d)", stage.id, got, stage.levels[0])
			}
		}
		for battle := 1; ; battle++ {
			standing := escortCells(session)
			if len(standing) == 0 {
				t.Fatalf("%d loop %v: nothing left to fight after %d battles and no boss", stage.id, stage.loop, battle-1)
			}
			beatCell(t, session, groups[battle%2], standing[0][0], standing[0][1])
			if _, there := session.bossCell(); there {
				if battle != stage.battles {
					t.Errorf("%d loop %v from levels %v: the boss after %d battles (%d)", stage.id, stage.loop, stage.levels, battle, stage.battles)
				}
				break
			}
			if battle > stage.battles {
				t.Errorf("%d loop %v from levels %v: no boss after %d battles (%d)", stage.id, stage.loop, stage.levels, battle, stage.battles)
				break
			}
		}
		if fogged := groups[0].GetVisionLv() != 0; fogged == stage.loop {
			t.Errorf("%d loop %v: a fleet with visibility %d", stage.id, stage.loop, groups[0].GetVisionLv())
		}
	}
}

// TestEngine_Map_FogSavedSortie: a sortie in the fog saved without its
// visibility comes back with the first level, the least the client can open.
func TestEngine_Map_FogSavedSortie(t *testing.T) {
	ctx := context.Background()
	game := newGame(t)
	cmd := newTestCommander(t, game.DB, time.Now()).ID
	session := stageLaidOut(t, 1604, false)
	session.info.MainGroupList[0].VisionLv = proto.Uint32(0)
	session.info.MainGroupList[1].VisionLv = proto.Uint32(4)
	if err := session.save(ctx, game.DB.Queries, cmd); err != nil {
		t.Fatal(err)
	}
	loaded, err := loadChapter(ctx, game.DB.Queries, cmd)
	if err != nil {
		t.Fatal(err)
	}
	if got := loaded.info.MainGroupList; got[0].GetVisionLv() != 1 || got[1].GetVisionLv() != 4 {
		t.Errorf("visibility %d and %d (1 and 4)", got[0].GetVisionLv(), got[1].GetVisionLv())
	}
}

// TestEngine_Map_FogLandBases: the land bases of 16-3 and 16-4 stand on their
// cells (land_based) outside Clearing Mode, don't count as enemies, and the
// airstrike destroys the ones in its area that a fleet uncovers; what the fog
// covers it doesn't reach.
func TestEngine_Map_FogLandBases(t *testing.T) {
	official(t)
	for id, bases := range map[uint32][][3]uint32{
		1603: {{5, 10, 101}, {1, 3, 103}},
		1604: {{7, 10, 103}, {7, 6, 102}, {0, 2, 101}},
	} {
		for _, loop := range []bool{false, true} {
			session := stageLaidOut(t, id, loop)
			found := 0
			for _, cell := range session.info.GetCellList() {
				if cell.GetItemType() == attachLandBase {
					found++
				}
			}
			if want := len(bases); loop && found != 0 || !loop && found != want {
				t.Errorf("%d loop %v: %d land bases", id, loop, found)
			}
			if loop {
				continue
			}
			for _, base := range bases {
				cell := session.cell(base[0], base[1])
				if cell.GetItemType() != attachLandBase || cell.GetItemId() != base[2] || cell.GetItemFlag() != cellFlagActive {
					t.Errorf("%d: %v on (%d, %d), not the base %d", id, cell, base[0], base[1], base[2])
				}
			}
			if got, want := session.enemiesLeft(), len(escortCells(session)); got != want {
				t.Errorf("%d: %d enemies left with %d fleets on the map", id, got, want)
			}
		}
	}

	session := stageLaidOut(t, 1603, false)
	group := session.info.MainGroupList[0]
	base, enemy := session.cell(1, 3), session.cell(1, 5)
	setCell(enemy, attachEnemy, 162002, cellFlagActive)        // of the fleets that come later
	group.Pos, group.VisionLv = cellPos(3, 1), proto.Uint32(1) // uncovers (3, 0) to (3, 2)
	if reply := session.airSupport(1, 4); len(reply.GetAiActList()[0].GetMapUpdate()) != 0 {
		t.Errorf("in the fog the strike reached %v", reply.GetAiActList()[0].GetMapUpdate())
	}
	group.Pos, group.VisionLv = cellPos(1, 4), proto.Uint32(1) // uncovers (1, 3) to (1, 5)
	reply := session.airSupport(1, 4)
	if got := len(reply.GetAiActList()[0].GetMapUpdate()); got != 2 {
		t.Errorf("the strike reached %d cells: the base and the fleet uncovered", got)
	}
	if base.GetItemFlag() != cellFlagDisabled {
		t.Error("the land base stands after the strike")
	}
	if !slices.Equal(session.info.GetExtraFlagList(), []uint32{122}) || !slices.Equal(reply.GetAddFlagList(), []uint32{122}) || !slices.Equal(reply.GetDelFlagList(), []uint32{121}) {
		t.Errorf("a base down of two: the sortie has the status %v, the client hears +%v -%v", session.info.GetExtraFlagList(), reply.GetAddFlagList(), reply.GetDelFlagList())
	}
	if got := enemy.GetItemData(); got != airSupportDamage {
		t.Errorf("the uncovered fleet lost %d (%d)", got, airSupportDamage)
	}
	if got := len(session.airSupport(1, 4).GetAiActList()[0].GetMapUpdate()); got != 1 {
		t.Errorf("a second strike reached %d cells: the base is down already", got)
	}
}

// TestOracle_Map_FogBaseStatuses: the statuses of the land bases standing, one
// for each number of them that is down, are the client's enemy air support,
// from all of them to none.
func TestOracle_Map_FogBaseStatuses(t *testing.T) {
	official(t)
	effects, strategies := tableClient(t, "chapter_status_effect"), tableClient(t, "strategy_data_template")
	for id, first := range map[uint32]uint32{1603: 121, 1604: 124} {
		if got := stageLaidOut(t, id, true).info.GetExtraFlagList(); len(got) != 0 {
			t.Errorf("%d: the statuses %v in Clearing Mode", id, got)
		}
		session := stageLaidOut(t, id, false)
		statuses := session.template.baseStatuses
		if len(statuses) != len(session.template.landBases)+1 {
			t.Fatalf("%d: %d statuses for %d bases", id, len(statuses), len(session.template.landBases))
		}
		for down, base := range append([][3]uint32{{}}, session.template.landBases...) {
			if down > 0 {
				session.cell(base[0], base[1]).ItemFlag = proto.Uint32(cellFlagDisabled)
				session.updateBaseStatus()
			}
			status := first + uint32(down)
			if got := session.info.GetExtraFlagList(); !slices.Equal(got, []uint32{status}) {
				t.Errorf("%d with %d bases down: the statuses %v (%d)", id, down, got, status)
			}
			strategy := effects[strconv.Itoa(int(status))].(map[string]any)["strategy"].(float64)
			if name := strategies[strconv.Itoa(int(strategy))].(map[string]any)["name"].(string); !strings.HasPrefix(name, "Air Support") || !strings.HasSuffix(name, "(Enemy)") {
				t.Errorf("status %d is %q", status, name)
			}
		}
	}
}

// playSortie plays a stage as an auto search does: the fleet with the nearest
// enemy goes and beats it, the boss first once a fleet can reach it. It
// tells the battles won and whether the sortie was won.
func playSortie(t *testing.T, session *chapterSession) (battles int, won bool) {
	t.Helper()
	waits := 0
	for battles = 0; battles < 60; battles++ {
		readStories(t, session)
		if session.won() {
			return battles, true
		}
		boss, there := session.bossCell()
		var fleet *protobuf.GROUPINCHAPTER_P13
		var target [2]uint32
		nearest := -1
		for _, group := range session.info.GetMainGroupList() {
			enemies, far := session.reach(group)
			for _, at := range enemies {
				distance := far[at]
				if there && at == boss {
					distance = 0
				}
				if nearest < 0 || distance < nearest {
					fleet, target, nearest = group, at, distance
				}
			}
			// kind 6: a fleet on a cell
			for _, condition := range session.template.winConditions {
				at := [2]uint32{condition.row, condition.column}
				if _, ok := far[at]; ok && condition.kind == 6 {
					group.Pos = cellPos(at[0], at[1])
				}
			}
		}
		if session.won() {
			return battles, true
		}
		if fleet == nil && (!session.hasWalls() || waits > 40) {
			return battles, false
		}
		if fleet == nil { // the walls are in the way of everything: a move on
			wander(t, session)
			waits, battles = waits+1, battles-1
			continue
		}
		travel(t, session, fleet, target)
		if fleet.GetPos().GetRow() != target[0] || fleet.GetPos().GetColumn() != target[1] {
			waits, battles = waits+1, battles-1
			continue
		}
		beatCell(t, session, fleet, target[0], target[1])
	}
	return battles, false
}

// readStories has the first fleet read the stories it can get to: the ones of
// the client's that have a scene, whose seals they open.
func readStories(t *testing.T, session *chapterSession) {
	t.Helper()
	group := session.info.GetMainGroupList()[0]
	for range 10 {
		read := false
		for _, event := range session.template.events {
			if event.kind != eventStory || !session.unread(event.at[0], event.at[1]) ||
				!slices.ContainsFunc(session.template.events, func(seal *stageEvent) bool { return seal.spring.story == event.id }) {
				continue
			}
			if _, far := session.reach(group); far[event.at] == 0 {
				continue
			}
			travel(t, session, group, event.at)
			if reply := session.readStory(group.GetId()); reply.GetResult() != 0 {
				t.Fatalf("%d: story %d isn't read", session.template.id, event.id)
			}
			read = true
		}
		if !read {
			return
		}
	}
}

// TestEngine_Map_GroupedStagesWon: 14-4, 16-3 and 16-4 played from the start
// to the boss, in both modes: they are won, and never by an empty map.
func TestEngine_Map_GroupedStagesWon(t *testing.T) {
	official(t)
	least := map[uint32]map[bool]int{1404: {false: 8, true: 8}, 1603: {false: 8, true: 6}, 1604: {false: 9, true: 5}}
	for id, modes := range least {
		for loop, want := range modes {
			t.Run(strconv.Itoa(int(id))+" loop "+strconv.FormatBool(loop), func(t *testing.T) {
				for range 30 {
					session := stageLaidOut(t, id, loop)
					if battles, won := playSortie(t, session); !won || battles < want {
						t.Fatalf("won %v after %d battles (at least %d, the boss's included)", won, battles, want)
					}
				}
			})
		}
	}
}

// winAt sends the fleet to the enemy on (row, column) and wins the battle as
// the client does: CS_13103's move, CS_40001, CS_40003 and CS_13106, whose
// reply it gives.
func winAt(t *testing.T, game *Game, commanderID uint32, fleet []uint32, at [2]uint32) *protobuf.SC_13105 {
	t.Helper()
	ctx := context.Background()
	if r := operation(t, game, commanderID, &protobuf.CS_13103{Act: proto.Uint32(opMove), GroupId: proto.Uint32(1), ActArg_1: proto.Uint32(at[0]), ActArg_2: proto.Uint32(at[1])}); r.GetResult() != 0 {
		t.Fatalf("the move to %v was refused", at)
	}
	session, err := loadChapter(ctx, game.DB.Queries, commanderID)
	if err != nil {
		t.Fatal(err)
	}
	enemy := session.enemyAt(at[0], at[1])
	if enemy == nil || !session.occupied(at[0], at[1]) {
		t.Fatalf("no battle on %v", at)
	}
	client := fakeClient(commanderID)
	if err := game.handleBeginStage(client, &protobuf.CS_40001{System: proto.Uint32(systemScenario), Data: enemy.ItemId, ShipIdList: fleet}); err != nil {
		t.Fatal(err)
	}
	var stats []*protobuf.STATISTICSINFO
	for _, id := range fleet {
		stats = append(stats, &protobuf.STATISTICSINFO{ShipId: proto.Uint32(id), HpRest: proto.Uint32(fullHP)})
	}
	client = fakeClient(commanderID)
	if err := game.handleFinishStage(client, &protobuf.CS_40003{System: proto.Uint32(systemScenario), Data: enemy.ItemId, Score: proto.Uint32(scoreS), Statistics: stats}); err != nil {
		t.Fatal(err)
	}
	if r := firstOne[*protobuf.SC_40004](t, client, 40004); r.GetResult() != 0 {
		t.Fatalf("CS_40003 on %v: result %d", at, r.GetResult())
	}
	client = fakeClient(commanderID)
	if err := game.handleChapterBattleResult(client, &protobuf.CS_13106{}); err != nil {
		t.Fatal(err)
	}
	return firstOne[*protobuf.SC_13105](t, client, 13105)
}

// TestEngine_Map_FogSortie: a whole sortie to 16-3 and 16-4 by their
// messages, one fleet without aviation: it enters with visibility 1, each win
// raises it, the boss arrives in SC_13105 when it reaches 9 and 10, and
// clearing the map and the boss gives the stage's progress and its three
// stars' counts. The fleets that come after the first two battles arrive in
// SC_13105 too.
func TestEngine_Map_FogSortie(t *testing.T) {
	official(t)
	ctx := context.Background()
	for id, battles := range map[uint32]int{1603: 12, 1604: 13} {
		t.Run(strconv.Itoa(int(id)), func(t *testing.T) {
			template := chapterTemplates[id] // no encounter in the way of the count
			ambush, airAttack := template.isAmbush, template.isAirAttack
			template.isAmbush, template.isAirAttack = false, false
			t.Cleanup(func() { template.isAmbush, template.isAirAttack = ambush, airAttack })
			game, cmd, fleet := sortieOfTest(t, id, []uint32{101171, 101031}, 0)
			sortie := func() *chapterSession {
				t.Helper()
				session, err := loadChapter(ctx, game.DB.Queries, cmd)
				if err != nil || session == nil {
					t.Fatal("no sortie", err)
				}
				return session
			}
			if got := sortie().info.MainGroupList[0].GetVisionLv(); got != 1 {
				t.Fatalf("a destroyers' fleet enters with visibility %d", got)
			}
			need, came := template.bossRefresh, 0
			for won := 0; ; {
				session := sortie()
				group := session.info.MainGroupList[0]
				if got := group.GetVisionLv(); got != uint32(won)+1 {
					t.Fatalf("visibility %d after %d battles", got, won)
				}
				enemies, _ := session.reach(group)
				enemies = slices.DeleteFunc(enemies, func(at [2]uint32) bool { return session.cell(at[0], at[1]).GetItemType() == attachBoss })
				if len(enemies) == 0 {
					if won != battles {
						t.Errorf("%d battles to clear the map (%d)", won, battles)
					}
					break
				}
				reply := winAt(t, game, cmd, fleet, enemies[0])
				won++
				for _, cell := range reply.GetMapUpdate() {
					switch cell.GetItemType() {
					case attachBoss:
						came = won + 1
					case attachEnemy:
						if won > 2 {
							t.Errorf("a fleet came after battle %d of %d", won, battles)
						}
					}
				}
			}
			if uint32(came) != need {
				t.Errorf("the boss came with visibility %d (%d)", came, need)
			}
			boss, there := sortie().bossCell()
			if !there {
				t.Fatal("no boss on the map")
			}
			winAt(t, game, cmd, fleet, boss)
			if !sortie().won() {
				t.Fatal("the boss is beaten and the sortie isn't won")
			}
			operation(t, game, cmd, &protobuf.CS_13103{Act: proto.Uint32(opRetreat), GroupId: proto.Uint32(0)})
			progress, err := chapterProgress(ctx, game.DB.Queries, cmd, id)
			if err != nil {
				t.Fatal(err)
			}
			if progress.Progress != template.progressBoss || progress.KillBossCount != 1 || progress.KillEnemyCount != uint32(battles) || progress.TakeBoxCount != 1 {
				t.Errorf("progress %d (%d), boss %d, fleets %d (%d), all enemies %d", progress.Progress, template.progressBoss, progress.KillBossCount, progress.KillEnemyCount, battles, progress.TakeBoxCount)
			}
		})
	}
}

// TestEngine_Map_FogCells: a fleet uncovers the cells of its visibility
// around it and no other of its row or its column.
func TestEngine_Map_FogCells(t *testing.T) {
	official(t)
	session := stageLaidOut(t, 1603, false)
	for _, group := range session.info.MainGroupList {
		group.Pos, group.VisionLv = cellPos(3, 3), proto.Uint32(1) // itself and the cells at its sides
	}
	for at, want := range map[[2]uint32]bool{
		{3, 2}: true, {3, 3}: true, {3, 4}: true,
		{3, 1}: false, {3, 5}: false, {2, 3}: false, {4, 3}: false, {1, 1}: false, {2, 2}: false, {4, 4}: false,
	} {
		if got := session.uncovered(at[0], at[1]); got != want {
			t.Errorf("%v uncovered from (3, 3): %v", at, got)
		}
	}
}

// TestEngine_Map_FogOtherStatuses: a land base that goes down changes the
// status of the bases and leaves the sortie's others, which the client is not
// told to drop.
func TestEngine_Map_FogOtherStatuses(t *testing.T) {
	official(t)
	session := stageLaidOut(t, 1603, false)
	session.info.ExtraFlagList = append(session.info.ExtraFlagList, flagOpeningDone)
	group := session.info.MainGroupList[0]
	group.Pos, group.VisionLv = cellPos(1, 4), proto.Uint32(1) // uncovers the base on (1, 3)
	reply := session.airSupport(1, 4)
	if !slices.Equal(reply.GetAddFlagList(), []uint32{122}) || !slices.Equal(reply.GetDelFlagList(), []uint32{121}) {
		t.Errorf("a base down: the client hears +%v -%v (+[122] -[121])", reply.GetAddFlagList(), reply.GetDelFlagList())
	}
	if kept := session.info.GetExtraFlagList(); len(kept) != 2 || !slices.Contains(kept, 122) || !slices.Contains(kept, flagOpeningDone) {
		t.Errorf("a base down: the sortie keeps %v", kept)
	}
}

// TestEngine_Map_FogAugmentAttributes: of an augment only what it adds to
// aviation counts, with what it rolled, in whichever of its two attributes.
func TestEngine_Map_FogAugmentAttributes(t *testing.T) {
	const roll1, roll2 = 7, 11
	seen := map[string]bool{}
	for id, config := range spweapons {
		want, kind := 0.0, "neither"
		if config.Attribute1 == attributeAir {
			want, kind = config.Value1+roll1, "the first"
		}
		if config.Attribute2 == attributeAir {
			want, kind = config.Value2+roll2, "the second"
		}
		if config.Attribute1 == attributeAir && config.Attribute2 == attributeAir {
			want, kind = config.Value1+roll1+config.Value2+roll2, "both"
		}
		seen[kind] = true
		if got := spweaponAttr(db.Spweapon{TemplateID: id, Attr1: roll1, Attr2: roll2}, attributeAir); got != math.Floor(want) {
			t.Errorf("augment %d, aviation in %s: %v (%v)", id, kind, got, math.Floor(want))
		}
	}
	for _, kind := range []string{"neither", "the first", "the second"} {
		if !seen[kind] {
			t.Errorf("no augment with aviation in %s", kind)
		}
	}
}
