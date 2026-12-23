package game

// motor: the holiday villa (activity type 125, HOLIDAY_VILLA): 5951,
// the island villa of the anniversary of 2025-05, and with it the tasks that
// hand in an activity's items (sub type 1007), which the villa rebuilds with.
//
// What the client fixes [client: model/vo/activityvos/virtualbagactivity.lua;
// model/proxy/activityproxy.lua (addVitemById); view/activity/holidayvilla/
// holidayvillamapscene.lua, holidayvillawharflayer.lua,
// holidayvillataskslayer.lua; controller/command/activity/
// activityoperationcommand.lua (HOLIDAY_VILLA), islandshoppingcommand.lua;
// model/vo/task/task.lua (TASK_SUB_TYPE_VITEMS); sharecfg
// activity_holiday_region, activity_holiday_trans]:
//   - the villa is a virtual bag (date1_key_value_list[1]): wood, stone,
//     metal and components (config_data[2]), Villa Coin (config_data[3]) and
//     Logistics. Its items come as drops of type 8 (their link_id names the
//     villa) or of the villa's own drop type (activity_drop_type, 1005);
//   - an area is rebuilt by claiming its task (activity_holiday_region
//     task_id, in the villa's task list): sub type 1007, target_id the drop
//     type and target_id_2 {item, count}... the page lets it be claimed with
//     that much in the bag. The pier's fleets are the same, tasks that repeat
//     (type 16) and cost Logistics, giving activity_holiday_trans's award.
//     The client takes nothing from the bag itself: the bag comes back
//     (SC_11201);
//   - CS_11202 cmd 2 notes a site seen (arg1, data1_list): the areas rebuilt
//     and the book's records, which the tasks "collect the records" count
//     (sub type 421, target_id the sites);
//   - cmd 1, once the last area's task (config_data[1][1]) is claimed and
//     data1 is 0: the materials left become Villa Coin, number[1] of it; the
//     client empties the four materials, adds number[1] and sets data1;
//   - the villa's shop (type 14) is paid with the bag's coin: its goods'
//     resource_category is the villa's drop type.
//
// What the client doesn't fix: config_data[5], taken as the materials the
// villa starts with (the first area costs exactly that, 100 wood and 100
// stone, and nothing gives them before it), and config_data[4], taken as the
// coin a material left is worth.

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	activityTypeHolidayVilla = 125 // ACTIVITY_TYPE_HOLIDAY_VILLA

	taskSubVitems          = 1007 // TASK_SUB_TYPE_VITEMS: an activity's items handed in
	taskTypeActivityRepeat = 16   // Task.TYPE_ACTIVITY_REPEAT: open again once claimed
	// taskTypeRepeatable is Task.TYPE_REPEATABLE, the Auction's two ("Win items
	// worth a total of at least 2,000,000 Bid Coins in a single auction",
	// marked as repeatable on its page): claimed, the client keeps it as it is
	// (SubmitTaskCommand.CheckTaskType) and waits for its progress.
	taskTypeRepeatable = 20
	// TaskSubVillaRecord is task_data_template sub type 421: the villa's sites
	// seen, target_id the sites ("Collect all records of the residential
	// area").
	TaskSubVillaRecord = 421

	villaStarted = 0xB0FF7D01 // the first materials given (a key-value list of one entry)
)

var (
	errVillaExchange = refusal{"the villa's last area isn't rebuilt, or the materials were exchanged already", resultFailed}
	errVillaSite     = refusal{"the villa's site was noted already", resultFailed}
)

// villaRules is a villa's config_data.
type villaRules struct {
	lastTask  uint32
	materials []uint32
	coin      uint32
	rate      uint32
	first     []uint32
}

func villaRulesOf(config activityConfig) villaRules {
	var data [][]uint32
	_ = json.Unmarshal(config.ConfigData, &data)
	rules := villaRules{rate: 1}
	if len(data) < 5 || len(data[0]) == 0 || len(data[2]) == 0 || len(data[3]) == 0 {
		return rules
	}
	rules.lastTask, rules.materials, rules.coin, rules.rate, rules.first = data[0][0], data[1], data[2][0], data[3][0], data[4]
	return rules
}

// villaItems are the items (type 8) a villa keeps in its bag: the virtual
// items whose link_id is a villa, by item.
var villaItems = sync.OnceValue(func() map[uint32]uint32 {
	rows, _ := gamedata.Table[struct {
		LinkID uint32 `json:"link_id"`
	}]("item_virtual_data_statistics")
	items := map[uint32]uint32{}
	for id, row := range rows {
		if activityConfigs[row.LinkID].Type == activityTypeHolidayVilla {
			items[id] = row.LinkID
		}
	}
	return items
})

// villaTransports are activity_holiday_trans's awards, by the task that pays
// for the fleet.
var villaTransports = sync.OnceValue(func() map[uint32][][]uint32 {
	rows, _ := gamedata.Table[struct {
		CostTaskID uint32     `json:"cost_task_id"`
		Award      [][]uint32 `json:"award"`
	}]("activity_holiday_trans")
	awards := map[uint32][][]uint32{}
	for _, row := range rows {
		awards[row.CostTaskID] = row.Award
	}
	return awards
})

// addVillaItem is a drop of a villa's item: to its bag while the villa runs,
// kept as any other virtual item otherwise.
func (tx *Tx) addVillaItem(id, count uint32, now time.Time) error {
	if _, open := openActivity(villaItems()[id], now); !open {
		return tx.AddVirtualItem(id, count)
	}
	return tx.addActivityItem(villaItems()[id], id, count)
}

// villaStart gives a villa's first materials once and returns them, nil when
// they were given before.
func villaStart(ctx context.Context, q *db.Queries, commanderID uint32, config activityConfig, lists map[uint32][]*protobuf.KEYVALUE_P11) (map[uint32]uint32, error) {
	if len(lists[villaStarted]) > 0 {
		return nil, nil
	}
	rules := villaRulesOf(config)
	given := map[uint32]uint32{}
	for i, item := range rules.materials {
		if i >= len(rules.first) || rules.first[i] == 0 {
			continue
		}
		given[item] = rules.first[i]
		if err := q.AddActivityKeyValue(ctx, db.AddActivityKeyValueParams{CommanderID: commanderID, ActivityID: config.ID, ListKey: virtualBagList, ItemKey: item, Value: rules.first[i]}); err != nil {
			return nil, err
		}
	}
	return given, q.SetActivityKeyValue(ctx, commanderID, config.ID, villaStarted, 1, 1)
}

// villaInfo is the villa as the client reads it: the bag always there, with
// the first materials from the first time on.
func villaInfo(ctx context.Context, q *db.Queries, commanderID uint32, config activityConfig, info *protobuf.ACTIVITYINFO, lists map[uint32][]*protobuf.KEYVALUE_P11) error {
	given, err := villaStart(ctx, q, commanderID, config, lists)
	if err != nil {
		return err
	}
	var bag *protobuf.KEYVALUELIST_P11
	for _, list := range info.GetDate1KeyValueList() {
		if list.GetKey() == virtualBagList {
			bag = list
		}
	}
	if bag == nil {
		bag = &protobuf.KEYVALUELIST_P11{Key: proto.Uint32(virtualBagList)}
		info.Date1KeyValueList = append(info.Date1KeyValueList, bag)
	}
	for _, item := range slices.Sorted(maps.Keys(given)) {
		bag.ValueList = append(bag.ValueList, &protobuf.KEYVALUE_P11{Key: proto.Uint32(item), Value: proto.Uint32(given[item])})
	}
	return nil
}

// villaOperation is the villa's CS_11202.
func (game *Game) villaOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	reply := &protobuf.SC_11203{Result: result(nil)}
	err := game.tx(ctx, client, func(tx *Tx) error {
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		all, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
		if err != nil {
			return err
		}
		if _, err := villaStart(tx.ctx, tx.Queries, tx.commanderID, config, all[config.ID]); err != nil {
			return err
		}
		switch req.GetCmd() {
		case 1:
			rules := villaRulesOf(config)
			claimed, err := tx.villaTaskClaimed(rules.lastTask)
			if err != nil {
				return err
			}
			if state.Data1 != 0 || !claimed {
				return errVillaExchange
			}
			left := uint32(0)
			for _, entry := range all[config.ID][virtualBagList] {
				if slices.Contains(rules.materials, entry.GetKey()) {
					left += entry.GetValue()
					if err := tx.spendActivityItem(config.ID, entry.GetKey(), entry.GetValue()); err != nil {
						return err
					}
				}
			}
			coins := left * rules.rate
			if err := tx.addActivityItem(config.ID, rules.coin, coins); err != nil {
				return err
			}
			state.Data1 = 1
			reply.Number = []uint32{coins}
			return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
		case 2:
			site := req.GetArg1()
			if site == 0 {
				return errVillaSite
			}
			if slices.Contains(state.Data1List, site) {
				// the client sends it twice for one area rebuilt (the task's
				// SUBMIT_ACTIVITY_TASK_DONE and its callback, holidayvillamapscene.lua):
				// the second is answered 0 without counting it again
				return nil
			}
			state.Data1List = append(state.Data1List, site)
			tx.event(TaskEvent{SubType: TaskSubVillaRecord, Target: site, Count: 1})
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

// villaTaskClaimed tells whether a task of a task list was claimed.
func (tx *Tx) villaTaskClaimed(taskID uint32) (bool, error) {
	rows, err := tx.ListActivityTasks(tx.ctx, tx.commanderID)
	if err != nil {
		return false, err
	}
	for _, row := range rows {
		if row.TaskID == taskID && row.Finished {
			return true, nil
		}
	}
	return false, nil
}

// taskVitems are the items a sub type 1007 task hands in: the activity whose
// bag they are in and {item, count}...
func taskVitems(config taskConfig) (uint32, [][]uint32) {
	if config.SubType != taskSubVitems {
		return 0, nil
	}
	kinds := gamedata.IDs(config.TargetID)
	var items [][]uint32
	if len(kinds) == 0 || json.Unmarshal(config.TargetID2, &items) != nil {
		return 0, nil
	}
	activityID, _ := activityItemDrop(kinds[0])
	return activityID, items
}

// vitemsTaskProgress is Task's progress of a sub type 1007 task: 1 with all
// its items in the bag.
func vitemsTaskProgress(ctx context.Context, queries *db.Queries, commanderID uint32, config taskConfig) (uint32, error) {
	activityID, items := taskVitems(config)
	if activityID == 0 || len(items) == 0 {
		return 0, nil
	}
	all, err := activityKeyValues(ctx, queries, commanderID)
	if err != nil {
		return 0, err
	}
	held := map[uint32]uint32{}
	for _, entry := range all[activityID][virtualBagList] {
		held[entry.GetKey()] = entry.GetValue()
	}
	for _, item := range items {
		if len(item) < 2 || held[item[0]] < item[1] {
			return 0, nil
		}
	}
	return 1, nil
}

// finishActivityTasksHandingIn is finishActivityTasks for a claim that may
// hold tasks that hand in an activity's items: the items leave the bag, a
// pier fleet's award comes with the drops and a task that repeats is open
// again. It returns as well the activities to tell the client whole after the
// reply: the bags taken from, and the collection pages of an npcTask's ship.
func (tx *Tx) finishActivityTasksHandingIn(actID uint32, tasks []activityTask) ([]*protobuf.DROPINFO, *protobuf.ACT_TASK_LIST, []uint32, error) {
	var extra []*protobuf.DROPINFO
	var bags []uint32
	for _, task := range tasks {
		config := taskConfigs[task.taskID]
		// motor: a frontier town's ingots handed in (frontiertown.go)
		if town, amount := frontierGoldTask(config); town != 0 {
			if err := tx.spendFrontierGold(town, amount, time.Now()); err != nil {
				return nil, nil, nil, err
			}
			if !slices.Contains(bags, town) {
				bags = append(bags, town)
			}
			continue
		}
		// motor: any other activity's bag item, one kind (virtualbag.go, sub type 1006)
		if _, _, _, _, ok := vitemTask(config); ok {
			bag, err := tx.spendVitemTask(config)
			if err != nil {
				return nil, nil, nil, err
			}
			if bag != 0 && !slices.Contains(bags, bag) {
				bags = append(bags, bag)
			}
			continue
		}
		activityID, items := taskVitems(config)
		if activityID == 0 {
			continue
		}
		for _, item := range items {
			if len(item) < 2 { // a malformed target_id_2 entry
				continue
			}
			if err := tx.spendActivityItem(activityID, item[0], item[1]); err != nil {
				return nil, nil, nil, err
			}
		}
		if award := villaTransports()[task.taskID]; len(award) > 0 {
			drops := configDrops(award)
			if err := tx.grantDrops(drops); err != nil {
				return nil, nil, nil, err
			}
			extra = append(extra, drops...)
		}
		if !slices.Contains(bags, activityID) {
			bags = append(bags, activityID)
		}
	}
	drops, removed, err := tx.finishActivityTasks(actID, tasks)
	if err != nil {
		return nil, nil, nil, err
	}
	for _, task := range tasks {
		if !taskRepeats(taskConfigs[task.taskID]) {
			continue
		}
		if err := tx.AdminActivityDeleteTask(tx.ctx, db.AdminActivityDeleteTaskParams{CommanderID: tx.commanderID, ActID: actID, TaskID: task.taskID}); err != nil {
			return nil, nil, nil, err
		}
	}
	for _, task := range tasks {
		if npcTask(actID) != task.taskID {
			continue
		}
		for _, page := range collectedPages(drops, time.Now()) {
			if !slices.Contains(bags, page) {
				bags = append(bags, page)
			}
		}
	}
	return append(drops, extra...), removed, bags, nil
}

// reopenRepeatables opens again the repeatable tasks kept as finished by an
// earlier version, which claimed them once for ever.
func (tx *Tx) reopenRepeatables() error {
	rows, err := tx.ListActivityTasks(tx.ctx, tx.commanderID)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if !row.Finished || taskConfigs[row.TaskID].Type != taskTypeRepeatable {
			continue
		}
		if err := tx.AdminActivityDeleteTask(tx.ctx, db.AdminActivityDeleteTaskParams{CommanderID: tx.commanderID, ActID: row.ActID, TaskID: row.TaskID}); err != nil {
			return err
		}
	}
	return nil
}

// pushHandedIn tells the client, after a claim's reply, the bags the claim
// took items from (the client takes none itself, and the reply's drops it
// adds on its own) and the tasks that are open again.
func (game *Game) pushHandedIn(client *connection.Client, actID uint32, tasks []activityTask, bags []uint32) error {
	ctx := context.Background()
	now := time.Now()
	again := &protobuf.ACT_TASK_LIST{ActId: proto.Uint32(actID)}
	fromZero := &protobuf.ACT_TASK_LIST{ActId: proto.Uint32(actID)}
	for _, task := range tasks {
		list := again
		if taskConfigs[task.taskID].Type == taskTypeRepeatable {
			list = fromZero // the client still has it
		}
		if taskRepeats(taskConfigs[task.taskID]) {
			list.Tasks = append(list.Tasks, &protobuf.ACT_TASK{Id: proto.Uint32(task.taskID), Progress: proto.Uint32(0)})
		}
	}
	if len(fromZero.Tasks) > 0 {
		if err := client.Push(&protobuf.SC_20202{Info: []*protobuf.ACT_TASK_LIST{fromZero}}); err != nil {
			return err
		}
	}
	if len(again.Tasks) > 0 {
		if err := client.Push(&protobuf.SC_20203{Info: []*protobuf.ACT_TASK_LIST{again}}); err != nil {
			return err
		}
	}
	for _, id := range bags {
		config, open := openActivity(id, now)
		if !open {
			continue
		}
		state, err := activityState(ctx, game.DB.Queries, client.CommanderID, config)
		if err != nil {
			return err
		}
		if err := game.pushActivity(ctx, client, config, state, now); err != nil {
			return err
		}
	}
	return nil
}
