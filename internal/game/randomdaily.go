package game

// Random daily missions (local, 2026-11-29):
// an activity of type 110 (ACTIVITY_TYPE_RANDOM_DAILY_TASK, r04's 50344).
// Once a server day the client asks for them (MainRequestActDataSequence
// RequestRandomDailyTask, ActivityProxy's day reset: CS_11202 cmd 1 when
// data1 isn't today) and, on result 0, sets data1 to now
// (ActivityRandomDailyTaskCommand). The missions are the official server's
// draw; no table gives the count: one a day, as the wiki EN says (A Dance
// for Amahara Above: "One of the following random tasks are given daily",
// weak), and the local layer can hand out more.
// They are TaskProxy tasks (type 6, not an
// SC_20201 list: TotalTaskProxy has no type 110), which the UR exchange page
// counts in its "Daily Random Missions" row.
//
//   - the pool: the UR exchange page (type 115) of the same event lists it,
//     config_client taskConfig's row of kind 3 (UrExchangeTemplatePage
//     RANDOM_DAILY; r04: 50337's [24943 ... 24957]). Its page is the one with
//     the same mark (the event's date) and the nearest id. Read from the
//     table even when that page isn't open (r04 leaves 50337 out: no prefab);
//   - each new day: the pool's missions the commander has (yesterday's,
//     claimed or not) are taken out (SC_20004) and the day's new ones, drawn
//     at random, handed out (SC_20003).

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	activityTypeRandomDailyTask = 110
	activityTypeURExchange      = 115
	// urExchangeRandomDaily is UrExchangeTemplatePage.RANDOM_DAILY, the
	// kind of the taskConfig row listing the random daily pool
	urExchangeRandomDaily = 3
)

// randomDailyPerDay is how many random missions a day gives: one (wiki EN,
// A Dance for Amahara Above, weak).
const randomDailyPerDay = 1

// randomDailyPools are the type 110 activities' pools, by activity id.
var randomDailyPools = sync.OnceValue(func() map[uint32][]uint32 {
	rows, err := gamedata.Table[struct {
		Type         uint32          `json:"type"`
		Mark         uint32          `json:"mark"`
		ConfigClient json.RawMessage `json:"config_client"`
	}]("activity_template")
	pools := map[uint32][]uint32{}
	if err != nil {
		return pools
	}
	type exchange struct {
		id, mark uint32
		pool     []uint32
	}
	var exchanges []exchange
	for id, row := range rows {
		if row.Type != activityTypeURExchange {
			continue
		}
		var client struct {
			TaskConfig [][]json.RawMessage `json:"taskConfig"`
		}
		if json.Unmarshal(row.ConfigClient, &client) != nil {
			continue
		}
		for _, entry := range client.TaskConfig {
			var kind uint32
			if len(entry) < 3 || json.Unmarshal(entry[0], &kind) != nil || kind != urExchangeRandomDaily {
				continue
			}
			if pool := gamedata.IDs(entry[2]); len(pool) > 0 {
				exchanges = append(exchanges, exchange{id: id, mark: row.Mark, pool: pool})
			}
		}
	}
	// in id order: of two pages as near, the one with the lower id
	slices.SortStableFunc(exchanges, func(a, b exchange) int { return int(a.id) - int(b.id) })
	for id, row := range rows {
		if row.Type != activityTypeRandomDailyTask {
			continue
		}
		best, bestDistance := -1, uint32(0)
		for i, page := range exchanges {
			if page.mark != row.Mark {
				continue
			}
			distance := max(page.id, id) - min(page.id, id)
			if best < 0 || distance < bestDistance {
				best, bestDistance = i, distance
			}
		}
		if best >= 0 {
			pools[id] = exchanges[best].pool
		}
	}
	return pools
})

// drawRandomDailies answers a type 110 activity's CS_11202 cmd 1: today's
// random missions, once a server day (asked again the same day, nothing
// changes).
// motor: the client asks for one activity only, whichever it finds by type
// (MainRequestActDataSequence:RequestRandomDailyTask), so with two events'
// random missions open the other one's were never drawn: one request draws
// those of every open one, and the others are pushed after the reply (two events of a rotation living together).
func (tx *Tx) drawRandomDailies(config activityConfig, cmd uint32, now time.Time) (string, error) {
	if cmd != 1 {
		return "", errEventPageCmd
	}
	what, err := tx.drawRandomDailiesOf(config, now)
	asked := err
	if err != nil && !errors.Is(err, errEventPageData) {
		return "", err
	}
	for _, other := range openActivities(now) {
		if other.Type != activityTypeRandomDailyTask || other.ID == config.ID {
			continue
		}
		more, err := tx.drawRandomDailiesOf(other, now)
		if errors.Is(err, errEventPageData) {
			continue
		}
		if err != nil {
			return "", err
		}
		asked = nil
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, other)
		if err != nil {
			return "", err
		}
		stop := uint32(0)
		if !other.Time.End.IsZero() {
			stop = uint32(other.Time.End.Unix())
		}
		tx.pushAfterReply(&protobuf.SC_11201{ActivityInfo: activityInfo(other, state, stop, nil)})
		what += fmt.Sprintf("; %d: %s", other.ID, more)
	}
	return what, asked
}

// drawRandomDailiesOf draws today's random missions of one activity.
func (tx *Tx) drawRandomDailiesOf(config activityConfig, now time.Time) (string, error) {
	perDay := randomDailyPerDayExt(randomDailyPerDay) // motor: an extension point (motor_ext.go)
	pool := randomDailyPools()[config.ID]
	if len(pool) == 0 {
		return "", errEventPageData
	}
	state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
	if err != nil {
		return "", err
	}
	if state.Data1 != 0 && startOfDay(time.Unix(int64(state.Data1), 0)).Equal(startOfDay(now)) {
		return "already drawn today", nil
	}
	var removed []uint32
	for _, id := range pool {
		_, err := tx.GetTask(tx.ctx, db.GetTaskParams{CommanderID: tx.commanderID, TaskID: id})
		if errors.Is(err, sql.ErrNoRows) {
			continue
		} else if err != nil {
			return "", err
		}
		if err := tx.DeleteCommanderTask(tx.ctx, db.DeleteCommanderTaskParams{CommanderID: tx.commanderID, TaskID: id}); err != nil {
			return "", err
		}
		removed = append(removed, id)
	}
	var drawn []uint32
	for _, i := range rand.Perm(len(pool))[:min(perDay, len(pool))] {
		drawn = append(drawn, pool[i])
	}
	added, err := acceptTasks(tx.ctx, tx.Queries, tx.commanderID, drawn, uint32(now.Unix()))
	if err != nil {
		return "", err
	}
	state.Data1 = uint32(now.Unix())
	if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
		return "", err
	}
	if len(removed) > 0 {
		tx.push(&protobuf.SC_20004{IdList: removed})
	}
	if added != nil {
		tx.push(added)
	}
	return fmt.Sprintf("random daily missions %v (yesterday's %v taken out)", drawn, removed), nil
}
