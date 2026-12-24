//go:build !core

package game

import (
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestEngine_EventBossBattles: Spring Festive Fiasco (5178, r11). The normal
// stages (SYSTEM_ACT_BOSS 8) give contribution with each win and the
// rewards of the day's 15 or of those redeemed with a ticket (cmd 1); the EX
// (9) charges its ticket on starting and gives contribution by rank; the
// challenge (15) sends its score (SC_26033) and counts the "Custom
// Challenge" mission. The server answered an empty SC_40004.
func TestEngine_EventBossBattles(t *testing.T) {
	rot := rotationWith(t, 5178)
	if rot == "" {
		t.Skip("no rotation opens 5178")
	}
	if !withRotationActive(t, rot) {
		return
	}
	page := activityConfigs[5178]
	config, ok := actBossConfigs()[page.ConfigID]
	if !ok || len(config.NormalStages) != 3 {
		t.Fatalf("activity_event_worldboss %d: %+v", page.ConfigID, config)
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	var fleet []uint32
	inTx(t, game, c.ID, func(tx *Tx) error {
		for range 3 {
			ship, err := tx.AddShip(101171)
			if err != nil {
				return err
			}
			fleet = append(fleet, ship.GetId())
		}
		if err := tx.AddResource(config.Ticket, 2); err != nil {
			return err
		}
		return tx.AddResource(ResourceOil, 5000)
	})
	fight := func(system, stage, score uint32) (*protobuf.SC_40004, []sentOne) {
		t.Helper()
		client := fakeClient(c.ID)
		if err := game.handleBeginStage(client, &protobuf.CS_40001{System: proto.Uint32(system), Data: proto.Uint32(stage), ShipIdList: fleet}); err != nil {
			t.Fatal(err)
		}
		if r := firstOne[*protobuf.SC_40002](t, client, 40002); r.GetResult() != 0 {
			return &protobuf.SC_40004{Result: proto.Uint32(r.GetResult())}, nil
		}
		var stats []*protobuf.STATISTICSINFO
		for _, id := range fleet {
			stats = append(stats, &protobuf.STATISTICSINFO{ShipId: proto.Uint32(id), HpRest: proto.Uint32(10000), DamageCaused: proto.Uint32(1000)})
		}
		client = fakeClient(c.ID)
		if err := game.handleFinishStage(client, &protobuf.CS_40003{System: proto.Uint32(system), Data: proto.Uint32(stage), Score: proto.Uint32(score), Statistics: stats}); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_40004](t, client, 40004), sentPackets(t, client)
	}
	howMuch := func(r *protobuf.SC_40004, kind, id uint32) uint32 {
		for _, d := range r.GetDropInfo() {
			if d.GetType() == kind && d.GetId() == id {
				return d.GetNumber()
			}
		}
		return 0
	}
	easy := config.NormalStages[0]
	r, _ := fight(systemActBoss, easy, scoreS)
	if r.GetResult() != 0 || len(r.GetShipExpList()) != 3 {
		t.Fatalf("Easy: result %d, EXP of %d ships", r.GetResult(), len(r.GetShipExpList()))
	}
	if got := howMuch(r, dropTypeResource, config.DamageResource); got != 30 {
		t.Errorf("Easy gave %d contribution, the wiki says 30", got)
	}
	if howMuch(r, dropTypeResource, ResourceGold) == 0 {
		t.Errorf("Easy without the day reward's coins: %v", r.GetDropInfo())
	}
	// a ticket for a win with an extra reward
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.buyActBossBonus(page, easy, time.Now()) })
	lists, _ := activityKeyValues(t.Context(), game.DB.Queries, c.ID)
	takenToday, extra := actBossBonusToday(lists[page.ID], time.Now())
	if takenToday[easy] != 1 || extra[easy] != 1 {
		t.Fatalf("after a reward and a redemption: taken %v, extra %v", takenToday, extra)
	}
	fight(systemActBoss, easy, scoreS)
	lists, _ = activityKeyValues(t.Context(), game.DB.Queries, c.ID)
	if takenToday, extra = actBossBonusToday(lists[page.ID], time.Now()); takenToday[easy] != 1 || extra[easy] != 0 {
		t.Errorf("the win had to spend the redeemed one first: taken %v, extra %v", takenToday, extra)
	}
	// without day rewards: only the contribution
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, page.ID, actBossBonusTaken, easy, config.dropNum(easy))
	})
	r, _ = fight(systemActBoss, easy, scoreS)
	if howMuch(r, dropTypeResource, ResourceGold) != 0 || howMuch(r, dropTypeResource, config.DamageResource) != 30 {
		t.Errorf("without day rewards: %v", r.GetDropInfo())
	}
	// the EX charges its ticket (1 of 2 left: one was redeemed)
	r, _ = fight(systemHPShareActBoss, config.ExExpedition, scoreS)
	if r.GetResult() != 0 || howMuch(r, dropTypeResource, config.DamageResource) != 320 {
		t.Fatalf("EX: result %d, rewards %v", r.GetResult(), r.GetDropInfo())
	}
	if r, _ := fight(systemHPShareActBoss, config.ExExpedition, scoreS); r.GetResult() == 0 {
		t.Error("the EX started without tickets")
	}
	// the challenge: score and mission (bosschallenge.go)
	challenge := bossChallenges()[config.ExtraChallenge]
	r, msgs := fight(systemActBossSP, challenge.Stage, scoreS)
	if r.GetResult() != 0 {
		t.Fatalf("challenge: %d", r.GetResult())
	}
	theScore := false
	for _, m := range msgs {
		if p, ok := m.Msg.(*protobuf.SC_26033); ok && p.GetPoint() == challenge.score(0, 0, nil) {
			theScore = true
		}
	}
	if !theScore {
		t.Error("the challenge did not send SC_26033 with its score")
	}
}

// TestEngine_ValleyHospital_StagesAndClues: Letters from Valley Hospital
// (5871, type 123, r14) fights its stages with SYSTEM_BOSS_SINGLE_VARIABLE
// (17). The server sent them to the generic handleFinishStage: an empty
// SC_40004, without PT, without a won stage, without spending the Tenko
// Group Badge and without counting the clues (5877's 105 hidden sub_type
// 9006 tasks), so the clue book never opened. Now:
//   - CS_40001 stores the investigation targets (data2) and refuses those
//     the stage does not offer, repeated or extra (strategy_id, strategy_num);
//   - the win gives the stage's PT (481) with +5 % per target and 300 more
//     with a badge (extra_param 1) in the ESP, stores the stage in
//     data2_list, spends the badge (data1 - 1) and counts each 9006 task of
//     the stage whose targets the battle had, which is then claimed
//     (CS_20205).
//
// The system goes as a literal 17 so the test compiles and fails without
// the fix.
func TestEngine_ValleyHospital_StagesAndClues(t *testing.T) {
	const (
		page     = 5871
		theTasks = 5877
		pageP    = 5873 // the PT page (activity_event_pt 5873: pt 481)
		system   = 17   // SYSTEM_BOSS_SINGLE_VARIABLE
		badge    = 65561
		pt       = 481
	)
	rot := rotationWith(t, page)
	if rot == "" {
		t.Skip("no rotation opens 5871")
	}
	if !withRotationActive(t, rot) {
		return
	}
	ctx := t.Context()
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	var fleet []uint32
	inTx(t, game, c.ID, func(tx *Tx) error {
		for _, template := range []uint32{101171, 101171, 101171} {
			ship, err := tx.AddShip(template)
			if err != nil {
				return err
			}
			fleet = append(fleet, ship.GetId())
		}
		if err := tx.AddResource(ResourceOil, 5000); err != nil {
			return err
		}
		// two Tenko Group Badges (virtual_type 101: the page's data1)
		return tx.grantDrops([]*protobuf.DROPINFO{dropInfo(dropTypeVItem, badge, 2)})
	})
	expedition := func(enemy uint32) uint32 { return bossSingleEnemies()[enemy].ExpeditionID }
	start := func(enemy uint32, targets []uint32) uint32 {
		t.Helper()
		client := fakeClient(c.ID)
		if err := game.handleBeginStage(client, &protobuf.CS_40001{System: proto.Uint32(system), Data: proto.Uint32(expedition(enemy)), Data2: targets, ShipIdList: fleet}); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_40002](t, client, 40002).GetResult()
	}
	fight := func(enemy uint32, targets []uint32, score, extra uint32) *protobuf.SC_40004 {
		t.Helper()
		if r := start(enemy, targets); r != 0 {
			t.Fatalf("CS_40001 of %d with %v: result %d", enemy, targets, r)
		}
		var stats []*protobuf.STATISTICSINFO
		for _, id := range fleet {
			stats = append(stats, &protobuf.STATISTICSINFO{ShipId: proto.Uint32(id), HpRest: proto.Uint32(10000)})
		}
		client := fakeClient(c.ID)
		if err := game.handleFinishStage(client, &protobuf.CS_40003{System: proto.Uint32(system), Data: proto.Uint32(expedition(enemy)),
			Score: proto.Uint32(score), Statistics: stats, ExtraParam: proto.Uint32(extra)}); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_40004](t, client, 40004)
	}
	ptOf := func(r *protobuf.SC_40004) uint32 {
		total := uint32(0)
		for _, drop := range r.GetDropInfo() {
			if drop.GetType() == dropTypeResource && drop.GetId() == pt {
				total += drop.GetNumber()
			}
		}
		return total
	}
	page5871 := func() *protobuf.ACTIVITYINFO {
		t.Helper()
		commander, err := game.DB.GetCommander(ctx, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		list, err := game.activityList(ctx, commander)
		if err != nil {
			t.Fatal(err)
		}
		for _, info := range list.GetActivityList() {
			if info.GetId() == page {
				return info
			}
		}
		t.Fatal("5871 is not in SC_11200")
		return nil
	}
	theProgress := func() map[uint32]uint32 {
		t.Helper()
		activities, err := game.activityTaskLists(ctx, game.DB.Queries, c.ID, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		tasksOf := map[uint32]uint32{}
		for _, activity := range activities {
			if activity.id != theTasks {
				continue
			}
			for _, task := range activity.tasks {
				tasksOf[task.taskID] = task.progress
			}
		}
		return tasksOf
	}
	ptPage := func() uint32 {
		t.Helper()
		state, err := activityState(ctx, game.DB.Queries, c.ID, activityConfigs[pageP])
		if err != nil {
			t.Fatal(err)
		}
		return state.Data1
	}
	if got := page5871().GetData1(); got != 2 {
		t.Fatalf("badges at the start: %d, 2 were given", got)
	}
	ptBefore := ptPage()

	// targets the stage does not offer, extra or repeated (T1 by day: 2001,
	// strategy_num 2): refused
	for _, bad := range [][]uint32{{201301, 201302, 201303}, {201319}, {201301, 201301}} {
		if r := start(2001, bad); r == 0 {
			t.Errorf("CS_40001 of 2001 with %v accepted", bad)
		}
	}

	// T1 by day with Regular Patrols and Visitor Restrictions: 30 + 10 %
	r := fight(2001, []uint32{201301, 201304}, scoreS, 0)
	if r.GetResult() != 0 || len(r.GetShipExpList()) != len(fleet) {
		t.Fatalf("T1 by day: result %d, EXP of %d ships", r.GetResult(), len(r.GetShipExpList()))
	}
	if got := ptOf(r); got != 33 {
		t.Errorf("PT of T1 by day with 2 targets: %d, expected 33 (%v)", got, r.GetDropInfo())
	}
	if passes := page5871().GetData2List(); !slices.Contains(passes, expedition(2001)) {
		t.Errorf("data2_list without 1901001: %v", passes)
	}
	p := theProgress()
	for theTask, expected := range map[uint32]uint32{
		21501: 1, // any stage
		21516: 1, // T1 with Regular Patrols and Visitor Restrictions
		21576: 1, // T1 with Regular Patrols
		21600: 1, // any day stage
		21519: 0, // T1 with Regular Patrols, Strange Noises and Nurse Station: no
		21504: 0, // atardecer o noche: no
		21507: 0, // ESP: no
	} {
		if p[theTask] != expected {
			t.Errorf("task %d: progress %d, expected %d", theTask, p[theTask], expected)
		}
	}

	// ESP with the four targets of the doctor's office and a badge:
	// 150 + 20 % + 300
	r = fight(2013, []uint32{201301, 201302, 201303, 201319}, scoreS, 1)
	if got := ptOf(r); r.GetResult() != 0 || got != 480 {
		t.Errorf("ESP with a badge: result %d, PT %d, expected 480", r.GetResult(), got)
	}
	if got := page5871().GetData1(); got != 1 {
		t.Errorf("badges after using one: %d", got)
	}
	// ESP without targets or a badge: 150, the badge stays
	r = fight(2013, nil, scoreA, 0)
	if got := ptOf(r); got != 150 {
		t.Errorf("ESP without targets: PT %d, expected 150", got)
	}
	// a defeat with a badge: nothing, and the badge stays
	r = fight(2013, []uint32{201301}, scoreC, 1)
	if r.GetResult() != 0 || len(r.GetDropInfo()) != 0 {
		t.Errorf("defeat in ESP: result %d, rewards %v", r.GetResult(), r.GetDropInfo())
	}
	if got := page5871().GetData1(); got != 1 {
		t.Errorf("badges after a defeat: %d", got)
	}
	p = theProgress()
	for theTask, expected := range map[uint32]uint32{
		21501: 3, // three wins
		21504: 2, // atardecer, noche o ESP
		21507: 2, // ESP
		21510: 1, // ESP with the doctor's office
		21513: 0, // ESP with the basement: no
		21516: 1,
	} {
		if p[theTask] != expected {
			t.Errorf("task %d: progress %d, expected %d", theTask, p[theTask], expected)
		}
	}
	if got := ptPage() - ptBefore; got != 33+480+150 {
		t.Errorf("PT of page 5873: +%d, expected %d", got, 33+480+150)
	}

	// the clue is claimed (ClueMapScene: CS_20205), the next one not yet
	claim := func(theTask uint32) uint32 {
		t.Helper()
		client := fakeClient(c.ID)
		if err := game.handleSubmitActivityTasks(client, &protobuf.CS_20205{ActId: proto.Uint32(theTasks), TaskIds: []uint32{theTask}}); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_20206](t, client, 20206).GetResult()
	}
	if r := claim(21501); r != 0 {
		t.Errorf("claiming clue 21501 (2 wins): result %d", r)
	}
	if r := claim(21502); r == 0 {
		t.Error("clue 21502 (5 wins) was claimed with 3")
	}
}
