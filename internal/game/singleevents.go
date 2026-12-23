package game

// motor: the single events (activity type 112, EVENT_SINGLE): the
// story and request nodes of From Zero to Hero's map (5265; 50375 in its
// rerun).
//
// What the client fixes [client: model/vo/activityvos/singleeventactivity.lua,
// model/vo/singleevent.lua; controller/command/singleevent/
// singleeventtriggercommand.lua, singleeventrefreshcommand.lua;
// model/proxy/activityproxy.lua (CheckDailyEventRequest)]:
//   - config_data lists the events (activity_single_event): type 1 the main
//     ones, in a chain (pre_event), type 2 the daily requests;
//   - data1_list are the main events done, data2_list the day's requests and
//     data3_list the ones of them not done yet;
//   - CS_11202 cmd 1 does an event, arg1 the event: the client adds a main one
//     to data1_list, takes a request out of data3_list and shows award_list;
//     it only asks for one whose pre_event is done (CheckTrigger);
//   - CS_11202 cmd 2 asks for the day's requests, sent with an empty
//     data2_list (at login and on a new day): number are the requests, and the
//     client takes them as data2_list and data3_list both.
//
// No script of the client says how many requests a day: gameset
// boss_single_daily does, [5261, 3], the event's stages and the number [W EN:
// From Zero to Hero, "Each day 3 daily quests are available"]. Which three
// isn't told: at random. An event gives
// single_event_awards.json's (by activity and event type; From Zero to Hero's
// requests "50 Adventure EXP and 100 Royal Coins" each [W EN: From Zero to
// Hero, Daily Quests]); the main ones nothing (the
// story's rewards are the Adventurer's Guild missions', type 89).

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	activityTypeSingleEvent = 112        // ACTIVITY_TYPE_EVENT_SINGLE
	singleEventMain         = 1          // SingleEvent.EVENT_TYPE.MAIN
	singleEventDaily        = 2          // SingleEvent.EVENT_TYPE.DAILY
	singleEventRequests     = 0xB0FF7002 // the day's requests: key the event, value 1 while not done (data2_list / data3_list)
	// TASK_SUB_TYPE_SINGLE_EVENT: the events done (target_id the daily
	// requests' list, or the story's last main event): "Finish 9 daily
	// requests", "Finish the entire event story" (19864-19867 of 5261, 19885 of
	// 5269); the client doesn't work it out
	taskSubSingleEvent = 418
)

var errSingleEvent = refusal{"not an event of the activity, done already, or its previous event isn't done", resultFailed}

type singleEventRow struct {
	Type     uint32 `json:"type"`
	PreEvent uint32 `json:"pre_event"`
}

// singleEventRows is activity_single_event.
var singleEventRows = sync.OnceValue(func() map[uint32]singleEventRow {
	rows, _ := gamedata.Table[singleEventRow]("activity_single_event")
	return rows
})

// singleEventAwardRows is single_event_awards.json: activity -> event type
// -> [[type, id, count], ...] (none when the file is missing or broken).
var singleEventAwardRows = sync.OnceValue(func() map[uint32]map[uint32][][]uint32 {
	raw, err := gamedata.ServerFile("single_event_awards.json")
	if err != nil || raw == nil {
		return nil
	}
	var file struct {
		Activities map[uint32]map[uint32][][]uint32 `json:"activities"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		logger.WithFields("SingleEvents").Warn("single_event_awards.json: " + err.Error())
		return nil
	}
	return file.Activities
})

// singleEventAwards is what an event of a kind of the activity gives.
func singleEventAwards(activity, kind uint32) []*protobuf.DROPINFO {
	return configDrops(singleEventAwardRows()[activity][kind])
}

// singleEventDailyCount is how many requests a day has.
var singleEventDailyCount = sync.OnceValue(func() int {
	var setting []int // the activity of the event's stages, the number
	if err := gamedata.GamesetDescription("boss_single_daily", &setting); err != nil || len(setting) < 2 {
		logger.WithFields("SingleEvents").Warn(fmt.Sprintf("gameset boss_single_daily: %v %v (no daily requests)", setting, err))
		return 0
	}
	return setting[1]
})

// singleEventIDs are the activity's events of a kind, in config_data's order.
func singleEventIDs(config activityConfig, kind uint32) []uint32 {
	var ids, out []uint32
	_ = json.Unmarshal(config.ConfigData, &ids)
	for _, id := range ids {
		if singleEventRows()[id].Type == kind {
			out = append(out, id)
		}
	}
	return out
}

// singleEventDay is the day a list of requests is for (data3).
func singleEventDay(now time.Time) uint32 {
	return uint32(periodStart(now, day).Unix())
}

// singleEventInfo is the events as the client reads them: the day's requests
// while they are today's (none on a new day: the client then asks for them).
func singleEventInfo(state db.CommanderActivity, info *protobuf.ACTIVITYINFO, lists map[uint32][]*protobuf.KEYVALUE_P11, now time.Time) {
	info.Data2List, info.Data3List = nil, nil
	if state.Data3 != singleEventDay(now) {
		return
	}
	for _, entry := range lists[singleEventRequests] {
		info.Data2List = append(info.Data2List, entry.GetKey())
		if entry.GetValue() == 1 {
			info.Data3List = append(info.Data3List, entry.GetKey())
		}
	}
}

// singleEventOperation is the map's CS_11202.
func (game *Game) singleEventOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	now := time.Now()
	reply := &protobuf.SC_11203{Result: result(nil)}
	err := game.tx(ctx, client, func(tx *Tx) error {
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		lists, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
		if err != nil {
			return err
		}
		requests := lists[config.ID][singleEventRequests]
		today := state.Data3 == singleEventDay(now)
		switch req.GetCmd() {
		case 1: // SingleEventTriggerCommand
			id := req.GetArg1()
			row, known := singleEventRows()[id]
			var ids []uint32
			_ = json.Unmarshal(config.ConfigData, &ids)
			if !known || !slices.Contains(ids, id) {
				return errSingleEvent
			}
			switch row.Type {
			case singleEventMain:
				if slices.Contains(state.Data1List, id) || (row.PreEvent != 0 && !slices.Contains(state.Data1List, row.PreEvent)) {
					return errSingleEvent
				}
				state.Data1List = append(state.Data1List, id)
				tx.event(TaskEvent{SubType: taskSubSingleEvent, Target: id, Count: 1})
				return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
			case singleEventDaily:
				open := today && slices.ContainsFunc(requests, func(entry *protobuf.KEYVALUE_P11) bool {
					return entry.GetKey() == id && entry.GetValue() == 1
				})
				if !open {
					return errSingleEvent
				}
				tx.event(TaskEvent{SubType: taskSubSingleEvent, Target: id, Count: 1})
				if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, singleEventRequests, id, 0); err != nil {
					return err
				}
				reply.AwardList = singleEventAwards(config.ID, row.Type) // motor: what a request gives (single_event_awards.json, W EN)
				return tx.grantDrops(reply.AwardList)
			}
			return errSingleEvent
		case 2: // SingleEventRefreshCommand
			if today && len(requests) > 0 {
				reply.Number = keyValueKeys(requests)
				return nil
			}
			if err := tx.DeleteActivityKeyValueList(tx.ctx, tx.commanderID, config.ID, singleEventRequests); err != nil {
				return err
			}
			offered := singleEventIDs(config, singleEventDaily)
			if count := singleEventsPerDayExt(singleEventDailyCount()); count < len(offered) { // motor: an extension point (motor_ext.go), how many a day
				rand.Shuffle(len(offered), func(i, j int) { offered[i], offered[j] = offered[j], offered[i] })
				offered = offered[:count]
				slices.Sort(offered)
			}
			for _, id := range offered {
				if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, singleEventRequests, id, 1); err != nil {
					return err
				}
			}
			state.Data3 = singleEventDay(now)
			reply.Number = offered
			return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
		}
		return errActivityUnhandled
	})
	if refused(err) {
		return game.refuseActivityOperation(client, req, config, true, err)
	}
	if err != nil {
		return err
	}
	return client.Send(reply)
}
