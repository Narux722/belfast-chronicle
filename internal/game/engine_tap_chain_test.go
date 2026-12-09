package game

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// activityAkashi is Akashi's mission chain (TaskProxy:
// mingshiActivityId).
const activityAkashi = 21

// resultOf is the result of the last SC_11203 the fake client received.
func resultOf(t *testing.T, client *connection.Client) uint32 {
	t.Helper()
	result, seen := uint32(0), false
	for _, e := range sentPackets(t, client) {
		if msg, ok := e.Msg.(*protobuf.SC_11203); ok {
			result, seen = msg.GetResult(), true
		}
	}
	if !seen {
		t.Fatal("no SC_11203")
	}
	return result
}

// TestOracle_ChainOfAkashi_Data: activity 21 is type 17, its first task is
// 5001, the footprints one 5019 (sub_type 100, 11 footprints) and the sixth
// counts a daily mission's claims (sub_type 91). The chain has twenty tasks
// linked by next_task, like the wiki.
func TestOracle_ChainOfAkashi_Data(t *testing.T) {
	config, ok := activityConfigs[activityAkashi]
	if !ok || config.Type != activityTypeTapQuest {
		t.Fatalf("activity %d: %+v", activityAkashi, config)
	}
	quest := tapQuest(config)
	if quest.first != 5001 || quest.touchTask != 5019 || len(quest.touches) != 11 {
		t.Fatalf("chain: %+v", quest)
	}
	if got := taskConfigs[quest.touchTask]; got.SubType != TaskSubTouch || got.TargetNum != 11 {
		t.Fatalf("footprints task: sub_type %d, %d", got.SubType, got.TargetNum)
	}
	long := 0
	for id := quest.first; id != 0; {
		task, ok := taskConfigs[id]
		if !ok {
			t.Fatalf("the chain breaks at task %d", id)
		}
		long++
		if long > 30 {
			t.Fatal("the chain does not end")
		}
		id = 0
		if theNext := task.next; len(theNext) > 0 {
			id = theNext[0]
		}
	}
	if long != 20 {
		t.Fatalf("the chain has %d tasks, the wiki lists 20", long)
	}
	daily := taskConfigs[5006]
	if daily.SubType != TaskSubClaimTask || !slices.Equal(daily.target.ids, []uint32{7203}) || taskConfigs[7203].Type != taskTypeRoutine {
		t.Fatalf("sixth task: sub_type %d, target %v", daily.SubType, daily.target.ids)
	}
}

// TestEngine_ChainOfAkashi: cmd 1 gives the first task only once; a
// footprint (cmd 2) only counts with the footprints task in progress, once
// each, and stays in data1_list.
func TestEngine_ChainOfAkashi(t *testing.T) {
	official(t)
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()
	config := activityConfigs[activityAkashi]
	quest := tapQuest(config)
	if activityOperation(config.Type) == nil {
		t.Fatal("type 17 has nobody to handle it")
	}

	list, err := game.activityList(ctx, commander)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(list.GetActivityList(), func(a *protobuf.ACTIVITYINFO) bool { return a.GetId() == activityAkashi }) {
		t.Fatal("activity 21 is not in SC_11200: the game would not show the footprints")
	}

	operate := func(cmd, arg1 uint32) uint32 {
		t.Helper()
		client := fakeClient(commander.ID)
		req := &protobuf.CS_11202{ActivityId: proto.Uint32(activityAkashi), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(arg1)}
		if err := game.tapQuestOperation(client, config, req); err != nil {
			t.Fatal(err)
		}
		return resultOf(t, client)
	}
	task := func(id uint32) (db.CommanderTask, bool) {
		t.Helper()
		row, err := game.DB.GetTask(ctx, db.GetTaskParams{CommanderID: commander.ID, TaskID: id})
		return row, err == nil
	}

	if r := operate(tapQuestCmdTouch, 3); r == 0 {
		t.Fatal("a footprint counted without the footprints task")
	}
	if r := operate(tapQuestCmdStart, 0); r != 0 {
		t.Fatalf("cmd 1: result %d", r)
	}
	if _, ok := task(quest.first); !ok {
		t.Fatal("cmd 1 did not give the first task")
	}
	if r := operate(tapQuestCmdStart, 0); r == 0 {
		t.Fatal("the chain started twice")
	}

	// with the footprints task in progress
	if _, err := acceptTasks(ctx, game.DB.Queries, commander.ID, []uint32{quest.touchTask}, uint32(time.Now().Unix())); err != nil {
		t.Fatal(err)
	}
	if r := operate(tapQuestCmdTouch, 3); r != 0 {
		t.Fatalf("footprint 3: result %d", r)
	}
	if r := operate(tapQuestCmdTouch, 3); r == 0 {
		t.Fatal("the same footprint counted twice")
	}
	if r := operate(tapQuestCmdTouch, 99); r == 0 {
		t.Fatal("a footprint that does not exist counted")
	}
	if r := operate(tapQuestCmdTouch, 7); r != 0 {
		t.Fatalf("footprint 7: result %d", r)
	}
	state, err := activityState(ctx, game.DB.Queries, commander.ID, config)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(state.Data1List, []uint32{3, 7}) {
		t.Fatalf("data1_list: %v", state.Data1List)
	}
	if row, _ := task(quest.touchTask); row.Progress != 2 {
		t.Fatalf("footprints task: %d of 2", row.Progress)
	}
}

// TestEngine_ChainOfAkashi_Targets: the chain's steps that ask for something
// in particular count it: opening a T3 Sakura Tech Pack (5011, item 30033)
// and crafting the Healing Cat's Paw (5020, recipe 11028); another pack or
// another recipe, no.
func TestEngine_ChainOfAkashi_Targets(t *testing.T) {
	official(t)
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()
	if _, err := acceptTasks(ctx, game.DB.Queries, commander.ID, []uint32{5011, 5020}, uint32(time.Now().Unix())); err != nil {
		t.Fatal(err)
	}
	inTx(t, game, commander.ID, func(tx *Tx) error {
		tx.event(TaskEvent{SubType: TaskSubUseItem, Target: 30033, Count: 2}) // T3 Sakura Tech Pack
		tx.event(TaskEvent{SubType: TaskSubUseItem, Target: 30013, Count: 5}) // another pack
		tx.event(TaskEvent{SubType: TaskSubCraftGear, Target: 11020, Count: 3})
		tx.event(TaskEvent{SubType: TaskSubCraftGear, Target: 11028, Count: 1})
		return nil
	})
	for id, want := range map[uint32]uint32{5011: 2, 5020: 1} {
		row, err := game.DB.GetTask(ctx, db.GetTaskParams{CommanderID: commander.ID, TaskID: id})
		if err != nil || row.Progress != want {
			t.Errorf("task %d: %d, wanted %d (%v)", id, row.Progress, want, err)
		}
	}
}

// TestEngine_ClaimsOfDailies: claiming a daily mission leaves its event (the
// one Akashi's chain's sixth task counts); claiming another task, nothing.
func TestEngine_ClaimsOfDailies(t *testing.T) {
	official(t)
	if got := taskClaimEvents(5001); got != nil {
		t.Fatalf("a task nobody counts left an event: %v", got)
	}
	if got := taskClaimEvents(7203); len(got) != 1 || got[0].SubType != TaskSubClaimTask || got[0].Target != 7203 {
		t.Fatalf("daily mission 7203: %v", got)
	}
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()
	if _, err := acceptTasks(ctx, game.DB.Queries, commander.ID, []uint32{5006}, uint32(time.Now().Unix())); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		inTx(t, game, commander.ID, func(tx *Tx) error {
			tx.event(taskClaimEvents(7203)...)
			tx.event(taskClaimEvents(7201)...) // another daily: not the one it asks for
			return nil
		})
	}
	row, err := game.DB.GetTask(ctx, db.GetTaskParams{CommanderID: commander.ID, TaskID: 5006})
	if err != nil || row.Progress != 3 {
		t.Fatalf("task 5006: %d of 3 (%v)", row.Progress, err)
	}
}
