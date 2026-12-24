package game

// Daily missions (motor; added 2026-11-29). The Missions page's daily tab lists gameset
// daily_task_new (7201-7209: three victories, a build, restock snacks...),
// which task 4 ("Clear 1-1") hands out through its next_task. Upstream
// gave them that once and never again: newDay and resetWeekIfDue only
// start the weekly tasks over, acceptTasks skips a task the commander has
// even claimed, and taskClaim wants submit_time 0, so after the first day
// the tab showed them done or at 0 (TaskCommonPage adds the ones TaskProxy
// lacks at progress 0) and they could never be claimed again.
//
// Here they are handed out again when the server day changes, as the
// official server does: those accepted before today's 00:00 server time,
// claimed or not, at login (before SC_20001 lists the tasks) and at midnight
// for an online commander (newDay). Always (daily_tasks.json's
// daily_reset and event_dailies can't turn it off any more). The local layer
// can also hand them out once every one is claimed.
//
// The ones claimed today go in SC_20001 with their submit_time (taskList): the
// page adds at progress 0 every one TaskProxy has neither running nor finished,
// so without them a commander who logged in again saw its claimed dailies as
// new, and they could be neither done nor claimed.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TaskSubDormFood is task_data_template sub_type 61, "Restock snacks in your
// dorm" (daily 7203): nothing recorded it, so the daily set could never be
// all claimed. addDormFood (dorm.go) records it.
const TaskSubDormFood = 61

// dailyTasks are the daily missions: gameset daily_task_new (on once read);
// dayReset and eventDailies are always on; whenAllClaimed and localOn
// are for the extension points.
var dailyTasks struct {
	on, whenAllClaimed, dayReset bool
	ids                          []uint32 // gameset daily_task_new
	eventDailies                 bool
	localOn                      bool // daily_tasks.json enabled
}

// loadDailyMissions reads gameset daily_task_new, the daily missions handed
// out again each server day.
func loadDailyMissions() error {
	dailyTasks.on, dailyTasks.ids = false, nil
	dailyTasks.dayReset, dailyTasks.eventDailies = true, true
	var ids []uint32
	if err := gamedata.GamesetDescription("daily_task_new", &ids); err != nil || len(ids) == 0 {
		logger.WithFields("DailyTasks").Warn(fmt.Sprintf("gameset daily_task_new: %v (no daily missions handed out again)", err))
		return nil
	}
	dailyTasks.on, dailyTasks.ids = true, ids
	return nil
}

// dailyRenewal is what renewDailies changed: the tasks the client had
// (SC_20004) and the ones handed out again (SC_20003, nil when none).
type dailyRenewal struct {
	removed []uint32
	added   *protobuf.SC_20003
}

// renewDailies hands the daily missions the commander has out again: all of
// them when allClaimed and every one is claimed, or those accepted before
// dayStart (zero: none). A commander without them (task 4 not claimed yet)
// gets nothing.
func renewDailies(ctx context.Context, queries *db.Queries, commanderID uint32, allClaimed bool, dayStart time.Time, now time.Time) (*dailyRenewal, error) {
	if !dailyTasks.on {
		return nil, nil
	}
	var have, claimed, stale []uint32
	for _, id := range dailyTasks.ids {
		task, err := queries.GetTask(ctx, db.GetTaskParams{CommanderID: commanderID, TaskID: id})
		if errors.Is(err, sql.ErrNoRows) {
			continue
		} else if err != nil {
			return nil, err
		}
		have = append(have, id)
		if task.SubmitTime != 0 {
			claimed = append(claimed, id)
		}
		if !dayStart.IsZero() && int64(task.AcceptTime) < dayStart.Unix() {
			stale = append(stale, id)
		}
	}
	var renew []uint32
	switch {
	case allClaimed && len(have) == len(dailyTasks.ids) && len(claimed) == len(have):
		renew = have
	case !dayStart.IsZero():
		renew = stale
	}
	if len(renew) == 0 {
		return nil, nil
	}
	for _, id := range renew {
		if err := queries.DeleteCommanderTask(ctx, db.DeleteCommanderTaskParams{CommanderID: commanderID, TaskID: id}); err != nil {
			return nil, err
		}
	}
	added, err := acceptTasks(ctx, queries, commanderID, renew, uint32(now.Unix()))
	if err != nil {
		return nil, err
	}
	if allClaimed {
		// the day is the same one: from zero, and not from the clears the ones
		// just claimed were done with (taskdaycounts.go)
		for _, task := range added.GetInfo() {
			if task.GetProgress() == 0 || !countedByDay(taskConfigs[task.GetId()].SubType) {
				continue
			}
			if err := queries.SetTaskProgress(ctx, db.SetTaskProgressParams{Progress: 0, CommanderID: commanderID, TaskID: task.GetId()}); err != nil {
				return nil, err
			}
			task.Progress = proto.Uint32(0)
		}
	}
	return &dailyRenewal{removed: renew, added: added}, nil
}

// push sends the renewal to an online client: behind the reply being sent
// (afterReply, a claim's), or as pushes (newDay).
func (renewal *dailyRenewal) push(client *connection.Client, afterReply bool) error {
	if renewal == nil {
		return nil
	}
	send := client.Push
	if afterReply {
		send = client.PushAfterReply
	}
	if err := send(&protobuf.SC_20004{IdList: renewal.removed}); err != nil {
		return err
	}
	if renewal.added != nil {
		return send(renewal.added)
	}
	return nil
}

// renewDailiesForDay hands out again the daily missions accepted before
// now's server day (login, newDay).
func renewDailiesForDay(ctx context.Context, queries *db.Queries, commanderID uint32, now time.Time) (*dailyRenewal, error) {
	if !dailyTasks.on {
		return nil, nil
	}
	local := now.In(gamedata.Zone())
	dayStart := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, gamedata.Zone())
	renewal, err := renewDailies(ctx, queries, commanderID, false, dayStart, now)
	if err == nil && renewal != nil {
		logger.WithFields("DailyTasks", logger.FieldValue("commander", commanderID)).Info(fmt.Sprintf("new day: %d daily missions handed out again", len(renewal.removed)))
	}
	return renewal, err
}
