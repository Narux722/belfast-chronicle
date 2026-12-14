package game

// The day a task list page shows (activity type 18, ACTIVITY_TYPE_TASK_LIST:
// the skin pages that hand out a few tasks a day, such as Night Princess's
// Festive Feast). The page shows the tasks of day data3 (SkinTemplatePage:
// nday = activity.data3), and the client asks for the next day (cmd 1,
// updateActivityTaskStatus) only when getActivityTask, walking from data3 to
// today, meets a task of a later day that it doesn't have yet. data3 only
// moved with that cmd 1 (openTaskListDays). When the tasks of several days
// are handed out at once (every day already open the first time the page
// asks, as when its window started days before), the client has them all
// and never asks again: data3 stayed on the day whose tasks were just
// claimed, and the page showed them claimed while the next days' were out
// of sight.
//
// Here data3 is the first open day, from the stored one on, whose tasks are
// handed out and not all claimed: it is worked out at login (SC_11200) and
// after each claim, which also tells the client (SC_11201). A day whose tasks
// are not handed out yet is left to the client's cmd 1 (the page can't show
// a task it doesn't have: SkinTemplatePage:UpdateTask asserts it). The lists
// the commander runs at their own time (the Mini-Event Gallery's, such as
// Yamashiro's) move the same way, though their activity_template time is
// "stop".

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// taskListsOf are the task list activities each task is in, in id order
// (the order of their updates after a claim).
var taskListsOf = sync.OnceValue(func() map[uint32][]uint32 {
	lists := map[uint32][]uint32{}
	for id, config := range activityConfigs {
		if config.Type != activityTypeTaskList {
			continue
		}
		for _, day := range taskListDays(config) {
			for _, task := range day {
				lists[task] = append(lists[task], id)
			}
		}
	}
	for _, ids := range lists {
		slices.Sort(ids)
	}
	return lists
})

// taskListShownDay is the day a task list shows: from data3 on, the first
// open day with its tasks handed out and one of them not claimed (or the
// last one handed out, when they are all claimed).
func taskListShownDay(ctx context.Context, queries *db.Queries, commanderID uint32, config activityConfig, state db.CommanderActivity, now time.Time) (uint32, error) {
	days := taskListDays(config)
	open := len(days)
	if state.Data1 != 0 {
		start := startOfDay(time.Unix(int64(state.Data1), 0))
		open = min(open, int(startOfDay(now).Sub(start).Hours()/24)+1)
	}
	shown := state.Data3
	for i := max(int(state.Data3), 1) - 1; i < open; i++ {
		given, claimed := true, true
		for _, id := range days[i] {
			task, err := queries.GetTask(ctx, db.GetTaskParams{CommanderID: commanderID, TaskID: id})
			if errors.Is(err, sql.ErrNoRows) {
				given = false
				continue
			}
			if err != nil {
				return 0, err
			}
			if task.SubmitTime == 0 {
				claimed = false
			}
		}
		if !given {
			break
		}
		shown = uint32(i + 1)
		if !claimed {
			break
		}
	}
	return shown, nil
}

// taskListTaskClaimed moves the task lists of a claimed task to the day
// they show now and tells the client.
func (tx *Tx) taskListTaskClaimed(taskID uint32, now time.Time) error {
	var own map[uint32]uint32
	for _, id := range taskListsOf()[taskID] {
		config, open := openActivity(id, now)
		stop := uint32(0)
		if open && !config.Time.End.IsZero() {
			stop = uint32(config.Time.End.Unix())
		}
		if !open {
			if own == nil {
				var err error
				if own, err = commanderActivities(tx.ctx, tx.Queries, tx.commanderID, now); err != nil {
					return err
				}
			}
			if stop, open = own[id]; !open {
				continue
			}
		}
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		day, err := taskListShownDay(tx.ctx, tx.Queries, tx.commanderID, config, state, now)
		if err != nil {
			return err
		}
		if day == state.Data3 {
			continue
		}
		state.Data3 = day
		if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
			return err
		}
		tx.pushAfterReply(&protobuf.SC_11201{ActivityInfo: activityInfo(config, state, stop, nil)})
	}
	return nil
}
