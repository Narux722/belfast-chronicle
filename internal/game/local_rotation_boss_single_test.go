//go:build !core

package game

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_BattlesOfStagesOfBoss: From Zero to Hero's strongholds (5260,
// r05) are fought with SYSTEM_BOSS_SINGLE (16). The server answered an empty
// SC_40004: without EXP, rewards, a won stage or missions. Now the victory
// gives the wiki's rewards, saves the stage and counts the day's fight; the
// castle (1004, count 1) does not allow a second.
func TestEngine_BattlesOfStagesOfBoss(t *testing.T) {
	rot := rotationWith(t, 5260)
	if rot == "" {
		t.Skip("no rotation opens 5260")
	}
	if !withRotationActive(t, rot) {
		return
	}
	config := activityConfigs[5260]
	stages := gamedata.IDs(config.ConfigData)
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
		return tx.AddResource(ResourceOil, 5000)
	})
	fight := func(stage uint32, score uint32) *protobuf.SC_40004 {
		t.Helper()
		expedition := bossSingleEnemies()[stage].ExpeditionID
		client := fakeClient(c.ID)
		if err := game.handleBeginStage(client, &protobuf.CS_40001{System: proto.Uint32(systemBossSingle), Data: proto.Uint32(expedition), ShipIdList: fleet}); err != nil {
			t.Fatal(err)
		}
		if r := firstOne[*protobuf.SC_40002](t, client, 40002); r.GetResult() != 0 {
			return &protobuf.SC_40004{Result: proto.Uint32(r.GetResult())}
		}
		var stats []*protobuf.STATISTICSINFO
		for _, id := range fleet {
			stats = append(stats, &protobuf.STATISTICSINFO{ShipId: proto.Uint32(id), HpRest: proto.Uint32(10000)})
		}
		client = fakeClient(c.ID)
		if err := game.handleFinishStage(client, &protobuf.CS_40003{System: proto.Uint32(systemBossSingle), Data: proto.Uint32(expedition), Score: proto.Uint32(score), Statistics: stats}); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_40004](t, client, 40004)
	}
	// stage 2 asks for 1 won
	if r := fight(stages[1], scoreS); r.GetResult() == 0 {
		t.Fatal("stage 2 was fought without winning 1")
	}
	r := fight(stages[0], scoreS)
	if r.GetResult() != 0 || len(r.GetShipExpList()) != len(fleet) {
		t.Fatalf("stage 1: result %d, EXP of %d ships", r.GetResult(), len(r.GetShipExpList()))
	}
	exp := false
	for _, drop := range r.GetDropInfo() {
		if drop.GetType() == dropTypeResource && drop.GetId() == 402 && drop.GetNumber() == 30 {
			exp = true
		}
	}
	if !exp {
		t.Errorf("stage 1 did not give 30 Adventure EXP (402): %v", r.GetDropInfo())
	}
	lists, err := activityKeyValues(t.Context(), game.DB.Queries, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	info := &protobuf.ACTIVITYINFO{}
	bossSingleInfo(info, lists[5260])
	if len(info.GetData2List()) != 1 || info.GetData2List()[0] != bossSingleEnemies()[stages[0]].ExpeditionID {
		t.Errorf("stages won: %v", info.GetData2List())
	}
	if accounts := bossSingleDailyCounts(config, lists[5260], time.Now()); len(accounts) != len(stages) {
		t.Errorf("data1_list has %d places, the game reads %d", len(accounts), len(stages))
	}
	// up to the castle (1004: count 1, pre 1003)
	for _, i := range []int{1, 2} {
		if r := fight(stages[i], scoreS); r.GetResult() != 0 {
			t.Fatalf("stage %d: %d", i+1, r.GetResult())
		}
	}
	if r := fight(stages[3], scoreA); r.GetResult() != 0 {
		t.Fatalf("the castle: %d", r.GetResult())
	}
	lists, _ = activityKeyValues(t.Context(), game.DB.Queries, c.ID)
	if accounts := bossSingleDailyCounts(config, lists[5260], time.Now()); accounts[3] != 1 {
		t.Errorf("the castle's fights today: %v", accounts)
	}
	if r := fight(stages[3], scoreS); r.GetResult() == 0 {
		t.Error("the castle allowed a second fight the same day")
	}
	// a defeat does not win the stage
	if r := fight(stages[4], scoreC); r.GetResult() != 0 || len(r.GetDropInfo()) != 0 {
		t.Errorf("defeat in 5: result %d, rewards %v", r.GetResult(), r.GetDropInfo())
	}
}
