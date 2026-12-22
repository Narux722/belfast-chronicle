package game

// Derived quest progress, live (local, 2026-11-30, quests.json derived): the
// sub types that are a state of the commander (three stars on a chapter,
// ship levels, affinity, skill levels, academy levels...: questState.progress)
// were worked out at login and on a claim only, so a mission reached in the
// middle of a session stayed "Go" / x/N until the next login (the client
// sends no claim before its own isFinish). After every transaction with task
// events (a battle, a retreat, an upgrade...) or that says it changed what
// they read (questStateChanged), the accepted tasks and the running
// activities' tasks of those sub types are worked out again;
// the ones that went up are stored and pushed (SC_20002, SC_20202).
//
// questState loads what a sub type needs only when a held task asks for it,
// so a transaction with no such task held costs two task lists.

import (
	"context"
	"maps"
	"slices"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// derivedQuestsAfterEvents is the pushes of the derived tasks that went up
// after a request; changed tells whether it recorded a task event or changed
// what they read without one (questStateChanged: a lesson's end, a ship built,
// given or trained...).
func derivedQuestsAfterEvents(ctx context.Context, queries *db.Queries, commanderID uint32, changed bool, ships *commanderShips) ([]proto.Message, error) {
	if !changed {
		return nil, nil
	}
	quests := newQuestState(ctx, queries, commanderID)
	quests.shared = ships
	var pushes []proto.Message

	held, err := queries.ListTasks(ctx, commanderID)
	if err != nil {
		return nil, err
	}
	updated := map[uint32]uint32{}
	for _, task := range held {
		config, ok := taskConfigs[task.TaskID]
		if !ok || task.Progress >= config.TargetNum {
			continue
		}
		value := quests.questListProgress(config, task.Progress)
		if value <= task.Progress {
			continue
		}
		if err := queries.SetTaskProgress(ctx, db.SetTaskProgressParams{Progress: value, CommanderID: commanderID, TaskID: task.TaskID}); err != nil {
			return nil, err
		}
		updated[task.TaskID] = value
	}
	if len(updated) > 0 {
		push := &protobuf.SC_20002{}
		for _, id := range slices.Sorted(maps.Keys(updated)) {
			push.Info = append(push.Info, &protobuf.TASK_PROGRESS{Id: proto.Uint32(id), Progress: proto.Uint32(updated[id])})
		}
		pushes = append(pushes, push)
	}

	rows, err := queries.ListActivityTasks(ctx, commanderID)
	if err != nil {
		return nil, err
	}
	stored := map[[2]uint32]db.ListActivityTasksRow{}
	for _, row := range rows {
		stored[[2]uint32{row.ActID, row.TaskID}] = row
	}
	// those the commander runs at its own time too, as SC_20201 lists them
	activities, err := commanderTaskActivities(ctx, queries, commanderID, time.Now())
	if err != nil {
		return nil, err
	}
	activityProgress := &protobuf.SC_20202{}
	for _, activity := range activities {
		info := &protobuf.ACT_TASK_LIST{ActId: proto.Uint32(activity.id)}
		for _, task := range activity.tasks {
			config, ok := taskConfigs[task.taskID]
			row := stored[[2]uint32{activity.id, task.taskID}]
			if !ok || row.Finished || row.Progress >= config.TargetNum || islandSignWaits(activity.id) { // motor: islandsign.go
				continue
			}
			value := quests.questListProgress(config, row.Progress)
			if value <= row.Progress {
				continue
			}
			if err := queries.SetActivityTaskProgress(ctx, db.SetActivityTaskProgressParams{CommanderID: commanderID, ActID: activity.id, TaskID: task.taskID, Progress: value}); err != nil {
				return nil, err
			}
			info.Tasks = append(info.Tasks, &protobuf.ACT_TASK{Id: proto.Uint32(task.taskID), Progress: proto.Uint32(value)})
		}
		if len(info.Tasks) > 0 {
			activityProgress.Info = append(activityProgress.Info, info)
		}
	}
	if len(activityProgress.Info) > 0 {
		pushes = append(pushes, activityProgress)
	}
	return pushes, nil
}
