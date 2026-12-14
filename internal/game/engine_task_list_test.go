package game

import (
	"context"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_TaskList_ShowsNextDay (a play report): a daily task list (type
// 18, 5140 of r05, Night Princess's Festive Feast) with the 7 days open
// delivers all the tasks on the first cmd 1. The game does not ask again (it
// already has them) and the page stayed on the day whose tasks had just been
// claimed. On claiming a day's, the server moves data3 to the next and tells
// it (SC_11201); on login, the activity list brings the right day even if
// what was saved fell behind.
func TestEngine_TaskList_ShowsNextDay(t *testing.T) {
	old, ok := activityConfigs[5140]
	if !ok || old.Type != activityTypeTaskList {
		t.Fatalf("5140: %+v", old)
	}
	t.Cleanup(func() { activityConfigs[5140] = old })
	config := old
	today := startOfDay(time.Now())
	config.Time = gamedata.Window{Start: today.AddDate(0, 0, -10), End: today.AddDate(0, 0, 30)}
	activityConfigs[5140] = config
	days := taskListDays(config)
	if len(days) != 7 {
		t.Fatalf("5140 with %d days", len(days))
	}
	game := newGame(t)
	com := newTestCommander(t, game.DB, time.Now())
	if r := operate(t, game, com.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5140), Cmd: proto.Uint32(1)}); r.GetResult() != 0 {
		t.Fatalf("cmd 1: result %d", r.GetResult())
	}
	if d := stateOf(t, game, com.ID, config).Data3; d != 1 {
		t.Fatalf("after cmd 1, day %d", d)
	}
	ctx := context.Background()
	claim := func(day int) []proto.Message {
		client := fakeClient(com.ID)
		for _, id := range days[day-1] {
			theTask, err := game.DB.GetTask(ctx, db.GetTaskParams{CommanderID: com.ID, TaskID: id})
			if err != nil {
				t.Fatalf("task %d of day %d not delivered: %v", id, day, err)
			}
			if _, err := game.claimTasks(ctx, client, []taskClaimed{{task: theTask, config: taskConfigs[id]}}, nil); err != nil {
				t.Fatal(err)
			}
		}
		var msgs []proto.Message
		for _, e := range sentPackets(t, client) {
			msgs = append(msgs, e.Msg)
		}
		return msgs
	}
	dayNotified := func(msgs []proto.Message) uint32 {
		var day uint32
		for _, m := range msgs {
			if notice, ok := m.(*protobuf.SC_11201); ok && notice.GetActivityInfo().GetId() == 5140 {
				day = notice.GetActivityInfo().GetData3()
			}
		}
		return day
	}
	for day := 1; day <= 2; day++ {
		msgs := claim(day)
		if d := stateOf(t, game, com.ID, config).Data3; d != uint32(day+1) {
			t.Errorf("day %d claimed, the page keeps day %d", day, d)
		}
		if d := dayNotified(msgs); d != uint32(day+1) {
			t.Errorf("day %d claimed, the notice says day %d", day, d)
		}
	}
	// what was saved before the fix: the page stayed on day 2 with its tasks
	// claimed; on login, the list brings day 3
	inTx(t, game, com.ID, func(tx *Tx) error {
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		state.Data3 = 2
		return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
	})
	list, err := game.activityList(ctx, com)
	if err != nil {
		t.Fatal(err)
	}
	var seen uint32
	for _, info := range list.GetActivityList() {
		if info.GetId() == 5140 {
			seen = info.GetData3()
		}
	}
	if seen != 3 {
		t.Errorf("on login, the page shows day %d; 3 was expected", seen)
	}
	// with the seven claimed, it stays on the last
	for day := 3; day <= 7; day++ {
		claim(day)
	}
	if d := stateOf(t, game, com.ID, config).Data3; d != 7 {
		t.Errorf("with everything claimed, day %d", d)
	}
}

// TestEngine_ActivityTasks_OnlyKnownOnes: an activity's list can name tasks
// its table doesn't have (5751 has 211006 for 21106, 50603 four that were
// never released). The client answers each one with "Unable to find mission
// config", so none is handed out and the rest keep their order.
func TestEngine_ActivityTasks_OnlyKnownOnes(t *testing.T) {
	for _, config := range taskActivities {
		if isPassType(config.Type) {
			continue // its config_data are groups of tasks
		}
		for _, id := range activityTaskIDs(config, time.Now()) {
			if _, known := taskConfigs[id]; !known {
				t.Errorf("activity %d hands out task %d, which has no row", config.ID, id)
			}
		}
	}
	config, ok := activityConfigs[50603]
	if !ok {
		t.Fatal("no activity 50603")
	}
	listed := gamedata.IDs(config.ConfigData)
	tasks := activityTaskIDs(config, time.Now())
	if len(tasks) == 0 || len(tasks) >= len(listed) {
		t.Fatalf("50603 lists %d tasks and hands out %d", len(listed), len(tasks))
	}
	if !slices.IsSortedFunc(tasks, func(a, b uint32) int { return slices.Index(listed, a) - slices.Index(listed, b) }) {
		t.Errorf("the order of the list changed: %v", tasks)
	}
}
