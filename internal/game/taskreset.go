package game

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/logger" // motor: dayPart
	"github.com/ggmolly/belfast/internal/protobuf"
)

// weekReset is what a new week changed in the commander's tasks.
type weekReset struct {
	removed []uint32           // bonus tasks the client had (SC_20004)
	added   *protobuf.SC_20003 // the week's bonus tasks, nil when none
}

// resetWeekIfDue starts the commander's tasks over when a week started
// (Monday 00:00 server time, periodStart) since they were handed out: the
// weekly missions from the first step of each chain open at the
// commander's level, no points and no reward phase claimed, and a new draw
// of TYPE_NEW_WEEKLY bonus tasks (claimed ones included, so any can be
// drawn again). A commander whose week isn't known yet (before migration
// 0061, a new commander) is taken to be in the current one. It returns nil
// when nothing was reset.
func (game *Game) resetWeekIfDue(ctx context.Context, commanderID uint32, now time.Time) (*weekReset, error) {
	week := uint32(periodStart(now, week).Unix())
	var reset *weekReset
	err := game.DB.InTx(ctx, func(queries *db.Queries) error {
		start, err := queries.GetWeeklyWeekStart(ctx, commanderID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if start >= week {
			return nil
		}
		if start == 0 {
			return queries.SetWeeklyWeekStart(ctx, db.SetWeeklyWeekStartParams{CommanderID: commanderID, WeekStart: week})
		}
		commander, err := queries.GetCommander(ctx, commanderID)
		if err != nil {
			return err
		}
		reset = &weekReset{}
		if err := queries.DeleteWeeklyTasks(ctx, commanderID); err != nil {
			return err
		}
		if _, err := unlockWeeklyTasks(ctx, queries, commanderID, commander.Level); err != nil {
			return err
		}
		if err := queries.ClearVirtualItem(ctx, db.ClearVirtualItemParams{CommanderID: commanderID, ItemID: VirtualItemWeeklyPt}); err != nil {
			return err
		}
		if err := queries.ResetWeekly(ctx, db.ResetWeeklyParams{WeekStart: week, CommanderID: commanderID}); err != nil {
			return err
		}

		running, err := queries.ListTasks(ctx, commanderID)
		if err != nil {
			return err
		}
		for _, task := range running {
			if taskConfigs[task.TaskID].Type == taskTypeNewWeekly {
				reset.removed = append(reset.removed, task.TaskID)
			}
		}
		var bonus []uint32
		for id, config := range taskConfigs {
			if config.Type == taskTypeNewWeekly {
				bonus = append(bonus, id)
			}
		}
		slices.Sort(bonus)
		if err := queries.DeleteTasks(ctx, db.DeleteTasksParams{CommanderID: commanderID, TaskIds: bonus}); err != nil {
			return err
		}
		reset.added, err = acceptTasks(ctx, queries, commanderID, weeklyBonusDraw(commander.Level), uint32(now.Unix()))
		return err
	})
	return reset, err
}

// dayWatch pushes the day changes to a client while it plays.
type dayWatch struct {
	mu     sync.Mutex
	timer  *time.Timer
	closed bool
}

// dayWatches are the clients whose day changes are watched, by client.
var dayWatches sync.Map

// watchDays pushes newDay to the client at every midnight, server time,
// until its connection closes. A client already watched (CS_11001 sent
// again on a reconnect) is left as it is.
func (game *Game) watchDays(client *connection.Client) {
	watch := &dayWatch{}
	if _, known := dayWatches.LoadOrStore(client, watch); known {
		return
	}
	// motor: the day's change once, the dailies renewed (dailyreset.go)
	game.scheduleDay(client, watch, time.Now())
	client.OnClose(func() {
		dayWatches.Delete(client)
		watch.mu.Lock()
		defer watch.mu.Unlock()
		watch.closed = true
		watch.timer.Stop()
	})
}

// motor: the day's change once, the dailies renewed (dailyreset.go)
// scheduleDay pushes the first midnight after from. local: the next one is
// counted from the midnight just pushed, not from the clock: the timer can
// fire a little before midnight, and nextDay(now) was then that same
// midnight, pushed twice (SC_20015 twice, seen 2026-11-30).
func (game *Game) scheduleDay(client *connection.Client, watch *dayWatch, from time.Time) {
	day := nextDay(from)
	watch.mu.Lock()
	defer watch.mu.Unlock()
	if watch.closed {
		return
	}
	watch.timer = time.AfterFunc(time.Until(day), func() {
		err := client.Run(func(client *connection.Client) error { return game.newDay(client, day) })
		if err == nil {
			// motor: the day's change once, the dailies renewed (dailyreset.go)
			game.scheduleDay(client, watch, day)
		}
	})
}

// newDay is what the server pushes at midnight to a client playing:
//   - on Mondays, the tasks resetWeekIfDue started over: the bonus tasks
//     dropped (SC_20004) and drawn (SC_20003), then the weekly missions
//     whole (SC_20101: TaskProxy inits them again and sends WEEK_TASK_RESET,
//     the one way to also start the reward bar over, which SC_20105's
//     points alone don't);
//   - the tasks a running task activity got since yesterday (SC_20203: the
//     cruise pass opens a battlepass_task_group each week), only for the
//     activities the client has (TotalTaskProxy reads
//     ActivityProxy:getActivityById(act_id)): the ones of before and, motor:,
//     the ones that open today, told right before (dayactivities.go);
//   - then SC_20015: the server's day changed, ProxyRegister runs its
//     DayCall right away (TaskProxy accepts the activity tasks again,
//     TotalTaskProxy drops the ended ones) instead of after 30 seconds.
//
// Never captured: built from the Lua alone.
func (game *Game) newDay(client *connection.Client, day time.Time) error {
	ctx := context.Background()
	reset, err := game.resetWeekIfDue(ctx, client.CommanderID, day)
	if err != nil {
		return err
	}
	if reset != nil {
		if len(reset.removed) > 0 {
			if err := client.Push(&protobuf.SC_20004{IdList: reset.removed}); err != nil {
				return err
			}
		}
		if reset.added != nil {
			if err := client.Push(reset.added); err != nil {
				return err
			}
		}
		weekly, err := game.weeklyInfo(ctx, game.DB.Queries, client.CommanderID)
		if err != nil {
			return err
		}
		if err := client.Push(&protobuf.SC_20101{Info: weekly}); err != nil {
			return err
		}
	}
	// motor: the chapters' wins of the day back to 0, as the client does at its
	// DayCall (ChapterProxy timeCall; the day's bonus counts them)
	if err := game.DB.ResetTodayDefeatCounts(ctx, client.CommanderID); err != nil {
		return err
	}
	// motor: the day's change once, the dailies renewed (dailyreset.go)
	// motor: the daily missions handed out again (dailyreset.go)
	var daily *dailyRenewal
	if err := game.DB.InTx(ctx, func(queries *db.Queries) (err error) {
		daily, err = renewDailiesForDay(ctx, queries, client.CommanderID, day)
		return err
	}); err != nil {
		return err
	}
	if err := daily.push(client, false); err != nil {
		return err
	}
	// motor: the events' daily and weekly missions started over (eventdailies.go)
	var events *eventDailyRenewal
	if err := game.DB.InTx(ctx, func(queries *db.Queries) (err error) {
		events, err = renewEventDailies(ctx, queries, client.CommanderID, day)
		return err
	}); err != nil {
		return err
	}
	if events != nil {
		if err := client.Push(events.removed); err != nil {
			return err
		}
		if err := client.Push(events.added); err != nil {
			return err
		}
	}
	// motor: the activities that open today, before what hangs from them (dayactivities.go)
	var opened map[uint32]bool
	dayPart(client.CommanderID, "the activities that opened", func() (err error) {
		opened, err = game.activitiesNewDay(ctx, client, day)
		return err
	})
	if added := newActivityTasks(day, opened); len(added.Info) > 0 { // motor: idem
		if err := client.Push(added); err != nil {
			return err
		}
	}
	// motor: what else the day brings, each on its own: one that fails is told in the
	// log and the rest goes on, with the day's change behind. The connection isn't cut
	// for it, as it is for the missions above, which the next login starts over.
	for _, part := range []struct {
		name string
		run  func() error
	}{
		{"the Private Quarters' energy", func() error { return game.apartmentNewDay(ctx, client) }},      // apartment.go
		{"the Arcade's week or month", func() error { return game.gameRoomNewDay(ctx, client, day) }},    // gameroom.go
		{"the Trade License's package", func() error { return game.monthCardNewDay(ctx, client, day) }},  // monthcard.go
		{"the cruise season that ended", func() error { return game.cruiseNewDay(ctx, client, day) }},    // passseason.go
		{"the Exercises' season", func() error { return game.pushExerciseSeason(ctx, client, day) }},     // exerciseseason.go
		{"the counts of an event's day", func() error { return game.dayCountsNewDay(ctx, client, day) }}, // moondice.go
		{"the island draws that ended", func() error { // island_draw.go
			return game.tx(ctx, client, func(tx *Tx) error { return tx.settleIslandDraws(day) })
		}},
	} {
		dayPart(client.CommanderID, part.name, part.run)
	}
	game.online.toldDay(client) // motor: for its next connection (reconnect.go)
	return client.Push(&protobuf.SC_20015{Time: proto.Uint32(uint32(day.Unix()))})
}

// motor: dayPart runs a part of the new day, and says in the log if it failed.
func dayPart(commander uint32, name string, run func() error) {
	if err := run(); err != nil {
		logger.WithFields("NewDay", logger.FieldValue("commander", commander)).Warn(name + " not brought up to date until the next login: " + err.Error())
	}
}

// newActivityTasks are the tasks the task activities running both before
// day and after it got at day, with no progress yet. A cruise week opens a
// second past midnight (GetServerOverWeek is a ceiling).
// motor: and all the ones of the activities opened today (dayactivities.go).
func newActivityTasks(day time.Time, opened map[uint32]bool) *protobuf.SC_20203 {
	before := map[uint32][]uint32{}
	for _, activity := range openTaskActivities(day.Add(-time.Second)) {
		for _, task := range activity.tasks {
			before[activity.id] = append(before[activity.id], task.taskID)
		}
	}
	added := &protobuf.SC_20203{}
	for _, activity := range openTaskActivities(day.Add(time.Second)) {
		had, ok := before[activity.id]
		if !ok && !opened[activity.id] { // motor: idem
			continue
		}
		info := &protobuf.ACT_TASK_LIST{ActId: proto.Uint32(activity.id)}
		for _, task := range activity.tasks {
			if !slices.Contains(had, task.taskID) {
				info.Tasks = append(info.Tasks, &protobuf.ACT_TASK{Id: proto.Uint32(task.taskID), Progress: proto.Uint32(0)})
			}
		}
		if len(info.Tasks) > 0 {
			added.Info = append(added.Info, info)
		}
	}
	return added
}
