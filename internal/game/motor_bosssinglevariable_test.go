package game

import (
	"slices"
	"testing"
)

// TestMotor_ValleyHospital_TodasLasPistasSeAlcanzan: cada una de las 105
// pistas (sub_type 9006) tiene una etapa que ofrece todos sus objetivos
// (strategy_id) y deja elegirlos (strategy_num), y esa salida la cuenta; con
// un objetivo de menos no.
func TestMotor_ValleyHospital_TodasLasPistasSeAlcanzan(t *testing.T) {
	tasks := clueTasks()
	if len(tasks) != 105 {
		t.Fatalf("tareas sub_type 9006: %d, el cliente tiene 105 (activity_clue)", len(tasks))
	}
	cuenta := func(stage uint32, targets []uint32, task uint32) bool {
		return slices.ContainsFunc(clueTaskEvents(stage, targets), func(e TaskEvent) bool {
			return e.SubType == taskSubClueStage && e.Target == task && e.Count == 1
		})
	}
	for _, task := range tasks {
		if got := taskConfigs[task.id].target; !got.matches(task.id) || got.matches(task.stages[0]) {
			t.Errorf("tarea %d: no cuenta por su id", task.id)
		}
		alcanzada := false
		for _, stage := range task.stages {
			enemy := variableEnemies()[stage]
			if uint32(len(task.targets)) > enemy.StrategyNum || slices.ContainsFunc(task.targets, func(s uint32) bool { return !slices.Contains(enemy.StrategyID, s) }) {
				continue
			}
			alcanzada = true
			if !cuenta(stage, task.targets, task.id) {
				t.Errorf("tarea %d: una victoria en %d con %v no la cuenta", task.id, stage, task.targets)
			}
			if len(task.targets) > 0 && cuenta(stage, task.targets[1:], task.id) {
				t.Errorf("tarea %d: la cuenta sin %d", task.id, task.targets[0])
			}
		}
		if !alcanzada {
			t.Errorf("tarea %d: ninguna etapa de %v ofrece %v", task.id, task.stages, task.targets)
		}
	}
	// una etapa que no es de la tarea no la cuenta (21507: solo la ESP)
	if cuenta(2001, nil, 21507) {
		t.Error("una victoria en T1 contó la tarea 21507 de la ESP")
	}
}
