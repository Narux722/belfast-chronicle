package game

// The Ninjutsu Dojo of The Ninja Scrolls: Azur Flash (r04, 5099, type 107).

import (
	"context"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_DojoNinja: the Shinobi Teachings the missions pay ([2, 59507,
// n]) go to the dojo's data1; cmd 2 raises an attribute by its cost
// (activity_event_pt_consume), gives arg_list's reward and counts what was
// spent for "Spend 1,000 Shinobi Teachings in the Ninjutsu Dojo" (sub_type
// 123); the game receives one level per attribute (data1_list) and the
// rewards taken.
func TestEngine_DojoNinja(t *testing.T) {
	config := openTestActivity(t, 5099, activityTypeTrain)
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()
	if _, err := acceptTasks(ctx, game.DB.Queries, c.ID, []uint32{19522}, uint32(time.Now().Unix())); err != nil {
		t.Fatal(err)
	}
	// an event mission's reward: 600 Teachings as a placeholder item
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops(configDrops([][]uint32{{2, 59507, 600}}))
	})
	if s := stateOf(t, game, c.ID, config); s.Data1 != 600 {
		t.Fatalf("the dojo's data1 = %d, the 600 Teachings were expected", s.Data1)
	}
	raise := func(attr uint32, rewards ...uint32) *protobuf.SC_11203 {
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5099), Cmd: proto.Uint32(2), Arg1: proto.Uint32(attr), ArgList: rewards})
	}
	r := raise(1, 1)
	if r.GetResult() != 0 {
		t.Fatalf("raising attribute 1: result %d", r.GetResult())
	}
	if len(r.GetAwardList()) != 1 || r.GetAwardList()[0].GetType() != dropTypeResource || r.GetAwardList()[0].GetNumber() != 500 {
		t.Errorf("reward 1: %v, expected [1, 1, 500] (reward_display)", r.GetAwardList())
	}
	s := stateOf(t, game, c.ID, config)
	if s.Data1 != 300 || !slices.Equal([]uint32(s.Data1List), []uint32{1, 0, 0, 0, 0}) {
		t.Errorf("after raising: data1 %d, data1_list %v; expected 300 and [1 0 0 0 0]", s.Data1, s.Data1List)
	}
	if raise(1, 2).GetResult() == 0 {
		t.Error("raised attribute 1 to level 2 with 300 Teachings (it costs 500)")
	}
	if r := operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5099), Cmd: proto.Uint32(1), ArgList: []uint32{1}}); r.GetResult() == 0 {
		t.Error("gave reward 1 twice")
	}
	task, err := game.DB.GetTask(ctx, db.GetTaskParams{CommanderID: c.ID, TaskID: 19522})
	if err != nil {
		t.Fatal(err)
	}
	if task.Progress != 300 {
		t.Errorf("19522 (Spend 1,000 Shinobi Teachings) at %d, the 300 spent were expected", task.Progress)
	}
	list, err := game.activityList(ctx, db.Commander{ID: c.ID})
	if err != nil {
		t.Fatal(err)
	}
	for _, info := range list.GetActivityList() {
		if info.GetId() == 5099 && (len(info.GetData1List()) != 5 || !slices.Equal(info.GetData2List(), []uint32{1})) {
			t.Errorf("the dojo's SC_11200: data1_list %v, data2_list %v", info.GetData1List(), info.GetData2List())
		}
	}
}
