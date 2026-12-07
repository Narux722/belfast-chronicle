package game

// Event daily and weekly missions (local, 2026-11-30, daily_tasks.json
// event_dailies): the tasks of an event's task page (TaskProxy activity
// tasks) of type 36 (Task.TYPE_ACTIVITY_ROUTINE, "daily") start over every
// server day and those of type 46 (weekly) every Monday, as in the official
// game. Belfast kept a claimed one claimed for good, so an event's daily PT
// and tickets (r04: 11 missions, about 2,850 PT a day) came once.
//
// A task starts over by losing its row (progress and claim): the client is
// told with SC_20204 (TaskProxy:removeActData drops it, claimed or not) and
// SC_20203 (addActData, progress 0). The day each task activity last
// started over is kept per commander in commander_activity_key_values, under
// a synthetic activity (eventDailyStore) the client never lists.

import (
	"context"
	"fmt"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

const (
	eventDailyStore      = 990000002 // synthetic activity: list key = task activity, item 1 day, item 2 week
	taskTypeEventDaily   = 36
	taskTypeEventWeekly  = 46
	eventDailyItemDay    = 1
	eventDailyItemWeek   = 2
	secondsPerDayEventDT = 86400
)

// eventDailyRenewal is what renewEventDailies changed, as the client hears it.
type eventDailyRenewal struct {
	removed *protobuf.SC_20204
	added   *protobuf.SC_20203
	count   int
}

// renewEventDailies starts over the open task activities' daily tasks of an
// earlier server day than now's and weekly tasks of an earlier week (login,
// newDay).
func renewEventDailies(ctx context.Context, queries *db.Queries, commanderID uint32, now time.Time) (*eventDailyRenewal, error) {
	local := now.In(gamedata.Zone())
	dayStart := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, gamedata.Zone())
	weekStart := dayStart.AddDate(0, 0, -((int(dayStart.Weekday()) + 6) % 7))
	day, week := uint32(dayStart.Unix()/secondsPerDayEventDT), uint32(weekStart.Unix()/secondsPerDayEventDT)

	rows, err := queries.ListActivityTasks(ctx, commanderID)
	if err != nil {
		return nil, err
	}
	held := map[[2]uint32]bool{}
	for _, row := range rows {
		held[[2]uint32{row.ActID, row.TaskID}] = true
	}
	renewal := &eventDailyRenewal{removed: &protobuf.SC_20204{}, added: &protobuf.SC_20203{}}
	for _, activity := range openTaskActivities(now) {
		last, err := queries.ActivityKeyList(ctx, commanderID, eventDailyStore, activity.id)
		if err != nil {
			return nil, err
		}
		newDay, newWeek := last[eventDailyItemDay] < day, last[eventDailyItemWeek] < week
		if !newDay && !newWeek {
			continue
		}
		removed := &protobuf.ACT_TASK_LIST{ActId: proto.Uint32(activity.id)}
		added := &protobuf.ACT_TASK_LIST{ActId: proto.Uint32(activity.id)}
		for _, task := range activity.tasks {
			config, ok := taskConfigs[task.taskID]
			if !ok || !held[[2]uint32{activity.id, task.taskID}] {
				continue
			}
			if !(config.Type == taskTypeEventDaily && newDay) && !(config.Type == taskTypeEventWeekly && newWeek) {
				continue
			}
			if err := queries.AdminActivityDeleteTask(ctx, db.AdminActivityDeleteTaskParams{CommanderID: commanderID, ActID: activity.id, TaskID: task.taskID}); err != nil {
				return nil, err
			}
			removed.Tasks = append(removed.Tasks, &protobuf.ACT_TASK{Id: proto.Uint32(task.taskID)})
			added.Tasks = append(added.Tasks, &protobuf.ACT_TASK{Id: proto.Uint32(task.taskID), Progress: proto.Uint32(0)})
		}
		if newDay {
			if err := queries.SetActivityKeyValue(ctx, commanderID, eventDailyStore, activity.id, eventDailyItemDay, day); err != nil {
				return nil, err
			}
		}
		if newWeek {
			if err := queries.SetActivityKeyValue(ctx, commanderID, eventDailyStore, activity.id, eventDailyItemWeek, week); err != nil {
				return nil, err
			}
		}
		if len(removed.Tasks) > 0 {
			renewal.removed.Info = append(renewal.removed.Info, removed)
			renewal.added.Info = append(renewal.added.Info, added)
			renewal.count += len(removed.Tasks)
		}
	}
	if renewal.count == 0 {
		return nil, nil
	}
	logger.WithFields("DailyTasks", logger.FieldValue("commander", commanderID)).Info(fmt.Sprintf("new day: %d event missions started over", renewal.count))
	return renewal, nil
}
