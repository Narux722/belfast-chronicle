//go:build !core

package game

// Finished event pages leave the Events panel (local, 2026-12-06: pages
// done don't take room in the event panel). The client lists a page until it ends
// (ActivityProxy:getPanelActivities: not isEnd()); a rotation keeps its
// events open for a year, so pages done long ago stayed in the list. A page
// whose rewards are all claimed is sent ended (stop_time a second ago) and
// the client leaves it out, as it does an official page after its window.
// Only the pages that are nothing but rewards, by type:
//   - 3, the 7-day logins: every day signed (data1, the days claimed);
//   - 18, the task lists: every day's tasks claimed (tasklistday.go);
//   - 86, the task pools (skin magazines and guides): every task claimed.
// Maps, plazas, minigames, PT pages and exchanges stay listed (the maps and
// plazas are entered from the Events bar too). The server itself keeps the
// activities open.
//
// An activity without a page of its own stays open too: it takes no room, and
// the page that uses it reads it until its own end (4639, the New Year's Eve
// dinner, asks for its dishes, the task pool 4638, whose last one is cooked
// before the page's missions are over).
//
// A mini-event replayed from the gallery (activity_task_permanent) is never
// hidden: once its tasks are done its page asks the player to confirm and go
// back to the gallery (ActivityMainScene permanentFinshMask, CS_11208), and
// only then does the game count it as over and take it off the panel. Hidden
// before that, the gallery kept it as the one being played and refused to
// start another ("activity_permanent_tips3").
//
// data/<region>/server/finished_pages.json:
//
//	{"enabled": true, "types": [3, 18, 86]}

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

type finishedPagesRules struct {
	Enabled bool     `json:"enabled"`
	Types   []uint32 `json:"types"`
}

// finishedPagesLayer are the page types hidden once finished, none when off.
var finishedPagesLayer = sync.OnceValue(func() []uint32 {
	raw, err := gamedata.ServerFile("finished_pages.json")
	if err != nil || raw == nil {
		return nil
	}
	var config finishedPagesRules
	if err := gamedata.DecodeStrict(raw, &config); err != nil {
		logger.WithFields("FinishedPages").Warn(fmt.Sprintf("finished_pages.json: %v (every page stays listed)", err))
		return nil
	}
	logger.WithFields("FinishedPages").Info(fmt.Sprintf("finished event pages leave the Events panel: %v (types %v)", config.Enabled, config.Types))
	if !config.Enabled {
		return nil
	}
	return config.Types
})

// pageEndedAgo is how long ago a finished page is said to have ended. The
// client compares it with its own clock, seconds behind the server's: an end of
// a second ago hadn't come yet, so ActivityMainScene:updateActivity listed the
// page again with each notice.
const pageEndedAgo = time.Minute

// localFinishedPage is the stop time to send for an activity: pageEndedAgo
// when it is a finished page of a hidden type, stopTime otherwise.
func localFinishedPage(ctx context.Context, queries *db.Queries, commanderID uint32, config activityConfig, state db.CommanderActivity, stopTime uint32, now time.Time) (uint32, error) {
	if !slices.Contains(finishedPagesLayer(), config.Type) || permanentType(config.ID) != 0 || !listedPages()[config.ID] {
		return stopTime, nil
	}
	var done bool
	var err error
	switch config.Type {
	case activityType7DaysLogin:
		days := loginDays(config)
		done = len(days) > 0 && int(state.Data1) >= len(days)
	case activityTypeTaskList:
		var ids []uint32
		for _, day := range taskListDays(config) {
			ids = append(ids, day...)
		}
		done, err = allTasksClaimed(ctx, queries, commanderID, ids)
	case activityTypeTaskPool:
		done, err = allTasksClaimed(ctx, queries, commanderID, gamedata.IDs(config.ConfigData))
	}
	if err != nil || !done {
		return stopTime, err
	}
	return uint32(now.Add(-pageEndedAgo).Unix()), nil
}

// listedPages are the activities the client lists with a page of their own
// (Activity:isShow and page_info).
var listedPages = sync.OnceValue(func() map[uint32]bool {
	rows, err := gamedata.Table[struct {
		IsShow   uint32          `json:"is_show"`
		PageInfo json.RawMessage `json:"page_info"`
	}]("activity_template")
	if err != nil {
		logger.WithFields("FinishedPages").Warn(fmt.Sprintf("activity_template: %v (every page stays listed)", err))
		return nil
	}
	listed := map[uint32]bool{}
	for id, row := range rows {
		var page struct {
			ClassName string `json:"class_name"`
		}
		if row.IsShow > 0 && json.Unmarshal(row.PageInfo, &page) == nil && page.ClassName != "" {
			listed[id] = true
		}
	}
	return listed
})

// allTasksClaimed is whether every one of ids is claimed (none when ids is
// empty).
func allTasksClaimed(ctx context.Context, queries *db.Queries, commanderID uint32, ids []uint32) (bool, error) {
	if len(ids) == 0 {
		return false, nil
	}
	for _, id := range ids {
		task, err := queries.GetTask(ctx, db.GetTaskParams{CommanderID: commanderID, TaskID: id})
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if task.SubmitTime == 0 {
			return false, nil
		}
	}
	return true, nil
}

// finishedPagesOf are the task lists (18) and task pools (86) each task is
// in, in id order (the order of their updates after a claim).
var finishedPagesOf = sync.OnceValue(func() map[uint32][]uint32 {
	pages := map[uint32][]uint32{}
	for id, config := range activityConfigs {
		var tasks []uint32
		switch config.Type {
		case activityTypeTaskList:
			for _, day := range taskListDays(config) {
				tasks = append(tasks, day...)
			}
		case activityTypeTaskPool:
			tasks = gamedata.IDs(config.ConfigData)
		}
		for _, task := range tasks {
			pages[task] = append(pages[task], id)
		}
	}
	for _, ids := range pages {
		slices.Sort(ids)
	}
	return pages
})

// localPageFinishedNow tells the client, right after the claim of taskID,
// that the pages of a hidden type it finished ended (SC_11201, stop_time a
// second ago): they leave the Events panel and the event hubs the next time
// those open, without waiting for the next login (before, the
// page finished from the Events panel stayed in the rerun hub). The page on
// screen ignores an ended update (ActivityMainScene:updateActivity) and stays
// as it is until the player leaves it. What it does with it, pagesOver.
func (tx *Tx) localPageFinishedNow(taskID uint32, now time.Time) error {
	types := finishedPagesLayer()
	if len(types) == 0 {
		return nil
	}
	for _, id := range finishedPagesOf()[taskID] {
		config, open := openActivity(id, now)
		if !open || !slices.Contains(types, config.Type) {
			continue
		}
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		if config.Type == activityTypeTaskList {
			if state.Data3, err = taskListShownDay(tx.ctx, tx.Queries, tx.commanderID, config, state, now); err != nil {
				return err
			}
		}
		stop, err := localFinishedPage(tx.ctx, tx.Queries, tx.commanderID, config, state, 0, now)
		if err != nil {
			return err
		}
		if stop != 0 {
			if err := tx.tellActivity(config, state, now); err != nil { // its end, by localFinishedPage
				return err
			}
			pagesOver.add(tx.commanderID, id, now)
		}
	}
	return nil
}

// localPageSignedNow is localPageFinishedNow for the last day of a 7-day
// login. Its end isn't told with the reply: the client would write the page
// over it for sure (pagesOver).
func (tx *Tx) localPageSignedNow(config activityConfig, state db.CommanderActivity, now time.Time) error {
	stop, err := localFinishedPage(tx.ctx, tx.Queries, tx.commanderID, config, state, 0, now)
	if err != nil || stop == 0 {
		return err
	}
	pagesOver.add(tx.commanderID, config.ID, now)
	return nil
}

// pagesOver are the pages a commander finished a moment ago, whose end is told
// again for a while: the client writes the page back as it had it, still open,
// when the window with the last prize closes, and the end told with the claim
// was lost until the next login. The task pools' pages do it to count the
// claims (SkinMagazineTemplatePage:OnUpdateFlush, VotingResulitAwardPage:
// OnDataSetting and the others of type 86), the logins' because the command
// keeps the activity it had when it asked (ActivityOperationCommand:
// performance). Each does it once, and no message says when.
var pagesOver finishedPagesTold

type finishedPagesTold struct {
	mu    sync.Mutex
	until map[[2]uint32]time.Time // by commander and activity
}

const (
	pageEndEvery = 10 * time.Second // how often the end is told again
	pageEndFor   = 3 * time.Minute  // and for how long after the claim
)

func (told *finishedPagesTold) add(commanderID, activityID uint32, now time.Time) {
	told.mu.Lock()
	defer told.mu.Unlock()
	if told.until == nil {
		told.until = map[[2]uint32]time.Time{}
	}
	told.until[[2]uint32{commanderID, activityID}] = now.Add(pageEndFor)
}

// due are the pages to tell again at now, in order; the ones whose time is
// over are forgotten.
func (told *finishedPagesTold) due(now time.Time) [][2]uint32 {
	told.mu.Lock()
	defer told.mu.Unlock()
	maps.DeleteFunc(told.until, func(_ [2]uint32, until time.Time) bool { return now.After(until) })
	return slices.SortedFunc(maps.Keys(told.until), func(a, b [2]uint32) int { return slices.Compare(a[:], b[:]) })
}

// finishedPagesLoop tells the end of the pages just finished again, between
// two packets of their commanders.
func (game *Game) finishedPagesLoop() {
	if len(finishedPagesLayer()) == 0 {
		return
	}
	for now := range time.Tick(pageEndEvery) {
		for _, page := range pagesOver.due(now) {
			client := game.onlineClient(page[0])
			if client == nil {
				continue // the login tells it
			}
			// it fails for a client that is gone
			_ = client.Run(func(client *connection.Client) error { return game.tellPageOver(client, page[1], time.Now()) })
		}
	}
}

// tellPageOver tells the client that a page ended, if it is finished: the
// claim that finished it may not have gone through.
func (game *Game) tellPageOver(client *connection.Client, activityID uint32, now time.Time) error {
	ctx := context.Background()
	config, open, err := game.commanderActivity(ctx, client.CommanderID, activityID, now)
	if err != nil || !open {
		return err
	}
	state, err := activityState(ctx, game.DB.Queries, client.CommanderID, config)
	if err != nil {
		return err
	}
	stop, err := localFinishedPage(ctx, game.DB.Queries, client.CommanderID, config, state, 0, now)
	if err != nil || stop == 0 {
		return err
	}
	return game.pushActivity(ctx, client, config, state, now)
}

// The layer comes in through the engine's extension points.
func init() {
	pageStopTimeExt = localFinishedPage
	pageTaskClaimedExt = (*Tx).localPageFinishedNow
	pageSignedExt = (*Tx).localPageSignedNow
}
