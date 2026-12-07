package game

// "Defeat the Boss Fleet of B3/D3 with Guam still afloat in your fleet"
// (local, 2026-11-29): task_data_template
// sub_type 16, 93 tasks (r04: 24958-24962). Two conditions, target_id the
// boss expeditions and target_id_2 the ship's templates (each limit break),
// where a task event has one target. So each of those tasks takes its own id
// as its target (bossAfloatTarget, from loadTasks), and a won battle against
// one of its bosses with one of its ships in the battle and hp left records
// an event with the task's id (bossAfloatEvents, from battle.go). Nothing
// counted it before. Switched off with quests.json's live_counters.

import (
	"slices"
	"sync"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TaskSubBossAfloat is sub_type 16, a boss defeated with a given ship afloat.
const TaskSubBossAfloat = 16

// bossAfloatTarget is the target a task counts: for sub_type 16, its own id.
func bossAfloatTarget(id uint32, config taskConfig) taskTarget {
	if config.SubType != TaskSubBossAfloat {
		return config.target
	}
	return taskTarget{ids: []uint32{id}}
}

type bossAfloatTask struct {
	id     uint32
	bosses []uint32 // expedition ids
	groups []uint32 // ship groups
}

// bossAfloatTasks are the sub_type 16 tasks' conditions, read once.
var bossAfloatTasks = sync.OnceValue(func() []bossAfloatTask {
	var tasks []bossAfloatTask
	for _, id := range taskIDsBySubType[TaskSubBossAfloat] {
		config := taskConfigs[id]
		task := bossAfloatTask{id: id, bosses: gamedata.IDs(config.TargetID)}
		for _, template := range gamedata.IDs(config.TargetID2) {
			if group := shipGroup(template); !slices.Contains(task.groups, group) {
				task.groups = append(task.groups, group)
			}
		}
		if len(task.bosses) > 0 && len(task.groups) > 0 {
			tasks = append(tasks, task)
		}
	}
	return tasks
})

// bossAfloatEvents are a won battle's sub_type 16 events: one per task whose
// boss it was (expedition) with one of its ships afloat at the end.
func bossAfloatEvents(expedition uint32, statistics []*protobuf.STATISTICSINFO, ships map[uint32]db.Ship) []TaskEvent {
	afloat := map[uint32]bool{}
	for _, stat := range statistics {
		if ship, ok := ships[stat.GetShipId()]; ok && stat.GetHpRest() > 0 {
			afloat[shipGroup(ship.TemplateID)] = true
		}
	}
	var events []TaskEvent
	for _, task := range bossAfloatTasks() {
		if !slices.Contains(task.bosses, expedition) {
			continue
		}
		if slices.ContainsFunc(task.groups, func(group uint32) bool { return afloat[group] }) {
			events = append(events, TaskEvent{SubType: TaskSubBossAfloat, Target: task.id, Count: 1})
		}
	}
	return questEvents(events...)
}
