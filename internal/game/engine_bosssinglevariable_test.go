package game

import (
	"slices"
	"testing"
)

// TestEngine_ValleyHospital_AllCluesReach: each of the 105 clues
// (sub_type 9006) has a stage that offers all its targets (strategy_id) and
// lets pick them (strategy_num), and that sortie counts it; with one target
// less, it does not.
func TestEngine_ValleyHospital_AllCluesReach(t *testing.T) {
	tasks := clueTasks()
	if len(tasks) != 105 {
		t.Fatalf("sub_type 9006 tasks: %d, the client has 105 (activity_clue)", len(tasks))
	}
	countRows := func(stage uint32, targets []uint32, task uint32) bool {
		return slices.ContainsFunc(clueTaskEvents(stage, targets), func(e TaskEvent) bool {
			return e.SubType == taskSubClueStage && e.Target == task && e.Count == 1
		})
	}
	for _, task := range tasks {
		if got := taskConfigs[task.id].target; !got.matches(task.id) || got.matches(task.stages[0]) {
			t.Errorf("task %d: it does not count by its id", task.id)
		}
		reached := false
		for _, stage := range task.stages {
			enemy := variableEnemies()[stage]
			if uint32(len(task.targets)) > enemy.StrategyNum || slices.ContainsFunc(task.targets, func(s uint32) bool { return !slices.Contains(enemy.StrategyID, s) }) {
				continue
			}
			reached = true
			if !countRows(stage, task.targets, task.id) {
				t.Errorf("task %d: a victory in %d with %v does not count it", task.id, stage, task.targets)
			}
			if len(task.targets) > 0 && countRows(stage, task.targets[1:], task.id) {
				t.Errorf("task %d: it counts it without %d", task.id, task.targets[0])
			}
		}
		if !reached {
			t.Errorf("task %d: no stage of %v offers %v", task.id, task.stages, task.targets)
		}
	}
	// a stage that is not the task's does not count it (21507: only the ESP)
	if countRows(2001, nil, 21507) {
		t.Error("a victory in T1 counted task 21507 of the ESP")
	}
}
