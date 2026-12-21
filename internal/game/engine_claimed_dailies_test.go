package game

import (
	"context"
	"maps"
	"slices"
	"testing"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// The dailies claimed today are in SC_20001 with their submit_time: the
// Missions page adds at progress 0 every one the client has neither running
// nor finished. A new day gives them back as running ones.
func TestEngine_TaskList_KeepsTodaysClaimedDailies(t *testing.T) {
	ctx := context.Background()
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	now := uint32(dayShop.Unix())
	for _, id := range dailyTasks.ids {
		game.DB.DeleteCommanderTask(ctx, db.DeleteCommanderTaskParams{CommanderID: c.ID, TaskID: id})
	}
	if _, err := acceptTasks(ctx, game.DB.Queries, c.ID, dailyTasks.ids, now); err != nil {
		t.Fatal(err)
	}
	claimed := dailyTasks.ids[2]
	if _, err := game.DB.SubmitTask(ctx, db.SubmitTaskParams{SubmitTime: now, CommanderID: c.ID, TaskID: claimed}); err != nil {
		t.Fatal(err)
	}
	submitted := func() map[uint32]uint32 {
		t.Helper()
		list, err := taskList(ctx, game.DB.Queries, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		times := map[uint32]uint32{}
		for _, info := range list.GetInfo() {
			if slices.Contains(dailyTasks.ids, info.GetId()) {
				if _, twice := times[info.GetId()]; twice {
					t.Errorf("%d is listed twice", info.GetId())
				}
				times[info.GetId()] = info.GetSubmitTime()
			}
		}
		return times
	}
	got := submitted()
	for _, id := range dailyTasks.ids {
		want := uint32(0)
		if id == claimed {
			want = now
		}
		if at, listed := got[id]; !listed || at != want {
			t.Errorf("%d: listed %v with submit_time %d, want %d", id, listed, at, want)
		}
	}
	if _, err := renewDailiesForDay(ctx, game.DB.Queries, c.ID, dayShop.AddDate(0, 0, 1)); err != nil {
		t.Fatal(err)
	}
	if got := submitted(); len(got) != len(dailyTasks.ids) || got[claimed] != 0 {
		t.Errorf("the next day: %v, want the %d running", got, len(dailyTasks.ids))
	}
}

// So are the claimed random ones of an open event: the UR exchange page counts
// them in its "Daily Random Missions" row.
func TestEngine_TaskList_KeepsTheClaimedRandomDailies(t *testing.T) {
	ctx := context.Background()
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	now := uint32(dayShop.Unix())
	for _, id := range slices.Sorted(maps.Keys(randomDailyPools())) {
		pool := randomDailyPools()[id]
		if len(pool) == 0 || activityConfigs[id].Type != activityTypeRandomDailyTask {
			continue
		}
		openTestActivity(t, id, activityTypeRandomDailyTask)
		if _, err := acceptTasks(ctx, game.DB.Queries, c.ID, pool[:1], now); err != nil {
			t.Fatal(err)
		}
		if _, err := game.DB.SubmitTask(ctx, db.SubmitTaskParams{SubmitTime: now, CommanderID: c.ID, TaskID: pool[0]}); err != nil {
			t.Fatal(err)
		}
		list, err := taskList(ctx, game.DB.Queries, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(list.GetInfo(), func(i *protobuf.TASKINFO) bool { return i.GetId() == pool[0] && i.GetSubmitTime() == now }) {
			t.Errorf("activity %d: the claimed random mission %d is not in SC_20001", id, pool[0])
		}
		return
	}
	t.Fatal("no random daily activity with a pool")
}
