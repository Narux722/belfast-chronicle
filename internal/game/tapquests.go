package game

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// The questlines a tap starts (activity type 17, which ActivityConst gives no
// name): Akashi's, activity 21, twenty tasks that end with the ship. Its
// config_id is the questline's first task; its config_data [the task the
// pawprints count for, [the pawprints]].
//
//   - Tapping Akashi in her shop 30 times (task_data_trigger 1, counted by
//     the client: ClickMingShiCommand, TaskProxy:getmingshiTaskID) sends
//     CS_11202 cmd 1: the first task is given (SC_20003), once. Each task
//     claimed gives the next (next_task).
//   - The pawprints hidden in eleven screens show while the commander never
//     had the first task (a tap only tips then) and while the pawprint task
//     runs (TaskProxy:mingshiTouchFlagEnabled). A tap on one then sends cmd
//     2, arg1 the pawprint (TaskProxy:dealMingshiTouchFlag): it is added to
//     data1_list, as the client does on result 0, and counts for the task
//     (sub_type 100).
//   - The sixth task counts a daily mission's claims (sub_type 91, target the
//     mission): taskClaimEvents.
//
// A refused operation gets result 1, which the client shows as an error.
// [client 9.3.397: controller/command/player/clickmingshicommand.lua,
// model/proxy/taskproxy.lua, controller/command/activity/
// activityoperationcommand.lua; wiki EN: Akashi/Questline]

const (
	activityTypeTapQuest = 17

	tapQuestCmdStart = 1 // the first task
	tapQuestCmdTouch = 2 // a pawprint found, arg1

	TaskSubClaimTask = 91  // a task claimed, target: the task
	TaskSubTouch     = 100 // a questline's pawprints found
)

// tapQuestConfig is a type 17 activity's config: its first task, the task
// its pawprints count for and the pawprints.
type tapQuestConfig struct {
	first, touchTask uint32
	touches          []uint32
}

func tapQuest(config activityConfig) tapQuestConfig {
	quest := tapQuestConfig{first: config.ConfigID}
	var data []json.RawMessage
	if json.Unmarshal(config.ConfigData, &data) == nil && len(data) >= 2 {
		_ = json.Unmarshal(data[0], &quest.touchTask)
		_ = json.Unmarshal(data[1], &quest.touches)
	}
	return quest
}

// tapQuestOperation answers the questline's CS_11202.
func (game *Game) tapQuestOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	quest := tapQuest(config)
	now := uint32(time.Now().Unix())
	err := game.tx(ctx, client, func(tx *Tx) error {
		switch req.GetCmd() {
		case tapQuestCmdStart:
			// once: a commander that has, or had, the first task isn't given
			// it again
			_, err := tx.GetTask(ctx, db.GetTaskParams{CommanderID: client.CommanderID, TaskID: quest.first})
			if err == nil {
				return errRefused
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			added, err := acceptTasks(ctx, tx.Queries, client.CommanderID, []uint32{quest.first}, now)
			if err != nil {
				return err
			}
			if added == nil || len(added.Info) == 0 {
				return errRefused
			}
			tx.push(added)
			return nil
		case tapQuestCmdTouch:
			touch := req.GetArg1()
			if !slices.Contains(quest.touches, touch) {
				return errRefused
			}
			task, err := tx.GetTask(ctx, db.GetTaskParams{CommanderID: client.CommanderID, TaskID: quest.touchTask})
			if errors.Is(err, sql.ErrNoRows) || (err == nil && task.SubmitTime != 0) {
				return errRefused // the pawprint task isn't running
			}
			if err != nil {
				return err
			}
			state, err := activityState(ctx, tx.Queries, client.CommanderID, config)
			if err != nil {
				return err
			}
			if slices.Contains(state.Data1List, touch) {
				return errRefused
			}
			state.Data1List = append(state.Data1List, touch)
			if err := tx.SaveActivity(ctx, db.SaveActivityParams(state)); err != nil {
				return err
			}
			tx.event(TaskEvent{SubType: TaskSubTouch, Count: 1})
			return nil
		}
		return errRefused
	})
	if err != nil && !refused(err) {
		return err
	}
	return client.Send(&protobuf.SC_11203{Result: result(err)})
}

// claimCountedTasks are the tasks whose claims something counts: the daily
// missions (the Naval Devotion Medal counts them, trophycounts.go) and the
// targets of the tasks that count a task's claims (sub_type 91). The others
// leave no counter behind.
var claimCountedTasks = sync.OnceValue(func() map[uint32]bool {
	counted := map[uint32]bool{}
	for id, config := range taskConfigs {
		if config.Type == taskTypeRoutine {
			counted[id] = true
		}
	}
	for _, id := range taskIDsBySubType[TaskSubClaimTask] {
		for _, target := range taskConfigs[id].target.ids {
			counted[target] = true
		}
	}
	return counted
})

// taskClaimEvents is the event of a task claimed, for the tasks and the
// medal that count it.
func taskClaimEvents(taskID uint32) []TaskEvent {
	if !claimCountedTasks()[taskID] {
		return nil
	}
	return []TaskEvent{{SubType: TaskSubClaimTask, Target: taskID, Count: 1}}
}
