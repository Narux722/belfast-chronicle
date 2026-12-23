//go:build !core

package gamedata

// What an event's pages ask for in tables with dates of their own. The client keeps
// those with the dates of their last official run, so a rotation that opens the page
// had it with everything behind it closed, in the server and in the game:
//
//   - the Emergency Module Development raid (expedition_daily_template 801,
//     limit_period), a week every few months, which came with a list of missions to
//     clear it five times;
//   - the missions of the island's own events (island_task, unlock_time): the
//     rewards of Tactical Simulation (April 2026) and the seven days of Core Sync
//     (June 2026).
//
// While a rotation has the page open, they are open too.

import (
	"encoding/json"
	"slices"
)

// The activity types whose missions are the island's (island_task): the points of a
// game of the island, and a list by day with none of its own (IslandTaskActhelper.
// IsIslandTaskAct).
const (
	activityIslandPoints = 890
	activityTaskList     = 18
	islandEventTask      = 9 // island_task.type
)

// taskSubStage is the sub_type of "clear one of these stages n times": target_id
// the stages.
const taskSubStage = 26

// raidRules open the raids the missions of the open activities ask for: window is
// the rotation's.
func raidRules(rotation string, open []uint32, activities map[uint32]map[string]json.RawMessage, window json.RawMessage) ([]Rule, error) {
	raw, err := tableWithRuns("expedition_daily_template")
	if err != nil {
		return nil, err
	}
	raids, err := rows[struct {
		Period json.RawMessage `json:"limit_period"`
		Stages [][]uint32      `json:"expedition_and_lv_limit_list"`
	}](raw)
	if err != nil {
		return nil, err
	}
	raidOf := map[uint32]uint32{} // stage -> the raid with dates it belongs to
	for id, raid := range raids {
		var dates [2][2][3]int
		if json.Unmarshal(raid.Period, &dates) != nil {
			continue // "" is always
		}
		for _, stage := range raid.Stages {
			if len(stage) > 0 {
				raidOf[stage[0]] = id
			}
		}
	}
	if len(raidOf) == 0 {
		return nil, nil
	}
	if raw, err = tableWithRuns("task_data_template"); err != nil {
		return nil, err
	}
	tasks, err := rows[struct {
		Kind   uint32          `json:"sub_type"`
		Stages json.RawMessage `json:"target_id"`
	}](raw)
	if err != nil {
		return nil, err
	}
	var asked []uint32
	for _, activity := range open {
		for id := range numbersIn(activities[activity]["config_data"]) {
			if tasks[id].Kind != taskSubStage {
				continue
			}
			for stage := range numbersIn(tasks[id].Stages) {
				if raid, ok := raidOf[stage]; ok && !slices.Contains(asked, raid) {
					asked = append(asked, raid)
				}
			}
		}
	}
	if len(asked) == 0 {
		return nil, nil
	}
	slices.Sort(asked)
	return []Rule{{
		Comment: "rotation " + rotation + ": the raids its missions ask for",
		IDs:     asked,
		Set:     map[string]json.RawMessage{"limit_period": window},
	}}, nil
}

// islandTaskRules open the island's missions of the open activities: those of an
// event with the first day of the activity (the client says which are whose in
// island_activity_template and island_activity_pt_page, by hand).
func islandTaskRules(rotation string, open []uint32, activities map[uint32]map[string]json.RawMessage, window json.RawMessage) ([]Rule, error) {
	firstDay := func(raw json.RawMessage) ([3]int, bool) {
		var timer []json.RawMessage // ["timer", start, end], or the two dates alone
		if json.Unmarshal(raw, &timer) != nil || len(timer) < 2 {
			return [3]int{}, false
		}
		var start [2][3]int
		if json.Unmarshal(timer[len(timer)-2], &start) != nil {
			return [3]int{}, false
		}
		return start[0], true
	}
	days := map[[3]int]bool{}
	for _, id := range open {
		var kind uint32
		if json.Unmarshal(activities[id]["type"], &kind) != nil {
			continue
		}
		if kind != activityIslandPoints && (kind != activityTaskList || len(numbersIn(activities[id]["config_data"])) > 0) {
			continue
		}
		if day, ok := firstDay(activities[id]["time"]); ok {
			days[day] = true
		}
	}
	if len(days) == 0 {
		return nil, nil
	}
	raw, err := tableWithRuns("island_task")
	if err != nil {
		return nil, err
	}
	tasks, err := rows[struct {
		Type   uint32          `json:"type"`
		Unlock json.RawMessage `json:"unlock_time"`
	}](raw)
	if err != nil {
		return nil, err
	}
	var asked []uint32
	for id, task := range tasks {
		if day, ok := firstDay(task.Unlock); ok && task.Type == islandEventTask && days[day] {
			asked = append(asked, id)
		}
	}
	if len(asked) == 0 {
		return nil, nil
	}
	slices.Sort(asked)
	return []Rule{{
		Comment: "rotation " + rotation + ": the missions of its events in the island",
		IDs:     asked,
		Set:     map[string]json.RawMessage{"unlock_time": window},
	}}, nil
}
