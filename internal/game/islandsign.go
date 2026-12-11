package game

// The island's sign-in page (motor, 2026-12-07):
// activity_const.ISLAND_SIGN_ID (7503, "Get Ready for Island Planner", an
// ACTIVITY_TYPE_TASK_RYZA list of seven "进入岛屿开发区" tasks, sub type 350,
// target 1). IslandSignPage takes the tasks that are NOT done yet
// (getTaskStatus 0: progress below the target) as the ones to collect: its
// ENTER ISLAND button shows the port's live area (MainLiveAreaPage) and then
// submits them all (ON_ACTIVITY_TASK_LIST_SUBMIT, CS_20205); its red dots and
// "tip" marks are those tasks, and a task done but not submitted shows
// neither collected nor collectable. The submit is the sign-in, so:
//   - the island entries (350) don't move these tasks on: counted, they went
//     to 2/1 and the page never submitted them (pending for good);
//   - the client is told 0 for each one not collected, whatever was counted;
//   - a submit collects them below their target.
//
// The page is a seven-day sign-in: one task a day (deduced; no source gives
// the official server's pace). The server lists the collected tasks and, when
// none was collected this server day, the next one, so the page collects that
// one; a task not listed can't be collected.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
)

// The sign-in activity's key-value list 1, key 1: the server day of the
// last sign-in.
const (
	islandSignList   = 1
	islandSignDayKey = 1
)

// islandSignTasks are the sign-in's tasks the commander sees at now: the
// collected ones and, unless one was collected today, the next.
func islandSignTasks(ctx context.Context, queries *db.Queries, commanderID uint32, tasks []activityTask, now time.Time) ([]activityTask, error) {
	kv, err := queries.ActivityKeyList(ctx, commanderID, islandSignActivity(), islandSignList)
	if err != nil {
		return nil, err
	}
	next := kv[islandSignDayKey] < serverDayNumber(now)
	listed := make([]activityTask, 0, len(tasks))
	for _, task := range tasks {
		if task.finished {
			listed = append(listed, task)
		} else if next {
			listed = append(listed, task)
			next = false
		}
	}
	return listed, nil
}

// islandSigned records today's sign-in.
func (tx *Tx) islandSigned(now time.Time) error {
	return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, islandSignActivity(), islandSignList, islandSignDayKey, serverDayNumber(now))
}

// islandSignActivity is activity_const.ISLAND_SIGN_ID's act_id.
var islandSignActivity = sync.OnceValue(func() uint32 {
	raw, err := os.ReadFile(filepath.Join(gamedata.RegionDir(), "ShareCfg", "activity_const.json"))
	if err == nil {
		var rows map[string]struct {
			ActID uint32 `json:"act_id"`
		}
		if json.Unmarshal(raw, &rows) == nil && rows["ISLAND_SIGN_ID"].ActID != 0 {
			return rows["ISLAND_SIGN_ID"].ActID
		}
	}
	return 7503
})

// islandSignWaits tells whether actID's tasks wait for the page's submit
// (they don't count and show 0 until collected).
func islandSignWaits(actID uint32) bool {
	return actID != 0 && actID == islandSignActivity()
}

// islandSignProgress is the progress the client is told for a task of actID
// not collected yet.
func islandSignProgress(actID, progress uint32) uint32 {
	if islandSignWaits(actID) {
		return 0
	}
	return progress
}
