package game

// The passes (local): ACTIVITY_TYPE_PT_CRUSING (54), the Cruise Pass
// (CrusingActivity, model/vo/activityvos/crusing/crusingactivity.lua), and
// ACTIVITY_TYPE_PT_HEI5 (130), the Black Friday pass (Hei5Activity,
// model/vo/activityvos/hei5activity.lua). Both read their activity the same
// way: data1 the pt earned, data2 1 once the bonus ("Fair Winds") track is
// bought, data1_list the target pt of the base levels claimed, data2_list
// those of the bonus levels claimed. The levels are battlepass_event_pt
// (black_friday_battlepass_event_pt) target / award / award_pay, the
// rewards battlepass_event_award (black_friday_battlepass_event_award)
// drop_client.
//
//   - The pt: the pass tasks' rewards (task_data_template award_display, a
//     drop of the pass's pt virtual item: 59599 virtual_type 26 for the
//     cruise, 65107 virtual_type 29 for Black Friday). Drop's virtual_type
//     26 / 29 cases add them to the running pass's data1 on the client
//     (model/vo/drop.lua), addPassPt does the same here.
//   - The tasks: config_data holds battlepass_task_group
//     (black_friday_battlepass_task_group) ids; a group opens once
//     group_mask weeks (the cruise, TimeMgr:GetServerOverWeek of the start,
//     WorldCruiseTaskPage) or days (Black Friday, GetServerDay,
//     PSSHei5TaskPage) went by, group_mask 0 (is_ontime 0) from the start.
//     They are TaskProxy's (TotalTaskProxy.normal_task_type), given in
//     SC_20201 and claimed with CS_20205 (tasks.go).
//   - The claims: ActivityCrusingOPCommand (CS_11202): cmd 1 and 4 every
//     level reached (SyncAwardRecords: data1_list all the targets reached,
//     data2_list too when paid), cmd 2 one base level and cmd 3 one bonus
//     level (AddAwardRecord / AddPayAwardRecord of arg1, the level's target
//     pt). CrusingMediator / WorldCruiseMediator send 2, 3 and 4 for the
//     cruise, PSSHei5Mediator (Black Friday 2026's BlackFriday2026Mediator)
//     1 for Black Friday. The client updates the activity itself on
//     result 0; SC_11203 carries the rewards (award_list).
//   - The bonus track is a real-money pack (pay_data_display extra_service
//     4, sub_display [activity, pt]): UnlockCruisePaid.
//
// data2_list isn't a commander_activities column: the bonus levels claimed
// are kept as the activity's key-value list passPaidList (item key the
// target pt), sent as data2_list.
//
// Before this file the cruise pt were only the TaskSubCruisePt counter
// (shared by every pass) and data1 stayed 0, so the page showed no level
// reached at the next login and the claims were refused. A pass never
// stored starts from the pt its claimed tasks gave (passState).

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// payServiceCruisePass is pay_data_display.extra_service of the cruise
// passes' paid packs.
const payServiceCruisePass = 4

// activityTypeHei5 is ACTIVITY_TYPE_PT_HEI5, the Black Friday pass (the same
// as activityTypePtHei5, its tasks' type in tasks.go).
const activityTypeHei5 = activityTypePtHei5

// passPaidList is the key-value list (commander_activity_key_values
// list_key) holding a pass's bonus levels claimed, by target pt.
const passPaidList = 2

// CS_11202 cmds of a pass (ActivityCrusingOPCommand)
const (
	passCmdClaimAll    = 1 // every level reached (PSSHei5Mediator)
	passCmdClaimFree   = 2 // one base level, arg1 its target pt
	passCmdClaimPaid   = 3 // one bonus level, arg1 its target pt
	passCmdClaimAllNew = 4 // every level reached (CrusingMediator, WorldCruiseMediator)
)

// isPassType tells whether an activity_template type is a pass.
func isPassType(kind uint32) bool {
	return kind == activityTypeCruise || kind == activityTypeHei5
}

// passPeriods is how many task groups of the pass are open at now: weeks
// for the cruise (GetServerOverWeek: from the Monday of its start), days for
// Black Friday (GetServerDay: ceil of the days since its start).
func passPeriods(config activityConfig, now time.Time) uint32 {
	if config.Type == activityTypeCruise {
		return cruiseWeeks(config, now)
	}
	if config.Time.Start.IsZero() || !now.After(config.Time.Start) {
		return 0
	}
	elapsed := now.Sub(config.Time.Start).Truncate(time.Second)
	return uint32((elapsed + day - 1) / day)
}

// passPaidClaims are the target pt of the bonus levels claimed
// (data2_list), from the key-value lists activityKeyValues read.
func passPaidClaims(lists map[uint32]map[uint32][]*protobuf.KEYVALUE_P11, activityID uint32) []uint32 {
	var targets []uint32
	for _, entry := range lists[activityID][passPaidList] {
		if entry.GetValue() > 0 {
			targets = append(targets, entry.GetKey())
		}
	}
	slices.Sort(targets)
	return targets
}

// storedPassPaidClaims reads passPaidClaims of one pass.
func storedPassPaidClaims(ctx context.Context, q *db.Queries, commanderID, activityID uint32) ([]uint32, error) {
	lists, err := activityKeyValues(ctx, q, commanderID)
	if err != nil {
		return nil, err
	}
	return passPaidClaims(lists, activityID), nil
}

// setPassPaidClaimed marks a bonus level claimed or not.
func setPassPaidClaimed(ctx context.Context, q *db.Queries, commanderID, activityID, target uint32, claimed bool, current []uint32) error {
	has := slices.Contains(current, target)
	switch {
	case claimed && !has:
		return q.AddActivityKeyValue(ctx, db.AddActivityKeyValueParams{CommanderID: commanderID, ActivityID: activityID, ListKey: passPaidList, ItemKey: target, Value: 1})
	case !claimed && has:
		_, err := q.SpendActivityKeyValue(ctx, db.SpendActivityKeyValueParams{CommanderID: commanderID, ActivityID: activityID, ListKey: passPaidList, ItemKey: target, Amount: 1})
		return err
	}
	return nil
}

// passInfo is the pass's ACTIVITYINFO as SC_11200 / SC_11201 send it:
// activityInfo with data2_list.
func passInfo(config activityConfig, state db.CommanderActivity, paid []uint32) *protobuf.ACTIVITYINFO {
	stop := uint32(0)
	if !config.Time.End.IsZero() {
		stop = uint32(config.Time.End.Unix())
	}
	info := activityInfo(config, state, stop, nil)
	info.Data2List = paid
	return info
}

var (
	errPassNotReached  error = refusal{"level not reached", resultFailed}
	errPassClaimed     error = refusal{"level already claimed", resultFailed}
	errPassNotPaid     error = refusal{"bonus track not bought", resultFailed}
	errPassUnknownStep error = refusal{"no level with that target", resultFailed}
)

// passPack is a pass's real-money pack (pay_data_display extra_service 4):
// sub_display is [activity id, pt it gives].
type passPack struct {
	activity, pt uint32
}

// passPacks are the pass packs of server/pay_data_display.json (the
// client's pay_data_display, see freepacks.go), by pay id.
var passPacks = sync.OnceValue(func() map[uint32]passPack {
	packs := map[uint32]passPack{}
	raw, err := gamedata.ServerFile("pay_data_display.json")
	if err != nil || raw == nil {
		return packs
	}
	var rows map[string]struct {
		Service    uint32          `json:"extra_service"`
		SubDisplay json.RawMessage `json:"sub_display"`
	}
	if json.Unmarshal(raw, &rows) != nil {
		return packs
	}
	for key, row := range rows {
		id, err := strconv.ParseUint(key, 10, 32)
		if err != nil || row.Service != payServiceCruisePass {
			continue
		}
		var sub []uint32
		if json.Unmarshal(row.SubDisplay, &sub) != nil || len(sub) < 1 {
			continue
		}
		pack := passPack{activity: sub[0]}
		if len(sub) > 1 {
			pack.pt = sub[1]
		}
		packs[uint32(id)] = pack
	}
	return packs
})

// passTaskProgressPush recomputes the activity's TaskSubFinishTasks tasks
// after claims and returns their progress as SC_20202 lists it (nil when
// none changed).
func passTaskProgressPush(before, after []activityTask, actID uint32) *protobuf.SC_20202 {
	old := map[uint32]uint32{}
	for _, task := range before {
		old[task.taskID] = task.progress
	}
	info := &protobuf.ACT_TASK_LIST{ActId: proto.Uint32(actID)}
	for _, task := range after {
		config, ok := taskConfigs[task.taskID]
		if !ok || task.finished || config.SubType != TaskSubFinishTasks || old[task.taskID] == task.progress {
			continue
		}
		info.Tasks = append(info.Tasks, &protobuf.ACT_TASK{Id: proto.Uint32(task.taskID), Progress: proto.Uint32(task.progress)})
	}
	if len(info.Tasks) == 0 {
		return nil
	}
	return &protobuf.SC_20202{Info: []*protobuf.ACT_TASK_LIST{info}}
}
