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
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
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

// battlepass_event_pt / black_friday_battlepass_event_pt row
// (CrusingActivity:GetCrusingInfo, Hei5Activity:GetHei5Info): the pass's pt
// item, the pt each level needs, its award ids on both tracks and the
// levels shown larger.
type battlepassConfig struct {
	Pt        uint32   `json:"pt"`
	Target    []uint32 `json:"target"`
	Award     []uint32 `json:"award"`
	AwardPay  []uint32 `json:"award_pay"`
	KeyPoints []uint32 `json:"key_point_display"`
}

// battlepass_event_award / black_friday_battlepass_event_award row
type battlepassAward struct {
	Drop []uint32 `json:"drop_client"`
}

// passTables are one kind of pass's tables.
type passTables struct {
	passes map[uint32]battlepassConfig // by activity id
	awards map[uint32]battlepassAward
	groups map[uint32]battlepassTaskGroup
}

// passData are both kinds' tables. The Black Friday ones are optional
// (gamedata.Feature): belfast's data had none, data/EN/ShareCfg has them
// converted from the client Lua (EN/sharecfg/black_friday_battlepass_*.lua).
var passData = sync.OnceValues(func() (map[uint32]*passTables, error) {
	cruise := &passTables{groups: battlepassTaskGroups}
	hei5 := &passTables{}
	err := gamedata.LoadAll(
		gamedata.Load("battlepass_event_pt", &cruise.passes),
		gamedata.Load("battlepass_event_award", &cruise.awards),
	)
	if err != nil {
		return nil, err
	}
	on, err := gamedata.Feature(
		gamedata.Load("black_friday_battlepass_event_pt", &hei5.passes),
		gamedata.Load("black_friday_battlepass_event_award", &hei5.awards),
		gamedata.Load("black_friday_battlepass_task_group", &hei5.groups),
	)
	if err != nil {
		return nil, err
	}
	for id, group := range hei5.groups {
		group.tasks = nil
		for _, chain := range group.TaskGroup {
			group.tasks = append(group.tasks, chain...)
		}
		slices.Reverse(group.tasks)
		hei5.groups[id] = group
	}
	tables := map[uint32]*passTables{activityTypeCruise: cruise}
	if on {
		tables[activityTypeHei5] = hei5
	} else {
		logger.WithFields("Passes").Warn("black_friday_battlepass_* tables missing: the Black Friday pass has no levels nor tasks")
	}
	return tables, nil
})

// isPassType tells whether an activity_template type is a pass.
func isPassType(kind uint32) bool {
	return kind == activityTypeCruise || kind == activityTypeHei5
}

// passOf is the pass an activity is, with its tables.
func passOf(config activityConfig) (battlepassConfig, *passTables, bool) {
	if !isPassType(config.Type) {
		return battlepassConfig{}, nil, false
	}
	tables, err := passData()
	if err != nil {
		logger.WithFields("Passes").Warn(err.Error())
		return battlepassConfig{}, nil, false
	}
	kind, ok := tables[config.Type]
	if !ok {
		return battlepassConfig{}, nil, false
	}
	pass, ok := kind.passes[config.ID]
	return pass, kind, ok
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

// passGroups are the pass's task groups, config_data order, and whether
// each is open at now.
func passGroups(config activityConfig, now time.Time) ([]battlepassTaskGroup, []bool) {
	_, kind, ok := passOf(config)
	if !ok {
		return nil, nil
	}
	periods := passPeriods(config, now)
	var groups []battlepassTaskGroup
	var open []bool
	for _, groupID := range config.tasks {
		group, ok := kind.groups[groupID]
		if !ok {
			continue
		}
		groups = append(groups, group)
		open = append(open, group.IsOntime != 1 || group.GroupMask <= periods)
	}
	return groups, open
}

// passTaskIDs are the tasks of the pass's open groups (activityTaskIDs).
func passTaskIDs(config activityConfig, now time.Time) []uint32 {
	groups, open := passGroups(config, now)
	var tasks []uint32
	for i, group := range groups {
		if open[i] {
			tasks = append(tasks, group.tasks...)
		}
	}
	return tasks
}

// passAward is a level's reward on a track, nil when the table has none.
func passAward(kind *passTables, ids []uint32, level int) []uint32 {
	if level >= len(ids) {
		return nil
	}
	drop := kind.awards[ids[level]].Drop
	if len(drop) < 3 {
		return nil
	}
	return drop
}

// claimedPassPt are the pt the commander's claimed tasks of a pass gave:
// where a pass never stored starts (the pt used to be kept only as the
// TaskSubCruisePt counter).
func claimedPassPt(ctx context.Context, q *db.Queries, commanderID uint32, config activityConfig, pass battlepassConfig) (uint32, error) {
	rows, err := q.AdminActivityListTasks(ctx, db.AdminActivityListTasksParams{CommanderID: commanderID, ActID: config.ID})
	if err != nil {
		return 0, err
	}
	total := uint32(0)
	for _, row := range rows {
		if !row.Finished {
			continue
		}
		for _, drop := range taskConfigs[row.TaskID].awards {
			if len(drop) >= 3 && drop[0] == dropTypeVItem && drop[1] == pass.Pt {
				total += drop[2]
			}
		}
	}
	return total, nil
}

// passState is the commander's state of a pass: the stored one, or for a
// pass never stored a new one with the pt its claimed tasks gave.
func passState(ctx context.Context, q *db.Queries, commanderID uint32, config activityConfig, pass battlepassConfig) (db.CommanderActivity, error) {
	row, err := q.GetActivity(ctx, db.GetActivityParams{CommanderID: commanderID, ActivityID: config.ID})
	if !errors.Is(err, sql.ErrNoRows) {
		return row, err
	}
	row = newActivityState(config)
	row.CommanderID = commanderID
	row.Data1, err = claimedPassPt(ctx, q, commanderID, config, pass)
	return row, err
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

// passOperation answers a pass's CS_11202 (see the file comment). Other
// cmds (updateCrusingActivityTask's, whose
// source isn't available) are answered with nothing
// to give: the pass tasks are all handed out in SC_20201 already.
func (game *Game) passOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	reply := &protobuf.SC_11203{Result: result(nil)}
	switch req.GetCmd() {
	case passCmdClaimAll, passCmdClaimAllNew, passCmdClaimFree, passCmdClaimPaid:
	default:
		logger.WithFields("Passes", logger.FieldValue("activity", config.ID), logger.FieldValue("cmd", req.GetCmd()), logger.FieldValue("arg1", req.GetArg1())).Info("pass op with nothing to do")
		return client.Send(reply)
	}
	err := game.tx(context.Background(), client, func(tx *Tx) (err error) {
		reply.AwardList, err = tx.claimPass(config, req.GetCmd(), req.GetArg1())
		return err
	})
	if refused(err) {
		logActivityRefusal(req, config, true, err) // eventpages.go
		return client.Send(&protobuf.SC_11203{Result: result(err)})
	}
	if err != nil {
		return err
	}
	return client.Send(reply)
}

var (
	errPassNotReached  error = refusal{"level not reached", resultFailed}
	errPassClaimed     error = refusal{"level already claimed", resultFailed}
	errPassNotPaid     error = refusal{"bonus track not bought", resultFailed}
	errPassUnknownStep error = refusal{"no level with that target", resultFailed}
)

// claimPass claims levels of a pass (cmd, arg1 as CS_11202 sends them) and
// gives their rewards, merged as one list.
func (tx *Tx) claimPass(config activityConfig, cmd, target uint32) ([]*protobuf.DROPINFO, error) {
	drops, err := tx.takePass(config, cmd, target)
	if err != nil {
		return nil, err
	}
	if err := tx.grantDrops(drops); err != nil {
		return nil, err
	}
	return drops, nil
}

// takePass marks levels of a pass claimed, as claimPass, and returns their
// rewards without giving them.
func (tx *Tx) takePass(config activityConfig, cmd, target uint32) ([]*protobuf.DROPINFO, error) {
	pass, kind, ok := passOf(config)
	if !ok {
		return nil, errRefused
	}
	state, err := passState(tx.ctx, tx.Queries, tx.commanderID, config, pass)
	if err != nil {
		return nil, err
	}
	paidClaims, err := storedPassPaidClaims(tx.ctx, tx.Queries, tx.commanderID, config.ID)
	if err != nil {
		return nil, err
	}
	paid := state.Data2 == 1
	var drops []*protobuf.DROPINFO
	give := func(drop []uint32) {
		if drop != nil {
			drops = mergeDrop(drops, drop[0], drop[1], drop[2])
		}
	}
	var newPaid []uint32
	switch cmd {
	case passCmdClaimAll, passCmdClaimAllNew:
		var reached []uint32
		for i, step := range pass.Target {
			if step > state.Data1 {
				break
			}
			reached = append(reached, step)
			if !slices.Contains(state.Data1List, step) {
				give(passAward(kind, pass.Award, i))
			}
			if paid && !slices.Contains(paidClaims, step) {
				give(passAward(kind, pass.AwardPay, i))
				newPaid = append(newPaid, step)
			}
		}
		// SyncAwardRecords: every level reached is claimed
		state.Data1List = reached
	case passCmdClaimFree, passCmdClaimPaid:
		level := slices.Index(pass.Target, target)
		switch {
		case level < 0:
			return nil, errPassUnknownStep
		case target > state.Data1:
			return nil, errPassNotReached
		case cmd == passCmdClaimFree && slices.Contains(state.Data1List, target):
			return nil, errPassClaimed
		case cmd == passCmdClaimPaid && !paid:
			return nil, errPassNotPaid
		case cmd == passCmdClaimPaid && slices.Contains(paidClaims, target):
			return nil, errPassClaimed
		case cmd == passCmdClaimFree:
			give(passAward(kind, pass.Award, level))
			state.Data1List = append(state.Data1List, target)
		default:
			give(passAward(kind, pass.AwardPay, level))
			newPaid = append(newPaid, target)
		}
	default:
		return nil, errRefused
	}
	if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
		return nil, err
	}
	for _, step := range newPaid {
		if err := setPassPaidClaimed(tx.ctx, tx.Queries, tx.commanderID, config.ID, step, true, paidClaims); err != nil {
			return nil, err
		}
	}
	return resolveMysteryDrops(drops), nil // motor: mysterydrops.go
}

// runningPass is the pass whose pt are item, running at now.
func runningPass(item uint32, now time.Time) (activityConfig, battlepassConfig, bool) {
	for _, config := range openActivities(now) {
		if pass, _, ok := passOf(config); ok && pass.Pt == item {
			return config, pass, true
		}
	}
	return activityConfig{}, battlepassConfig{}, false
}

// isPassPt tells whether a virtual item is a pass's pt (grantDrops sends
// them to addPassPt).
func isPassPt(item uint32) bool {
	if item == VirtualItemCruisePt {
		return true
	}
	tables, err := passData()
	if err != nil {
		return false
	}
	for _, kind := range tables {
		for _, pass := range kind.passes {
			if pass.Pt == item {
				return true
			}
		}
	}
	return false
}

// addPassPt adds pt to the running pass they are of (its data1, as Drop
// adds them on the client); the cruise's also count for TaskSubCruisePt.
// With no such pass running they are kept as before: the cruise's as the
// TaskSubCruisePt counter, others as a virtual item.
func (tx *Tx) addPassPt(item, count uint32) error {
	config, pass, ok := runningPass(item, time.Now())
	if !ok {
		if item == VirtualItemCruisePt {
			total, err := tx.cruisePt()
			if err != nil {
				return err
			}
			tx.event(TaskEvent{SubType: TaskSubCruisePt, Count: total + count})
			return nil
		}
		return tx.AddVirtualItem(item, count)
	}
	state, err := passState(tx.ctx, tx.Queries, tx.commanderID, config, pass)
	if err != nil {
		return err
	}
	state.Data1 += count
	if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
		return err
	}
	if config.Type == activityTypeCruise {
		tx.event(TaskEvent{SubType: TaskSubCruisePt, Count: state.Data1})
	}
	return nil
}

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

// UnlockCruisePaid does what buying the pass pack payID (pay_data_display
// 1030 "Fair Winds Cruise Pass (2026.10)", 1306 "Black Friday Cruise
// Pass"...) does, in tx: the pass it sells (sub_display[1]) gets its bonus
// track (data2 1) and the pack's pt (sub_display[2], ChargeCommodity's
// GetExtraDrop). The activity is pushed (SC_11201) so the client's pass
// page shows it right away. It tells whether payID is a pass pack whose
// pass is running.
//
// The official limit is one purchase (pay_data_display limit_arg 1): the
// pack's pt comes with the one that unlocks the track. The free packs of the
// local layer don't enforce the limit, and can add the pt again on every
// purchase.
func (tx *Tx) UnlockCruisePaid(payID uint32) (bool, error) {
	pack, ok := passPacks()[payID]
	if !ok {
		return false, nil
	}
	config, open := openActivity(pack.activity, time.Now())
	pass, _, isPass := passOf(config)
	if !open || !isPass {
		return false, nil
	}
	state, err := passState(tx.ctx, tx.Queries, tx.commanderID, config, pass)
	if err != nil {
		return false, err
	}
	unlocked := state.Data2 != 1
	state.Data2 = 1
	if unlocked || passPtEveryPurchaseExt() { // motor: an extension point (motor_ext.go)
		state.Data1 += pack.pt
	}
	if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
		return false, err
	}
	if config.Type == activityTypeCruise {
		tx.event(TaskEvent{SubType: TaskSubCruisePt, Count: state.Data1})
	}
	lists, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
	if err != nil {
		return false, err
	}
	stop := uint32(0)
	if !config.Time.End.IsZero() {
		stop = uint32(config.Time.End.Unix())
	}
	info, err := wholeActivityInfo(tx.ctx, tx.Queries, tx.commanderID, config, state, stop, nil, lists, time.Now())
	if err != nil {
		return false, err
	}
	tx.push(&protobuf.SC_11201{ActivityInfo: info})
	logger.WithFields("Passes", logger.FieldValue("commander", tx.commanderID), logger.FieldValue("activity", config.ID), logger.FieldValue("pay", payID),
		logger.FieldValue("pt_added", pack.pt), logger.FieldValue("pt", state.Data1), logger.FieldValue("track_unlocked_now", unlocked)).Info("pass pack bought")
	return true, nil
}

// UnlockCruisePaid is Tx.UnlockCruisePaid in its own transaction, for a
// caller outside a request's: the SC_11201 goes to the commander if
// playing (with its next reply).
func (game *Game) UnlockCruisePaid(ctx context.Context, commanderID, payID uint32) (bool, error) {
	var unlocked bool
	tx, progress, err := game.commit(ctx, commanderID, func(tx *Tx) (err error) {
		unlocked, err = tx.UnlockCruisePaid(payID)
		return err
	})
	if err != nil {
		return false, err
	}
	if client := game.onlineClient(commanderID); client != nil {
		for _, push := range append(append(progress, tx.pushes...), tx.pushesAfterReply...) {
			if err := client.Push(push); err != nil {
				return unlocked, err
			}
		}
	}
	return unlocked, nil
}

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
