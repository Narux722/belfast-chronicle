package game

// motor: the frontier town (activity type 116, TOWN): 5523, the
// "Wild West Vacation Log" of the 2024-08 anniversary (Windborne Steel Wings).
//
// What the client fixes [client: model/vo/activityvos/townactivity.lua;
// model/vo/town/townworkplace.lua, townbubbleslot.lua; controller/command/
// activity/activitytownopcommand.lua; view/activity/town/townmediator.lua,
// towninfopage.lua; view/activity/sixyearustaskscene.lua and its mediator;
// controller/command/task/submitactivetaskcommand.lua (updateTaskBagData);
// model/vo/task/task.lua (isCircle); model/vo/drop.lua (virtual_type 27 and
// 28); gametip town_help; activity_town_level, activity_town_work_level;
// gameset activity_town_bubble, activity_town_favor]:
//   - data1 is the Prosperity (exp), data2 the town's level (from 1);
//     date1_key_value_list: 1 the worksites (key the level row, value when it
//     started producing), 2 the pioneers' slots in order (key the ship, value
//     when its bubbles started), 3 the ingots settled (units, millions,
//     billions);
//   - a producing worksite (type 1) gives gold_gain a second since its start,
//     raised by the summed gold_gain of the type 2 ones (ten thousandths);
//     the ingots usable are the settled ones plus that, up to the level's
//     gold_max;
//   - CS_11202 cmd 1 raises the town: its level's exp and gold reached, the
//     gold paid, the worksites of the new level's unlock_work[1] open at
//     number[1], when every worksite's ingots were settled; cmd 2 raises a
//     worksite (arg1 its row): the row's town_level reached and its gold
//     paid, the next row of its group starting at number[1], and its
//     exp_display in Prosperity in award_list (the page shows it as what the
//     next level gives, and the scene shows the reply's awards); cmd 3 sets
//     pioneers (kvargs1 {slot, ship}; a slot's clock starts with its first
//     ship); cmd 4 claims the bubbles of the slots of arg_list (one every
//     activity_town_bubble[1][1] seconds up to [2][1]; their clocks start
//     again at number); cmd 5 settles every worksite's ingots at number[2];
//   - a drop of Prosperity (virtual_type 27) adds to data1; one of Ingots
//     (virtual_type 28) to the ingots settled, a thousand each
//     (TownActivity:IsOverGold; the drop's own case adds the bare count, so
//     the town is pushed after one);
//   - the tasks (5534 and 5536, ActivityConst.SIX_YEAR_US_TASK_ACT_ID and
//     _2): "Reach Town Level N" (sub type 9002) and "Reach <worksite> Lv. N"
//     (9003, target_id its group) show the progress the server sends;
//     "Submit 1,000,000 ingots" (type 16, sub type 1006) shows the ingots
//     usable and takes target_num of them when claimed (the scene settles
//     first), open again after.
// Pioneers gain more affinity from sorties (town_help): activity_town_favor,
// a gameset the client doesn't read, a win.
// What a bubble gives has no source ("a small amount of ingots"; cmd 4). The
// stories the town's level asks for (story) only the client knows whether they
// were read: not checked.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"math"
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
	activityTypeFrontierTown = 116 // ACTIVITY_TYPE_TOWN

	frontierPlaceProduce = 1 // TownWorkplace.TYPE.NUMBER
	frontierPlaceRatio   = 2 // TYPE.RATIO

	vitemTypeTownExp  = 27 // item_virtual_data_statistics.virtual_type
	vitemTypeTownGold = 28
	// an Ingots drop is a thousand of the town's gold (TownActivity:IsOverGold)
	frontierIngot = 1000

	// TaskSubTownLevel and TaskSubTownPlace are task_data_template sub types
	// 9002 and 9003: the town's level and a worksite's (target_id its group)
	TaskSubTownLevel = 9002
	TaskSubTownPlace = 9003
	// taskSubVitem is sub type 1006, TASK_SUB_TYPE_VITEM: an activity's item
	// held (target_id its drop type, target_id_2 the item)
	taskSubVitem = 1006

	// the town's state, kept as key-value lists (not sent as such)
	frontierPlaces     = 0xB0FF7401 // group -> level row
	frontierPlaceStart = 0xB0FF7402 // group -> start
	frontierSlotShip   = 0xB0FF7403 // slot -> ship
	frontierSlotStart  = 0xB0FF7404 // slot -> start
	frontierGold       = 0xB0FF7405 // 1, 2: settled (low 9 digits, high)
)

var (
	errFrontierTown  = refusal{"the town is at its top level", resultFailed}
	errFrontierPlace = refusal{"not a worksite of the town, at its top, or the town's level too low", resultFailed}
	errFrontierSlot  = refusal{"not a pioneer's slot, a ship of the commander's, or a ship in two slots", resultFailed}
)

// activity_town_level row
type frontierLevelRow struct {
	Gold        uint64            `json:"gold"`
	Exp         uint32            `json:"exp"`
	GoldMax     uint64            `json:"gold_max"`
	UnlockChara uint32            `json:"unlock_chara"`
	UnlockWork  []json.RawMessage `json:"unlock_work"` // [new rows, raised rows], an empty one {}
}

// opened are unlock_work[1]: the worksites the level opens.
func (row frontierLevelRow) opened() []uint32 {
	var ids []uint32
	if len(row.UnlockWork) > 0 {
		_ = json.Unmarshal(row.UnlockWork[0], &ids)
	}
	return ids
}

// activity_town_work_level row
type frontierPlaceRow struct {
	Group      uint32 `json:"group"`
	Level      uint32 `json:"level"`
	Type       uint32 `json:"type"`
	GoldGain   uint64 `json:"gold_gain"`
	Gold       uint64 `json:"gold"`
	TownLevel  uint32 `json:"town_level"`
	ExpDisplay uint32 `json:"exp_display"`
}

type frontierData struct {
	levels   map[uint32]frontierLevelRow
	places   map[uint32]frontierPlaceRow
	interval uint32 // seconds a bubble
	bubbles  uint32 // most bubbles of a slot
	base     uint32 // a bubble's ingots, times its ratio by order
	ratios   []uint32
	favor    uint32 // a pioneer's extra affinity a win
	// items by id: the town they belong to, and which is which
	exp, gold map[uint32]uint32
}

var frontierTables = sync.OnceValues(func() (frontierData, error) {
	var tables frontierData
	var err error
	if tables.levels, err = gamedata.Table[frontierLevelRow]("activity_town_level"); err != nil {
		return tables, err
	}
	if tables.places, err = gamedata.Table[frontierPlaceRow]("activity_town_work_level"); err != nil {
		return tables, err
	}
	var bubble []json.RawMessage
	if gamedata.GamesetDescription("activity_town_bubble", &bubble) == nil && len(bubble) >= 2 {
		var first []uint32
		var second []json.RawMessage
		_ = json.Unmarshal(bubble[0], &first)
		_ = json.Unmarshal(bubble[1], &second)
		if len(first) > 0 {
			tables.interval = first[0]
		}
		if len(second) >= 3 {
			_ = json.Unmarshal(second[0], &tables.bubbles)
			_ = json.Unmarshal(second[1], &tables.base)
			_ = json.Unmarshal(second[2], &tables.ratios)
		}
	}
	if values, err := gamedata.Gameset(); err == nil {
		tables.favor = values["activity_town_favor"]
	}
	tables.exp, tables.gold = map[uint32]uint32{}, map[uint32]uint32{}
	vitems, err := gamedata.Table[struct {
		VirtualType uint32 `json:"virtual_type"`
		LinkID      uint32 `json:"link_id"`
	}]("item_virtual_data_statistics")
	if err != nil {
		return tables, err
	}
	for id, row := range vitems {
		if activityConfigs[row.LinkID].Type != activityTypeFrontierTown {
			continue
		}
		switch row.VirtualType {
		case vitemTypeTownExp:
			tables.exp[id] = row.LinkID
		case vitemTypeTownGold:
			tables.gold[id] = row.LinkID
		}
	}
	return tables, nil
})

// frontierItems are the towns' Prosperity and Ingots, by item: their town.
func frontierItems() map[uint32]uint32 {
	tables, err := frontierTables()
	if err != nil {
		return nil
	}
	items := maps.Clone(tables.exp)
	maps.Copy(items, tables.gold)
	return items
}

// itemOf is the town's item of a kind (exp or gold).
func frontierItemOf(items map[uint32]uint32, town uint32) uint32 {
	for _, id := range slices.Sorted(maps.Keys(items)) {
		if items[id] == town {
			return id
		}
	}
	return 0
}

// frontierState is a commander's town.
type frontierState struct {
	exp, level     uint32
	places, starts map[uint32]uint32 // by group
	ships, clocks  map[uint32]uint32 // by slot
	gold           uint64            // settled
}

// frontierStateOf reads the town; a new one is at level 1 with the level's
// worksites, started with the activity.
func frontierStateOf(config activityConfig, state db.CommanderActivity, lists map[uint32][]*protobuf.KEYVALUE_P11, tables frontierData) frontierState {
	read := func(list uint32) map[uint32]uint32 {
		m := map[uint32]uint32{}
		for _, entry := range lists[list] {
			m[entry.GetKey()] = entry.GetValue()
		}
		return m
	}
	s := frontierState{
		exp: state.Data1, level: max(state.Data2, 1),
		places: read(frontierPlaces), starts: read(frontierPlaceStart), ships: read(frontierSlotShip), clocks: read(frontierSlotStart),
	}
	gold := read(frontierGold)
	s.gold = uint64(gold[1]) + uint64(gold[2])*townBillion
	if len(s.places) == 0 {
		start := uint32(0)
		if !config.Time.Start.IsZero() {
			start = uint32(config.Time.Start.Unix())
		}
		for _, id := range tables.levels[1].opened() {
			if row, ok := tables.places[id]; ok {
				s.places[row.Group], s.starts[row.Group] = id, start
			}
		}
	}
	return s
}

// limit is GetLimitGold: the level's gold_max.
func (s frontierState) limit(tables frontierData) uint64 {
	return tables.levels[s.level].GoldMax
}

// produced is what the worksites made since their starts
// (TownActivity:UpdateTotalGold): each one's gold_gain a second, raised by
// the type 2 worksites' (ten thousandths).
func (s frontierState) produced(tables frontierData, stamp uint32) uint64 {
	buff := uint64(0)
	for _, id := range s.places {
		if row := tables.places[id]; row.Type == frontierPlaceRatio {
			buff += row.GoldGain
		}
	}
	total := uint64(0)
	for group, id := range s.places {
		row := tables.places[id]
		if row.Type != frontierPlaceProduce || stamp <= s.starts[group] {
			continue
		}
		total += row.GoldGain * uint64(stamp-s.starts[group]) * (10000 + buff) / 10000
	}
	return total
}

// usable is GetTotalGold: the ingots settled and made, up to the cap.
func (s frontierState) usable(tables frontierData, stamp uint32) uint64 {
	return min(s.gold+s.produced(tables, stamp), s.limit(tables))
}

// settle is ResetAllPlace: what the worksites made goes to the settled
// ingots (AddGold, up to the cap) and their clocks start again.
func (s *frontierState) settle(tables frontierData, stamp uint32) {
	s.gold = min(s.gold+s.produced(tables, stamp), s.limit(tables))
	for group := range s.places {
		s.starts[group] = stamp
	}
}

// frontierInfo is the town as the client reads it (SC_11200).
func frontierInfo(config activityConfig, state db.CommanderActivity, info *protobuf.ACTIVITYINFO, lists map[uint32][]*protobuf.KEYVALUE_P11) {
	tables, err := frontierTables()
	if err != nil {
		return
	}
	s := frontierStateOf(config, state, lists, tables)
	kv := func(key, value uint32) *protobuf.KEYVALUE_P11 {
		return &protobuf.KEYVALUE_P11{Key: proto.Uint32(key), Value: proto.Uint32(value)}
	}
	var places, slots []*protobuf.KEYVALUE_P11
	for _, group := range slices.Sorted(maps.Keys(s.places)) {
		places = append(places, kv(s.places[group], s.starts[group]))
	}
	last := uint32(0)
	for slot := range s.ships {
		last = max(last, slot)
	}
	for slot := uint32(1); slot <= last; slot++ {
		slots = append(slots, kv(s.ships[slot], s.clocks[slot]))
	}
	info.Data1, info.Data2 = proto.Uint32(s.exp), proto.Uint32(s.level)
	info.Date1KeyValueList = []*protobuf.KEYVALUELIST_P11{
		{Key: proto.Uint32(1), ValueList: places},
		{Key: proto.Uint32(2), ValueList: slots},
		{Key: proto.Uint32(3), ValueList: []*protobuf.KEYVALUE_P11{
			kv(1, uint32(s.gold%townMillion)), kv(2, uint32(s.gold/townMillion%1000)), kv(3, uint32(s.gold/townBillion)),
		}},
	}
}

// loadFrontier reads the commander's town of config.
func (tx *Tx) loadFrontier(config activityConfig) (frontierData, db.CommanderActivity, frontierState, error) {
	tables, err := frontierTables()
	if err != nil {
		return tables, db.CommanderActivity{}, frontierState{}, err
	}
	state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
	if err != nil {
		return tables, state, frontierState{}, err
	}
	lists, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
	if err != nil {
		return tables, state, frontierState{}, err
	}
	return tables, state, frontierStateOf(config, state, lists[config.ID], tables), nil
}

// saveFrontier stores the town.
func (tx *Tx) saveFrontier(config activityConfig, state db.CommanderActivity, s frontierState) error {
	state.Data1, state.Data2 = s.exp, s.level
	if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
		return err
	}
	set := func(list, key, value uint32) error {
		return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, list, key, value)
	}
	for group, id := range s.places {
		if err := set(frontierPlaces, group, id); err != nil {
			return err
		}
		if err := set(frontierPlaceStart, group, s.starts[group]); err != nil {
			return err
		}
	}
	for slot, ship := range s.ships {
		if err := set(frontierSlotShip, slot, ship); err != nil {
			return err
		}
		if err := set(frontierSlotStart, slot, s.clocks[slot]); err != nil {
			return err
		}
	}
	if err := set(frontierGold, 1, uint32(s.gold%townBillion)); err != nil {
		return err
	}
	return set(frontierGold, 2, uint32(s.gold/townBillion))
}

// pushFrontier tells the client the town after the reply.
func (tx *Tx) pushFrontier(config activityConfig) error {
	state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
	if err != nil {
		return err
	}
	return tx.tellActivity(config, state, time.Now())
}

// addFrontierItem keeps a town's item as the client means it: Prosperity to
// data1, Ingots (a thousand each) to the ingots settled, up to the cap; with
// the town closed, a virtual item as before. It returns the count the drop
// must carry to the client: an Ingots drop goes in the town's own units (a
// thousand each), as the client shows count / 1000 and adds count
// (model/vo/drop.lua TransCase, virtual_type 28; TownActivity:AddGold): sent
// as is, a task's 100 Ingots read "Ingots x0".
func (tx *Tx) addFrontierItem(item, count uint32, now time.Time) (uint32, error) {
	config, open := runningOfType(frontierItems()[item], activityTypeFrontierTown, now)
	if !open {
		return count, tx.AddVirtualItem(item, count)
	}
	tables, state, s, err := tx.loadFrontier(config)
	if err != nil {
		return count, err
	}
	if tables.exp[item] != 0 {
		s.exp += count
		return count, tx.saveFrontier(config, state, s)
	}
	s.gold = min(s.gold+uint64(count)*frontierIngot, max(s.gold, s.limit(tables)))
	if err := tx.saveFrontier(config, state, s); err != nil {
		return count, err
	}
	return uint32(min(uint64(count)*frontierIngot, math.MaxUint32)), tx.pushFrontier(config)
}

// frontierOperation is the town's CS_11202.
func (game *Game) frontierOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	reply := &protobuf.SC_11203{Result: result(nil)}
	err := game.tx(ctx, client, func(tx *Tx) error {
		number, drops, err := tx.operateFrontier(config, req, time.Now())
		if err != nil {
			return err
		}
		reply.Number, reply.AwardList = number, drops
		return tx.grantDrops(drops)
	})
	if refused(err) {
		return game.refuseActivityOperation(client, req, config, true, err)
	}
	if err != nil {
		return err
	}
	return client.Send(reply)
}

// operateFrontier runs a town command: the reply's number and drops (which
// grantDrops adds to the town).
func (tx *Tx) operateFrontier(config activityConfig, req *protobuf.CS_11202, now time.Time) ([]uint32, []*protobuf.DROPINFO, error) {
	tables, state, s, err := tx.loadFrontier(config)
	if err != nil {
		return nil, nil, err
	}
	stamp := uint32(now.Unix())
	var number []uint32
	var drops []*protobuf.DROPINFO
	switch req.GetCmd() {
	case 1: // UPGRADE_TOWN
		level := tables.levels[s.level]
		next, ok := tables.levels[s.level+1]
		if !ok {
			return nil, nil, errFrontierTown
		}
		if s.exp < level.Exp || s.usable(tables, stamp) < level.Gold {
			return nil, nil, ErrNotEnough
		}
		s.settle(tables, stamp)
		s.gold -= min(s.gold, level.Gold)
		s.level++
		for _, id := range next.opened() {
			if row, ok := tables.places[id]; ok {
				s.places[row.Group], s.starts[row.Group] = id, stamp
			}
		}
		number = []uint32{stamp}
		tx.event(TaskEvent{SubType: TaskSubTownLevel, Count: s.level})
	case 2: // UPGRADE_PLACE
		row, ok := tables.places[req.GetArg1()]
		if !ok || s.places[row.Group] != req.GetArg1() || s.level < row.TownLevel {
			return nil, nil, errFrontierPlace
		}
		next := uint32(0)
		for id, other := range tables.places {
			if other.Group == row.Group && other.Level == row.Level+1 {
				next = id
			}
		}
		if next == 0 {
			return nil, nil, errFrontierPlace
		}
		if s.usable(tables, stamp) < row.Gold {
			return nil, nil, ErrNotEnough
		}
		s.settle(tables, stamp)
		s.gold -= min(s.gold, row.Gold)
		s.places[row.Group], s.starts[row.Group] = next, stamp
		number = []uint32{stamp}
		if item := frontierItemOf(tables.exp, config.ID); item != 0 && row.ExpDisplay > 0 {
			drops = []*protobuf.DROPINFO{dropInfo(dropTypeVItem, item, row.ExpDisplay)}
		}
		tx.event(TaskEvent{SubType: TaskSubTownPlace, Target: row.Group, Count: row.Level + 1})
	case 3: // CHANGE_SHIPS
		if err := tx.setFrontierSlots(&s, tables.levels[s.level].UnlockChara, req.GetKvargs1(), stamp); err != nil {
			return nil, nil, err
		}
	case 4: // CLICK_BUBBLE
		total := uint32(0)
		for _, slot := range req.GetArgList() {
			if s.ships[slot] == 0 || s.clocks[slot] == 0 || tables.interval == 0 {
				return nil, nil, errFrontierSlot
			}
			count := min((stamp-min(stamp, s.clocks[slot]))/tables.interval, tables.bubbles)
			if count == 0 {
				// motor: no bubble yet (a clock out of step): the time gathered
				// stays, the client gets its clock back
				number = append(number, s.clocks[slot])
				continue
			}
			// Inferred: activity_town_bubble read literally, its base (1500)
			// times each bubble's ratio by order (100, 90, 80 %), in ingots as
			// the game shows them: "a small amount of ingots"
			total += bubbleSum(tables.base, tables.ratios, count)
			s.clocks[slot] = stamp
			number = append(number, stamp)
		}
		if item := frontierItemOf(tables.gold, config.ID); item != 0 && total > 0 {
			drops = []*protobuf.DROPINFO{dropInfo(dropTypeVItem, item, total)}
		}
	case 5: // SETTLE_GOLD: the client reads number[2]
		s.settle(tables, stamp)
		number = []uint32{0, stamp}
	default:
		return nil, nil, errActivityUnhandled
	}
	if err := tx.saveFrontier(config, state, s); err != nil {
		return nil, nil, err
	}
	return number, drops, nil
}

// setFrontierSlots puts each ship of slots in its slot (0 empties it): slots
// the town's level opens, ships the commander has, not lent, none in two
// slots; a slot's clock starts with its first ship (TownBubbleSlot:ChangeShip).
func (tx *Tx) setFrontierSlots(s *frontierState, open uint32, slots []*protobuf.KVDATA, stamp uint32) error {
	for _, entry := range slots {
		slot, ship := entry.GetKey(), entry.GetValue()
		if slot < 1 || slot > open {
			return errFrontierSlot
		}
		if ship != 0 {
			if _, err := tx.GetShip(tx.ctx, db.GetShipParams{ID: ship, CommanderID: tx.commanderID}); errors.Is(err, sql.ErrNoRows) {
				return errFrontierSlot
			} else if err != nil {
				return err
			}
			if npcLoanOf(tx.commanderID, ship) != 0 {
				return errFrontierSlot
			}
		}
		s.ships[slot] = ship
		if s.clocks[slot] == 0 {
			s.clocks[slot] = stamp
		}
	}
	seen := map[uint32]bool{}
	for _, ship := range s.ships {
		if ship != 0 && seen[ship] {
			return errFrontierSlot
		}
		seen[ship] = true
	}
	return nil
}

// openFrontier is the town running at now, if any, with the commander's.
func openFrontier(ctx context.Context, queries *db.Queries, commanderID uint32, now time.Time) (frontierData, frontierState, bool, error) {
	tables, err := frontierTables()
	if err != nil {
		return tables, frontierState{}, false, nil
	}
	for _, config := range openActivities(now) {
		if config.Type != activityTypeFrontierTown {
			continue
		}
		state, err := activityState(ctx, queries, commanderID, config)
		if err != nil {
			return tables, frontierState{}, false, err
		}
		lists, err := activityKeyValues(ctx, queries, commanderID)
		if err != nil {
			return tables, frontierState{}, false, err
		}
		return tables, frontierStateOf(config, state, lists[config.ID], tables), true, nil
	}
	return tables, frontierState{}, false, nil
}

// frontierTaskProgress is the progress of the town's own tasks: its level
// (9002), a worksite's (9003, target_id its group) and, for "Submit N
// ingots" (1006 on the town's drop type), the ingots usable.
func frontierTaskProgress(ctx context.Context, queries *db.Queries, commanderID uint32, config taskConfig, now time.Time) (uint32, bool, error) {
	if config.SubType == taskSubVitem {
		if town, _ := frontierGoldTask(config); town == 0 {
			return 0, false, nil
		}
	}
	tables, s, open, err := openFrontier(ctx, queries, commanderID, now)
	return frontierProgressIn(config, tables, s, open, err, now)
}

// frontierProgressIn is frontierTaskProgress for a town already read
// (openFrontier's answer): a pass over many tasks reads it once.
func frontierProgressIn(config taskConfig, tables frontierData, s frontierState, open bool, err error, now time.Time) (uint32, bool, error) {
	if err != nil || !open {
		return 0, config.SubType != taskSubVitem, err
	}
	switch config.SubType {
	case TaskSubTownLevel:
		return s.level, true, nil
	case TaskSubTownPlace:
		for _, group := range gamedata.IDs(config.TargetID) {
			if id, ok := s.places[group]; ok {
				return tables.places[id].Level, true, nil
			}
		}
		return 0, true, nil
	case taskSubVitem:
		return uint32(min(s.usable(tables, uint32(now.Unix())), uint64(config.TargetNum))), true, nil
	}
	return 0, false, nil
}

// frontierGoldTask is the town whose ingots a sub type 1006 task hands in
// and how many, 0 when it isn't one.
func frontierGoldTask(config taskConfig) (uint32, uint64) {
	if config.SubType != taskSubVitem {
		return 0, 0
	}
	kinds, items := gamedata.IDs(config.TargetID), gamedata.IDs(config.TargetID2)
	if len(kinds) == 0 || len(items) == 0 {
		return 0, 0
	}
	town, ok := activityItemDrop(kinds[0])
	tables, err := frontierTables()
	if !ok || err != nil || tables.gold[items[0]] != town {
		return 0, 0
	}
	return town, uint64(config.TargetNum)
}

// spendFrontierGold takes a claimed task's ingots from the town
// (TownActivity:subVitemNumber, after the scene settled them).
func (tx *Tx) spendFrontierGold(town uint32, amount uint64, now time.Time) error {
	config, open := openActivity(town, now)
	if !open {
		return ErrNotEnough
	}
	tables, state, s, err := tx.loadFrontier(config)
	if err != nil {
		return err
	}
	s.settle(tables, uint32(now.Unix()))
	if s.gold < amount {
		return ErrNotEnough
	}
	s.gold -= amount
	return tx.saveFrontier(config, state, s)
}

// taskRepeats is Task:isCircle for an activity's task: claimed, it is open
// again. So is one of type 20.
func taskRepeats(config taskConfig) bool {
	if config.Type == taskTypeRepeatable {
		return true
	}
	if config.Type != taskTypeActivityRepeat {
		return false
	}
	switch config.SubType {
	case taskSubVitem, taskSubVitems, 20, 122:
		return true
	}
	return false
}

// frontierPioneerAffinity gives the ships of a won battle that are pioneers
// of the open town their extra affinity (activity_town_favor).
func (game *Game) frontierPioneerAffinity(ctx context.Context, commanderID uint32, ships *battleShips, win bool, now time.Time) error {
	if !win || len(ships.exps) == 0 {
		return nil
	}
	tables, s, open, err := openFrontier(ctx, game.DB.Queries, commanderID, now)
	if err != nil || !open || tables.favor == 0 {
		return err
	}
	for _, exp := range ships.exps {
		pioneer := false
		for _, ship := range s.ships {
			pioneer = pioneer || ship == exp.GetShipId()
		}
		if !pioneer {
			continue
		}
		exp.Intimacy = proto.Uint32(exp.GetIntimacy() + tables.favor)
		for i := range ships.updated {
			if ships.updated[i].ID == exp.GetShipId() {
				ships.updated[i].Intimacy = raiseIntimacy(ships.updated[i], tables.favor) // an oathed ship's goes over 100
			}
		}
	}
	return nil
}
