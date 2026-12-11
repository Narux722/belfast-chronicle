//go:build !core

package game

// Shipyard without conditions (tasks.go, admin_progress.go,
// blueprintresearch.go and blueprinttasks.go): the already delivered
// research mission the game claims again, and the researches the panel
// gives.

import (
	"context"
	"math"
	"slices"
	"sort"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// firstResearch is the lowest-id research with tasks.
func firstResearch(t *testing.T) (uint32, blueprintConfig) {
	t.Helper()
	var ids []uint32
	for id, c := range blueprintConfigs {
		if len(c.taskIDs()) > 0 {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		t.Fatal("no researches")
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids[0], blueprintConfigs[ids[0]]
}

// claim sends CS_20005 and returns SC_20006's result.
func claim(t *testing.T, game *Game, commanderID, id uint32) *protobuf.SC_20006 {
	t.Helper()
	client := fakeClient(commanderID)
	if err := game.handleSubmitTask(client, &protobuf.CS_20005{Id: proto.Uint32(id)}); err != nil {
		t.Fatal(err)
	}
	return firstOne[*protobuf.SC_20006](t, client, 20006)
}

func TestCharacterization_Shipyard_TaskAlreadyDelivered(t *testing.T) {
	_, config := firstResearch(t)
	task := config.taskIDs()[0]
	tc := func(t *testing.T, easy bool) {
		t.Helper()
		game := newGame(t)
		c := newTestCommander(t, game.DB, dayShop)
		now := uint32(dayShop.Unix())
		ctx := context.Background()
		if _, err := acceptTasks(ctx, game.DB.Queries, c.ID, []uint32{task}, now); err != nil {
			t.Fatal(err)
		}
		// just accepted: with the easy rule (remove_all) it is already done and is
		// claimed; without it it is refused as always
		if r := claim(t, game, c.ID, task); (r.GetResult() == 0) != easy {
			t.Fatalf("just accepted: result %d (easy rule %v)", r.GetResult(), easy)
		}
		// delivered (by the game or by the server): the game claims it again and
		// gets 0, without a reward
		if _, err := claimBlueprintTask(ctx, game.DB.Queries, c.ID, task, now); err != nil {
			t.Fatal(err)
		}
		r := claim(t, game, c.ID, task)
		if r.GetResult() != 0 || len(r.GetAwardList()) != 0 {
			t.Fatalf("SC_20006 %v", r)
		}
	}
	t.Run("on", func(t *testing.T) { tc(t, true) })
	// the already delivered task's hook does not depend on the switch
	t.Run("off", func(t *testing.T) {
		if err := withConfig(t, "blueprint_tasks.json", withEnabled(t, "blueprint_tasks.json", false), loadBlueprintTasks); err != nil {
			t.Fatal(err)
		}
		tc(t, false)
	})
	t.Run("another_task_submitted", func(t *testing.T) {
		game := newGame(t)
		c := newTestCommander(t, game.DB, dayShop)
		ctx := context.Background()
		daily := dailyTasks.ids[0]
		game.DB.DeleteCommanderTask(ctx, db.DeleteCommanderTaskParams{CommanderID: c.ID, TaskID: daily})
		if _, err := acceptTasks(ctx, game.DB.Queries, c.ID, []uint32{daily}, uint32(dayShop.Unix())); err != nil {
			t.Fatal(err)
		}
		if _, err := game.DB.SubmitTask(ctx, db.SubmitTaskParams{SubmitTime: uint32(dayShop.Unix()), CommanderID: c.ID, TaskID: daily}); err != nil {
			t.Fatal(err)
		}
		if r := claim(t, game, c.ID, daily); r.GetResult() == 0 {
			t.Fatal("a task that is not a research one, already claimed, was claimed again")
		}
	})
}

// The panel builds a research: its tasks stay claimed, so the Dev. Dock does
// not ask for them endlessly (CS_20007).
func TestCharacterization_Shipyard_PanelBuilds(t *testing.T) {
	blueprintID, config := firstResearch(t)
	tc := func(t *testing.T, withShip bool) {
		t.Helper()
		game := newGame(t)
		c := newTestCommander(t, game.DB, dayShop)
		ctx := context.Background()
		var own uint32
		if withShip {
			inTx(t, game, c.ID, func(tx *Tx) error {
				ship, err := tx.AddShip(config.shipTemplate())
				own = ship.GetId()
				return err
			})
		}
		before := len(boats(t, game, c.ID))
		if _, err := game.UnlockBlueprint(ctx, c.ID, blueprintID); err != nil {
			t.Fatal(err)
		}
		for _, id := range config.taskIDs() {
			task, err := game.DB.GetTask(ctx, db.GetTaskParams{CommanderID: c.ID, TaskID: id})
			if err != nil {
				t.Fatalf("task %d: %v", id, err)
			}
			if task.SubmitTime == 0 || task.Progress < taskConfigs[id].TargetNum {
				t.Errorf("task %d: progress %d/%d, submitted %d", id, task.Progress, taskConfigs[id].TargetNum, task.SubmitTime)
			}
		}
		row, err := blueprintRow(ctx, game.DB.Queries, c.ID, blueprintID)
		if err != nil {
			t.Fatal(err)
		}
		after := len(boats(t, game, c.ID))
		switch {
		case withShip && (row.ShipID != own || after != before):
			t.Errorf("with the ship: the research took %d (its own %d), ships %d -> %d", row.ShipID, own, before, after)
		case !withShip && (row.ShipID == 0 || after != before+1):
			t.Errorf("without the ship: ship %d, ships %d -> %d", row.ShipID, before, after)
		}
		if _, err := game.UnlockBlueprint(ctx, c.ID, blueprintID); err == nil {
			t.Error("building twice is not refused")
		}
	}
	t.Run("without_the_ship", func(t *testing.T) { tc(t, false) })
	t.Run("with_the_ship", func(t *testing.T) { tc(t, true) })
	t.Run("off", func(t *testing.T) {
		if err := withConfig(t, "blueprint_tasks.json", withEnabled(t, "blueprint_tasks.json", false), loadBlueprintTasks); err != nil {
			t.Fatal(err)
		}
		tc(t, false)
	})
}

// Progress with the easy rule: on, a task reaches its target with the
// factor; off, the progress does not change.
func TestCharacterization_Shipyard_EasyProgress(t *testing.T) {
	var tasks []uint32
	for id := range blueprintOfTask {
		tasks = append(tasks, id)
	}
	sort.Slice(tasks, func(i, j int) bool { return tasks[i] < tasks[j] })
	t.Run("on", func(t *testing.T) {
		if !blueprintEasy.on {
			t.Fatal("the real blueprint_tasks.json is off")
		}
		zero, withFactor := 0, 0
		for _, id := range tasks {
			target, ok := blueprintEasyTarget(id)
			if !ok {
				continue
			}
			// since 2026-12-11 a lowered target is the task's target_num for
			// the server and the game (clientRows): the progress stays at it;
			// a task done at once still gets its whole target_num
			meta := blueprintOfficialTarget(id)
			want := target
			if target == 0 {
				zero++
				want = meta
			} else {
				withFactor++
				if target < meta && taskConfigs[id].TargetNum != target {
					t.Errorf("%d: target_num %d in the configs, the lowered one is %d", id, taskConfigs[id].TargetNum, target)
				}
			}
			if got := blueprintEasyProgress(id, target); got != want {
				t.Errorf("%d: with %d progress it stays %d, expected %d", id, target, got, want)
			}
			if target > 0 && blueprintEasyProgress(id, target-1) != target-1 {
				t.Errorf("%d: before the easy target the progress changed", id)
			}
		}
		t.Logf("%d research tasks: %d done at once, %d with factor %.2f", len(tasks), zero, withFactor, blueprintEasy.factor)
		if zero+withFactor == 0 {
			t.Fatal("the easy rule touches no task")
		}
	})
	t.Run("factor", func(t *testing.T) {
		// without remove_all or complete_exp_tasks: the targets go down with the factor
		if err := withConfig(t, "blueprint_tasks.json", withFields(t, "blueprint_tasks.json", map[string]any{"enabled": true, "remove_all": false, "complete_exp_tasks": false, "remove": map[string]any{}}), loadBlueprintTasks); err != nil {
			t.Fatal(err)
		}
		withFactor := 0
		for _, id := range tasks {
			target, ok := blueprintEasyTarget(id)
			if !ok || target == 0 {
				continue
			}
			withFactor++
			meta := blueprintOfficialTarget(id)
			if want := min(uint32(math.Ceil(float64(meta)*blueprintEasy.factor-1e-9)), meta); target != want {
				t.Errorf("%d: easy target %d, expected %d (target %d, factor %g)", id, target, want, meta, blueprintEasy.factor)
			}
		}
		if withFactor == 0 {
			t.Fatal("no task with the factor")
		}
		t.Logf("%d tasks with factor %g", withFactor, blueprintEasy.factor)
	})
	t.Run("off", func(t *testing.T) {
		if err := withConfig(t, "blueprint_tasks.json", withEnabled(t, "blueprint_tasks.json", false), loadBlueprintTasks); err != nil {
			t.Fatal(err)
		}
		if len(blueprintLowered) != 0 {
			t.Fatalf("with the feature off %d targets stay lowered", len(blueprintLowered))
		}
		for _, id := range tasks {
			if _, ok := blueprintEasyTarget(id); ok {
				t.Fatalf("%d: easy rule with the feature off", id)
			}
			if blueprintEasyProgress(id, 1) != 1 || blueprintRemovedTask(id) {
				t.Fatalf("%d: the progress changed or the server delivers it", id)
			}
		}
		if blueprintNoCooldown() {
			t.Fatal("no cooldown with the feature off")
		}
	})
}

// Starting a research (CS_63200), which no transcript of the battery walks:
// with the real configuration (remove_all and fast timers) the tasks that
// open stay delivered, there is no cooldown and the state is sent again
// (SC_63100) after the answer; with both features off, the official
// cooldown and nothing delivered.
func TestCharacterization_Shipyard_StartResearch(t *testing.T) {
	blueprintID, config := firstResearch(t)
	start := func(t *testing.T) (*Game, uint32, []int, int64) {
		t.Helper()
		game := newGame(t)
		c := newTestCommander(t, game.DB, dayShop)
		ctx := context.Background()
		now := uint32(time.Now().Unix())
		for _, id := range config.OpenCondition {
			if _, err := acceptTasks(ctx, game.DB.Queries, c.ID, []uint32{id}, now); err != nil {
				t.Fatal(err)
			}
			if _, err := claimBlueprintTask(ctx, game.DB.Queries, c.ID, id, now); err != nil {
				t.Fatal(err)
			}
		}
		client := fakeClient(c.ID)
		before := time.Now().Unix()
		if err := game.handleStartBlueprint(client, &protobuf.CS_63200{BlueprintId: proto.Uint32(blueprintID)}); err != nil {
			t.Fatal(err)
		}
		if r := firstOne[*protobuf.SC_63201](t, client, 63201).GetResult(); r != 0 {
			t.Fatalf("result %d", r)
		}
		state, err := blueprintState(ctx, game.DB.Queries, c.ID, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return game, c.ID, idsSent(t, client), state.ColdTime - before
	}
	delivered := func(t *testing.T, game *Game, cid uint32) int {
		t.Helper()
		n := 0
		for _, id := range config.taskIDs() {
			task, err := game.DB.GetTask(context.Background(), db.GetTaskParams{CommanderID: cid, TaskID: id})
			if err == nil && task.SubmitTime != 0 {
				n++
			}
		}
		return n
	}
	t.Run("real_config", func(t *testing.T) {
		game, cid, ids, cold := start(t)
		if ids[len(ids)-1] != 63100 {
			t.Errorf("sent %v: SC_63100 missing at the end", ids)
		}
		if cold > 1 {
			t.Errorf("cooldown of %d s", cold)
		}
		if n := delivered(t, game, cid); n != len(config.taskIDs()) {
			t.Errorf("%d of %d tasks submitted", n, len(config.taskIDs()))
		}
	})
	t.Run("off", func(t *testing.T) {
		if err := withConfig(t, "blueprint_tasks.json", withEnabled(t, "blueprint_tasks.json", false), loadBlueprintTasks); err != nil {
			t.Fatal(err)
		}
		if err := withConfig(t, "fast_timers.json", text(`{"enabled": false}`), loadFastTimers); err != nil {
			t.Fatal(err)
		}
		game, cid, ids, cold := start(t)
		if slices.Contains(ids, 63100) {
			t.Errorf("sent %v: SC_63100 without the features", ids)
		}
		if cold < blueprintColdSeconds-5 {
			t.Errorf("cooldown of %d s, the official one is %d", cold, blueprintColdSeconds)
		}
		if n := delivered(t, game, cid); n != 0 {
			t.Errorf("%d tasks delivered without the feature", n)
		}
	})
}
