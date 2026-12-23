package game

import (
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// openIslandPlans gives an island what opens the daily and weekly plans and all
// they can draw from: the guide's task and every ability.
func openIslandPlans(state *islandState) {
	state.public().TaskInfo.TaskIdListFinish = append(state.public().TaskInfo.TaskIdListFinish, 10001160)
	state.public().AbilityList = sortedKeys(islandInvAbilities)
}

// islandPlan are the offers of a kind standing, what they give together and
// how many count for the week.
func islandPlan(state *islandState, kind uint32) (ids []uint32, exp, funds, counted uint32) {
	for _, offer := range state.public().TaskInfo.TaskListRandom {
		task := islandTasks[offer.GetTaskId()]
		if task.Type != kind {
			continue
		}
		ids = append(ids, offer.GetTaskId())
		exp += task.RewardExp
		counted += task.CountOffset
		for _, drop := range islandTaskDrops(task) {
			if drop.GetId() == islandItemFunds {
				funds += drop.GetNumber()
			}
		}
	}
	return ids, exp, funds, counted
}

// TestEngine_Island_DailyPlan: the plans as BWIKI has them. A day has 7 tasks,
// 500 island exp and 4,000 funds: five that are always there, one of the dishes
// and one of the interactions, with its second step. A week has 6 and 3,000 exp.
func TestEngine_Island_DailyPlan(t *testing.T) {
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now()).ID
	inTx(t, game, commander, func(tx *Tx) error {
		state, err := tx.island()
		if err != nil {
			return err
		}
		openIslandPlans(state)
		// an island that had daily tasks before
		if err := state.setExtra("tasks", islandTaskExtra{DailyRefresh: 1, WeeklyRefresh: 1}); err != nil {
			return err
		}
		always := []uint32{30101001, 30201001, 30301001, 30401001, 30601001}
		drawn, now := map[uint32]bool{}, serverNow()
		for i := range 120 {
			at := now.AddDate(0, 0, i)
			if _, _, err := refreshIslandTasks(state, at); err != nil {
				return err
			}
			ids, exp, funds, counted := islandPlan(state, islandTaskDaily)
			if exp != 500 || funds != 4000 || counted != 7 {
				t.Fatalf("day %d: %v give %d exp and %d funds, %d count; want 500, 4000 and 7", i, ids, exp, funds, counted)
			}
			for _, id := range always {
				if !slices.Contains(ids, id) {
					t.Fatalf("day %d: %v, without %d", i, ids, id)
				}
			}
			groups := map[uint32]int{}
			for _, id := range ids {
				if head := islandPlanFollows(id); head == 0 {
					groups[islandPlanGroup(id)]++
				} else if !slices.Contains(ids, head) {
					t.Fatalf("day %d: %d without its first step", i, id)
				}
			}
			if len(groups) != 7 || slices.Contains(ids, 30000001) {
				t.Fatalf("day %d: %v, want one task of each of 7 groups", i, ids)
			}
			ids, exp, _, _ = islandPlan(state, islandTaskWeekly)
			if len(ids) != 6 || exp != 3000 {
				t.Fatalf("day %d: the week's %v give %d exp, want 6 and 3000", i, ids, exp)
			}
		}
		for range 400 {
			for _, id := range append(drawIslandPlan(state, islandTaskDaily, islandTaskExtra{First: sortedKeys(islandTasks)}, nil, now), drawIslandPlan(state, islandTaskWeekly, islandTaskExtra{}, nil, now)...) {
				drawn[id] = true
			}
		}
		for _, id := range sortedKeys(islandTasks) {
			if task := islandTasks[id]; (task.Type == islandTaskDaily || task.Type == islandTaskWeekly) && islandPlanGroup(id) != islandFirstPlan && !drawn[id] {
				t.Errorf("task %d is never drawn", id)
			}
		}
		return nil
	})
}

// TestEngine_Island_FirstPlan: the plans come with the task that opens them,
// told to the client before its reply. The first days have the beginner's
// tasks, each done once, and then the usual ones.
func TestEngine_Island_FirstPlan(t *testing.T) {
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now()).ID
	now := serverNow()
	submit := func(id uint32, prepare func(state *islandState)) []uint32 {
		t.Helper()
		inTx(t, game, commander, func(tx *Tx) error {
			state, err := tx.island()
			if err != nil {
				return err
			}
			if prepare != nil {
				prepare(state)
			}
			info := state.public().TaskInfo
			running := &protobuf.PB_TASK{Id: proto.Uint32(id), Timestamp: proto.Uint32(1)}
			for _, target := range islandTasks[id].Targets {
				islandTaskProgress(running, target).TargetCount = proto.Uint32(islandTaskTargets[target].Num)
			}
			info.TaskList = append(info.TaskList, running)
			return nil
		})
		client := fakeClient(commander)
		if err := game.handleIslandTaskSubmit(client, &protobuf.CS_21038{TaskId: proto.Uint32(id)}); err != nil {
			t.Fatal(err)
		}
		var offers []uint32
		for _, e := range sentPackets(t, client) {
			switch msg := e.Msg.(type) {
			case *protobuf.SC_21039:
				if msg.GetResult() != 0 {
					t.Fatalf("task %d: result %d", id, msg.GetResult())
				}
				return offers
			case *protobuf.SC_21043:
				for _, offer := range msg.TaskListRandom {
					offers = append(offers, offer.GetTaskId())
				}
			}
		}
		t.Fatalf("task %d: no reply", id)
		return nil
	}
	offers := submit(10001160, func(state *islandState) {
		if _, _, err := refreshIslandTasks(state, now); err != nil {
			t.Fatal(err)
		}
		if n := len(state.public().TaskInfo.TaskListRandom); n != 0 {
			t.Fatalf("%d offers before the plans open", n)
		}
		state.public().AbilityList = sortedKeys(islandInvAbilities)
	})
	first := []uint32{30000001, 30000002, 30000003, 30000004, 30000005, 30000006, 30000007, 30000008}
	var daily []uint32
	for _, id := range offers {
		if islandTasks[id].Type == islandTaskDaily {
			daily = append(daily, id)
		}
	}
	slices.Sort(daily)
	if !slices.Equal(daily, first) {
		t.Fatalf("the plans open with %v, want %v", daily, first)
	}
	if got := submit(30000001, nil); len(got) != 0 {
		t.Fatalf("offers drawn again: %v", got)
	}
	submit(30000007, func(state *islandState) {
		state.public().TaskInfo.TaskIdListFinish = append(state.public().TaskInfo.TaskIdListFinish, 30000006)
	})
	inTx(t, game, commander, func(tx *Tx) error {
		state, err := tx.island()
		if err != nil {
			return err
		}
		if _, _, err := refreshIslandTasks(state, now.AddDate(0, 0, 1)); err != nil {
			return err
		}
		ids, _, _, counted := islandPlan(state, islandTaskDaily)
		for _, id := range []uint32{30000001, 30000006, 30000007} {
			if slices.Contains(ids, id) {
				t.Errorf("the first task %d came back: %v", id, ids)
			}
		}
		if counted != 7 || !slices.Contains(ids, 30000002) {
			t.Errorf("the second day: %v (%d count), want the 5 first ones left and 2 of the usual", ids, counted)
		}
		return nil
	})
}

// TestEngine_Island_PlanUnderWay: an island with the day's and the week's tasks
// of before gets the ones missing the same day, once: what is done stays done,
// what is running keeps its progress, and a delivery left at its first step has
// the second.
func TestEngine_Island_PlanUnderWay(t *testing.T) {
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now()).ID
	now := serverNow()
	inTx(t, game, commander, func(tx *Tx) error {
		state, err := tx.island()
		if err != nil {
			return err
		}
		openIslandPlans(state)
		info := state.public().TaskInfo
		const done, running, step, second = 30401001, 30701001, 30501001, 30501002
		until := uint32(nextDay(now).Unix())
		for _, id := range []uint32{done, running, step, 40501001} {
			info.TaskListRandom = append(info.TaskListRandom, &protobuf.PB_TASK_RANDOM{TaskId: proto.Uint32(id), Timestamp: proto.Uint32(until)})
		}
		info.TaskIdListFinish = append(info.TaskIdListFinish, done, step)
		info.WeekDailyTaskNum = proto.Uint32(9)
		task := &protobuf.PB_TASK{Id: proto.Uint32(running), Timestamp: proto.Uint32(1)}
		islandTaskProgress(task, islandTasks[running].Targets[0]).TargetCount = proto.Uint32(2)
		info.TaskList = append(info.TaskList, task)
		if err := state.setExtra("tasks", islandTaskExtra{DailyRefresh: startOfDay(now).Unix(), WeeklyRefresh: periodStart(now, week).Unix()}); err != nil {
			return err
		}
		var before []uint32
		for i := range 3 {
			removed, gone, err := refreshIslandTasks(state, now)
			if err != nil {
				return err
			}
			if len(removed) != 0 || len(gone) != 0 {
				t.Fatalf("the day's tasks removed: %v, %v", removed, gone)
			}
			ids, exp, funds, counted := islandPlan(state, islandTaskDaily)
			if exp != 500 || funds != 4000 || counted != 7 || !slices.Contains(ids, second) || !slices.Contains(ids, done) {
				t.Fatalf("the day has %v: %d exp, %d funds, %d count", ids, exp, funds, counted)
			}
			weekly, _, _, _ := islandPlan(state, islandTaskWeekly)
			if len(weekly) != 6 || !slices.Contains(weekly, 40501001) {
				t.Fatalf("the week has %v", weekly)
			}
			if ids = append(ids, weekly...); i > 0 && !slices.Equal(ids, before) {
				t.Fatalf("drawn again: %v, then %v", before, ids)
			}
			before = ids
		}
		if !slices.Contains(info.TaskIdListFinish, done) || info.GetWeekDailyTaskNum() != 9 {
			t.Error("what was done was lost")
		}
		if got := islandTaskProgress(islandTask(state, running), islandTasks[running].Targets[0]).GetTargetCount(); got != 2 {
			t.Errorf("the task running has %d of its progress, want 2", got)
		}
		return nil
	})
}

// TestEngine_Island_PlanNotOpenYet: an island of before that hadn't opened the
// plans has no tasks until it does, and then the beginner's at once.
func TestEngine_Island_PlanNotOpenYet(t *testing.T) {
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now()).ID
	now := serverNow()
	inTx(t, game, commander, func(tx *Tx) error {
		state, err := tx.island()
		if err != nil {
			return err
		}
		if err := state.setExtra("tasks", islandTaskExtra{DailyRefresh: startOfDay(now).Unix(), WeeklyRefresh: periodStart(now, week).Unix()}); err != nil {
			return err
		}
		if _, _, err := refreshIslandTasks(state, now); err != nil {
			return err
		}
		if ids, _, _, _ := islandPlan(state, islandTaskDaily); len(ids) != 0 {
			t.Fatalf("the plans aren't open and have %v", ids)
		}
		openIslandPlans(state)
		if err := tx.islandPlanSubmitted(state, 10001160, now); err != nil {
			return err
		}
		ids, _, _, counted := islandPlan(state, islandTaskDaily)
		weekly, _, _, _ := islandPlan(state, islandTaskWeekly)
		if !slices.Contains(ids, 30000001) || counted != 7 || len(weekly) != 6 {
			t.Errorf("just opened: %v (%d count) and %d of the week, want the beginner's and 6", ids, counted, len(weekly))
		}
		return nil
	})
}
