package game

// Random daily missions (local, 2026-11-29):
// an activity of type 110 (ACTIVITY_TYPE_RANDOM_DAILY_TASK, r04's 50344).
// Once a server day the client asks for them (MainRequestActDataSequence
// RequestRandomDailyTask, ActivityProxy's day reset: CS_11202 cmd 1 when
// data1 isn't today) and, on result 0, sets data1 to now
// (ActivityRandomDailyTaskCommand). The missions are the official server's
// draw; no table gives the count: one a day, as the wiki EN says (A Dance
// for Amahara Above: "One of the following random tasks are given daily",
// débil), and the local layer can hand out more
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
	"encoding/json"
	"sync"

	"github.com/ggmolly/belfast/internal/gamedata"
)

const (
	activityTypeRandomDailyTask = 110
	activityTypeURExchange      = 115
	// urExchangeRandomDaily is UrExchangeTemplatePage.RANDOM_DAILY, the
	// kind of the taskConfig row listing the random daily pool
	urExchangeRandomDaily = 3
)

// randomDailyPerDay is how many random missions a day gives: one (wiki EN,
// A Dance for Amahara Above, débil).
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

