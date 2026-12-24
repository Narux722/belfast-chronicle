//go:build !core

package game

import (
	"context"
	"regexp"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// The DATE A LANE collaboration (50256, type 132, r12): six sectors
// (extraenemy_series_template) with a Normal and a Hard series each
// (activity_series_enemy 4001/4002...). The client traces with CS_11202 cmd
// 1 (arg1 the difficulty's series), fights with system 18's CS_40001/40003
// and settles with cmd 2 [client: bossrushtracingcommand.lua,
// battlegatebossrushcollabrate.lua, bossrushsettlementcommand.lua]. Before
// there was no handler for 132: cmd 1 gave 1 and the series could not be
// played.

const (
	dalActivity = 50256 // DALMainPage, type 132
	dalPagePT   = 50253 // Nightmare Rhapsody: PT 587 (Trust)
	dalSector1  = 1     // extraenemy_series_template 1: boss 13 (hp 300)
	dalBoss1    = 13
	dalNormal1  = 4001  // sector 1's Normal series
	dalNormal2  = 4011  // sector 2's Normal series (pre_chapter [1])
	dalMission1 = 24702 // "Seize full control of Anomalous Area - Sector 1" (sub_type 426)
)

// dalOperation sends a CS_11202 to the collaboration and returns its SC_11203
// and everything that was sent.
func dalOperation(t *testing.T, game *Game, commanderID, cmd, arg1, arg2 uint32, fleets []uint32) (*protobuf.SC_11203, []sentOne) {
	t.Helper()
	client := fakeClient(commanderID)
	req := &protobuf.CS_11202{ActivityId: proto.Uint32(dalActivity), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(arg1), Arg2: proto.Uint32(arg2), ArgList: fleets}
	if err := game.handleActivityOperation(client, req); err != nil {
		t.Fatal(err)
	}
	return firstOne[*protobuf.SC_11203](t, client, 11203), sentPackets(t, client)
}

// dalBattle fights a system 18 battle and returns the result of CS_40001 and
// CS_40003.
func dalBattle(t *testing.T, game *Game, commanderID, expedition uint32, fleet []uint32) (uint32, uint32) {
	t.Helper()
	client := fakeClient(commanderID)
	if err := game.handleBeginStage(client, &protobuf.CS_40001{System: proto.Uint32(systemBossRushCollab), Data: proto.Uint32(expedition), ShipIdList: fleet}); err != nil {
		t.Fatal(err)
	}
	start := firstOne[*protobuf.SC_40002](t, client, 40002).GetResult()
	var stats []*protobuf.STATISTICSINFO
	for _, id := range fleet {
		stats = append(stats, &protobuf.STATISTICSINFO{ShipId: proto.Uint32(id), HpRest: proto.Uint32(10000), DamageCaused: proto.Uint32(1000)})
	}
	client = fakeClient(commanderID)
	if err := game.handleFinishStage(client, &protobuf.CS_40003{System: proto.Uint32(systemBossRushCollab), Data: proto.Uint32(expedition), Score: proto.Uint32(scoreS), Statistics: stats}); err != nil {
		t.Fatal(err)
	}
	return start, firstOne[*protobuf.SC_40004](t, client, 40004).GetResult()
}

// dalWithFleet is a commander with three ships and oil.
func dalWithFleet(t *testing.T, game *Game) (db.Commander, []uint32) {
	t.Helper()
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
		return tx.AddResource(ResourceOil, 5000)
	})
	return c, fleet
}

// dalBosses is what CS_26081 answers: boss -> (HP in 1/10000, death).
func dalBosses(t *testing.T, game *Game, commanderID uint32) map[uint32][2]uint32 {
	t.Helper()
	client := fakeClient(commanderID)
	if err := game.handleCollabBossRushData(client, &protobuf.CS_26081{ActId: proto.Uint32(dalActivity)}); err != nil {
		t.Fatal(err)
	}
	r := firstOne[*protobuf.SC_26082](t, client, 26082)
	bosses := map[uint32][2]uint32{}
	for _, b := range r.GetBossList() {
		bosses[b.GetId()] = [2]uint32{b.GetBossHp(), b.GetDeath()}
	}
	return bosses
}

// TestEngine_CollabDAL_SeriesOfSector: tracing sector 1's Normal series,
// fighting its two system 18 battles and settling it: SC_40009 with system
// 18 and the series, the rewards of pass_awards_display (Battle
// Contributions 588 and page 50253's trust 587), the sector in data1_list
// and one life less for boss 13 in CS_26081.
func TestEngine_CollabDAL_SeriesOfSector(t *testing.T) {
	rot := rotationWith(t, dalActivity)
	if rot == "" {
		t.Skip("no rotation opens 50256")
	}
	if !withRotationActive(t, rot, withoutLayerDAL) {
		return
	}
	if _, open := openActivity(dalActivity, time.Now()); !open {
		t.Fatalf("50256 closed with %s active", rot)
	}
	game := newGame(t)
	c, fleet := dalWithFleet(t, game)

	if r, _ := dalOperation(t, game, c.ID, 1, dalNormal1, bossRushSingle, []uint32{dalSector1*10 + 1}); r.GetResult() != 0 {
		t.Fatalf("cmd 1 (plotting 4001): result %d", r.GetResult())
	}
	expeditions := bossRushTablesOrLog().series[dalNormal1].ExpeditionID
	if len(expeditions) != 2 {
		t.Fatalf("4001: expeditions %v", expeditions)
	}
	for _, exp := range expeditions {
		if start, end := dalBattle(t, game, c.ID, exp, fleet); start != 0 || end != 0 {
			t.Fatalf("system 18 battle %d: CS_40001 %d, CS_40003 %d", exp, start, end)
		}
	}
	r, msgs := dalOperation(t, game, c.ID, 2, 0, 0, nil)
	if r.GetResult() != 0 {
		t.Fatalf("cmd 2 (settling): result %d", r.GetResult())
	}
	var settlement *protobuf.SC_40009
	for _, m := range msgs {
		if p, ok := m.Msg.(*protobuf.SC_40009); ok {
			settlement = p
		}
	}
	if settlement == nil || settlement.GetSystem() != systemBossRushCollab || settlement.GetArg1() != dalNormal1 || len(settlement.GetRe40004()) != 2 {
		t.Fatalf("SC_40009: %v", settlement)
	}
	if len(settlement.GetRe40004()[1].GetShipExpList()) != len(fleet) {
		t.Errorf("the system 18 battle gave the ships no EXP: %v", settlement.GetRe40004()[1])
	}
	reward := map[[2]uint32]uint32{}
	for _, d := range r.GetAwardList() {
		reward[[2]uint32{d.GetType(), d.GetId()}] += d.GetNumber()
	}
	if reward[[2]uint32{dropTypeResource, 588}] != 30 || reward[[2]uint32{dropTypeResource, 587}] != 11 {
		t.Errorf("rewards of 4001 (pass_awards_display: 588 x30, 587 x11): %v", reward)
	}
	ctx := context.Background()
	state, err := activityState(ctx, game.DB.Queries, c.ID, activityConfigs[dalActivity])
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(state.Data1List, []uint32{dalSector1}) || state.Data2 != 0 {
		t.Errorf("50256 after winning sector 1: data1_list %v, data2 %d", state.Data1List, state.Data2)
	}
	if page, open := openActivity(dalPagePT, time.Now()); open {
		pt, err := activityState(ctx, game.DB.Queries, c.ID, page)
		if err != nil {
			t.Fatal(err)
		}
		if pt.Data1 != 11 {
			t.Errorf("page 50253 has %d trust, the series gave 11", pt.Data1)
		}
	}
	if boss := dalBosses(t, game, c.ID)[dalBoss1]; boss != [2]uint32{bossHpRate(300, 1), 0} {
		t.Errorf("boss 13 after one win: HP %d, death %d", boss[0], boss[1])
	}
	// without a traced series, cmd 2 is refused
	if r, _ := dalOperation(t, game, c.ID, 2, 0, 0, nil); r.GetResult() == 0 {
		t.Error("cmd 2 without a traced series: result 0")
	}
}

// TestEngine_CollabDAL_TrustTwice: a series gives twice its trust with Kurumi
// afloat in its last battle, whose fleet is the only one or the last of several
// (JP notice of 2025-11-20), and once with her in the first alone. The rest of the
// rewards don't change.
func TestEngine_CollabDAL_TrustTwice(t *testing.T) {
	const kurumi = 1150005
	rot := rotationWith(t, dalActivity)
	if rot == "" {
		t.Skip("no rotation opens 50256")
	}
	if !withRotationActive(t, rot, withoutLayerDAL) {
		return
	}
	game := newGame(t)
	page := activityConfigs[dalPagePT]
	for _, test := range []struct {
		name        string
		mode        uint32
		first, last bool // whether she is in the fleet of each battle
		trust       uint32
	}{
		{"one fleet with her", bossRushSingle, true, true, 22},
		{"several, her in the last", bossRushMultiple, false, true, 22},
		{"several, her in the first", bossRushMultiple, true, false, 11},
		{"several without her", bossRushMultiple, false, false, 11},
	} {
		c, fleet := dalWithFleet(t, game)
		with := slices.Clone(fleet)
		inTx(t, game, c.ID, func(tx *Tx) error {
			ship, err := tx.AddShip(templateOfGroup(t, kurumi))
			with[0] = ship.GetId()
			return err
		})
		if r, _ := dalOperation(t, game, c.ID, 1, dalNormal1, test.mode, []uint32{dalSector1*10 + 1}); r.GetResult() != 0 {
			t.Fatalf("%s: cmd 1 answers %d", test.name, r.GetResult())
		}
		for i, exp := range bossRushTablesOrLog().series[dalNormal1].ExpeditionID {
			ships := fleet
			if i == 0 && test.first || i == 1 && test.last {
				ships = with
			}
			if start, end := dalBattle(t, game, c.ID, exp, ships); start != 0 || end != 0 {
				t.Fatalf("%s: battle %d answers %d and %d", test.name, exp, start, end)
			}
		}
		r, _ := dalOperation(t, game, c.ID, 2, 0, 0, nil)
		contributions := uint32(30)
		if test.mode == bossRushMultiple {
			contributions = 35
		}
		if trust, has := resourceIn(r.GetAwardList(), 587), stateOf(t, game, c.ID, page).Data1; r.GetResult() != 0 || trust != test.trust || has != test.trust || resourceIn(r.GetAwardList(), 588) != contributions {
			t.Errorf("%s: answers %d with %v and the page has %d, want %d", test.name, r.GetResult(), r.GetAwardList(), has, test.trust)
		}
	}
}

// TestEngine_CollabDAL_SectorTaken: sector 2 is traced only with sector 1's
// boss dead and sector 1 won by the commander (IsPlayerUnlock), and sector
// 1's mission 426 (24702) is claimed when its boss died [client: task.lua
// getProgress, GetBossTimeStamp ~= 0].
func TestEngine_CollabDAL_SectorTaken(t *testing.T) {
	rot := rotationWith(t, dalActivity)
	if rot == "" {
		t.Skip("no rotation opens 50256")
	}
	if !withRotationActive(t, rot, withoutLayerDAL) {
		return
	}
	ctx := context.Background()
	game := newGame(t)
	c, _ := dalWithFleet(t, game)
	config := taskConfigs[dalMission1]
	if config.SubType != TaskSubCollabBossDefeat {
		t.Fatalf("24702: sub_type %d", config.SubType)
	}
	if err := game.DB.InTx(ctx, func(q *db.Queries) error {
		_, err := q.CreateTask(ctx, db.CreateTaskParams{CommanderID: c.ID, TaskID: dalMission1, AcceptTime: uint32(time.Now().Unix())})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if p, ok, err := clientTaskProgress(ctx, game.DB.Queries, c.ID, config, time.Now()); err != nil || !ok || p != 0 {
		t.Fatalf("426 with the boss alive: progress %d (computed %v, %v)", p, ok, err)
	}
	if _, ok, _ := game.taskClaim(ctx, c.ID, dalMission1); ok {
		t.Fatal("24702 was claimed with boss 13 alive")
	}
	if r, _ := dalOperation(t, game, c.ID, 1, dalNormal2, bossRushSingle, []uint32{21}); r.GetResult() == 0 {
		t.Fatal("sector 2 was traced with sector 1's boss alive")
	}
	// boss 13 (hp 300) falls with 300 wins of sector 1
	victories := make([]uint32, extraEnemyConfigs[dalBoss1].HP)
	for i := range victories {
		victories[i] = dalSector1
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, activityConfigs[dalActivity])
		if err != nil {
			return err
		}
		state.Data1List = victories
		return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
	})
	if boss := dalBosses(t, game, c.ID)[dalBoss1]; boss[0] != 0 || boss[1] == 0 {
		t.Fatalf("boss 13 with 300 wins: HP %d, death %d", boss[0], boss[1])
	}
	if p, ok, err := clientTaskProgress(ctx, game.DB.Queries, c.ID, config, time.Now()); err != nil || !ok || p != 1 {
		t.Fatalf("426 with the boss dead: progress %d (computed %v, %v)", p, ok, err)
	}
	if _, ok, _ := game.taskClaim(ctx, c.ID, dalMission1); !ok {
		t.Error("24702 is not claimed with boss 13 dead")
	}
	if r, _ := dalOperation(t, game, c.ID, 1, dalNormal2, bossRushSingle, []uint32{21}); r.GetResult() != 0 {
		t.Errorf("sector 2 is not traced with sector 1 taken and won: result %d", r.GetResult())
	}
	// another commander, who never won sector 1, cannot go on
	other, _ := dalWithFleet(t, game)
	if r, _ := dalOperation(t, game, other.ID, 1, dalNormal2, bossRushSingle, []uint32{21}); r.GetResult() == 0 {
		t.Error("sector 2 was traced without ever having won sector 1")
	}
}

// TestEngine_CollabDAL_WithoutForeignSeries: cmd 1 refuses a series that is
// not one of the collaboration's sectors, and system 18 does not start a
// battle without the traced series.
func TestEngine_CollabDAL_WithoutForeignSeries(t *testing.T) {
	rot := rotationWith(t, dalActivity)
	if rot == "" {
		t.Skip("no rotation opens 50256")
	}
	if !withRotationActive(t, rot, withoutLayerDAL) {
		return
	}
	game := newGame(t)
	c, fleet := dalWithFleet(t, game)
	if r, _ := dalOperation(t, game, c.ID, 1, 4101, bossRushSingle, []uint32{11}); r.GetResult() == 0 {
		t.Error("cmd 1 with a foreign series (4101): result 0")
	}
	if start, _ := dalBattle(t, game, c.ID, 1980001, fleet); start == 0 {
		t.Error("system 18's CS_40001 without a traced series: result 0")
	}
}

// TestLocal_EventsCheck_CollabDAL: `events check` sees 132 as the dispatcher
// does: the client operates it with CS_11202 [client:
// bossrushtracingcommand.lua] and, with its handler, it "works"; before it
// was in checkOtherPackets and said "works" without being playable. Mission
// 426 is counted.
func TestLocal_EventsCheck_CollabDAL(t *testing.T) {
	trace := sourceClient(t, "controller/command/activity/bossrushtracingcommand.lua.lua")
	if !regexp.MustCompile(`ACTIVITY_TYPE_BOSS_RUSH_DAL_COLLAB`).MatchString(trace) || !regexp.MustCompile(`Send\(11202,`).MatchString(trace) {
		t.Fatal("bossrushtracingcommand.lua no longer sends CS_11202 for BOSS_RUSH_DAL_COLLAB")
	}
	if !checkClientOperated[activityTypeBossRushDalCollab] || checkOtherPackets[activityTypeBossRushDalCollab] {
		t.Errorf("132: operated by the client %v, in checkOtherPackets %v", checkClientOperated[132], checkOtherPackets[132])
	}
	if activityOperation(activityTypeBossRushDalCollab) == nil || checkServer(activityTypeBossRushDalCollab) != checkWorks {
		t.Errorf("132: the dispatcher does not handle it or the check says %q", checkServer(132))
	}
	if !checkCountedSubTypes[TaskSubCollabBossDefeat] {
		t.Error("426 is not among the counted sub_types")
	}
}

// withoutLayerDAL: the engine with one HP per win (collab_boss_rush.json
// off, local_collabbossrush.go)
var withoutLayerDAL = map[string]*string{"collab_boss_rush.json": text(`{"enabled": false}`)}
