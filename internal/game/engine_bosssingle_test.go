package game

// The event's boss stages (type 111) of r15.

import (
	"context"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestOracle_SingleBoss_Stages: 51304 fights its stages as performance
// battles (BattleGateRewardPerform): winning sends cmd 2 with the expedition
// and the client adds it to data2_list; the stage opens with its pre_chapter
// won (IsUnlockByEnemyId); winning counts for the stage's missions (sub_type
// 20 with the expedition as the target) and stays on logging in again.
func TestOracle_SingleBoss_Stages(t *testing.T) {
	const act = 51304
	old, existed := activityConfigs[act]
	if !existed || old.Type != activityTypeBossSingle {
		t.Fatalf("51304: %+v, the client says type 111", old)
	}
	open := old
	open.Time = gamedata.Window{Always: true}
	activityConfigs[act] = open
	defer func() { activityConfigs[act] = old }()
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	win := func(expedition uint32) uint32 {
		client := fakeClient(c.ID)
		if err := game.handleActivityOperation(client, &protobuf.CS_11202{ActivityId: proto.Uint32(act), Cmd: proto.Uint32(2), Arg1: proto.Uint32(expedition)}); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_11203](t, client, 11203).GetResult()
	}
	if r := win(2079002); r == 0 {
		t.Error("won STAGE-2 without winning STAGE-1")
	}
	if r := win(2000001); r == 0 {
		t.Error("won an expedition that is not the page's")
	}
	tx, _ := inTx(t, game, c.ID, func(tx *Tx) error { return tx.winBossSingle(open, 2079001, time.Now()) })
	if !slices.ContainsFunc(tx.events, func(e TaskEvent) bool { return e.SubType == TaskSubWin && e.Target == 2079001 }) {
		t.Errorf("events %+v: the victory with target 2079001 is missing (mission 29065)", tx.events)
	}
	if r := win(2079002); r != 0 {
		t.Fatalf("STAGE-2 with STAGE-1 won: result %d", r)
	}
	list, err := game.activityList(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	for _, info := range list.GetActivityList() {
		if info.GetId() == act && !slices.Equal(info.GetData2List(), []uint32{2079001, 2079002}) {
			t.Errorf("SC_11200 data2_list %v (2079001 y 2079002)", info.GetData2List())
		}
	}
}
