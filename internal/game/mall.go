package game

// The Luxury Bay mall (activity type 140, MALL): r14's 50602,
// "The Opulent! The Glamorous! Luxury Bay!".
//
// What the client fixes [client: model/vo/activityvos/mallactivity.lua;
// model/vo/mall/*; view/activity/mall/* (mallscene, mallorderlayer,
// mallstafflayer, mallawardlayer), util/mallutil.lua; controller/command/
// activity/activitymallopcommand.lua; model/vo/drop.lua (virtual_type 103 of
// a MALL); activity_mall_template, _level, _staff_template, _custom_order;
// gameset activity_mall_profit_factor]:
//   - ACTIVITYINFO.mall holds the level, the gold (up to 999,999,999), the
//     round, the order in hand (its staff, start, the orders done), the story
//     points touched, the staff (id, template, attributes), the floors' staff
//     and the last round (balance, income by floor id); the client builds
//     every floor of activity_mall_template, locked under need_mall_level;
//   - the gold item (config_data[1]) adds to the gold and any other item of
//     the mall is a Manjuu whose count is its own id (AddStaff(tid, count));
//     the client adds both itself from award_list;
//   - a floor's round income is floor_basic_profit at the mall's level times
//     the factor of its rank (activity_mall_profit_factor: S 1.2, A 1, B 0.8,
//     closed 0); the rank compares the floor staff's attributes, summed, with
//     floor_target's bases at that level, the attributes with a base and a
//     top only (MallUtil.GetFloorRank: 0 closed, from 1.5 S, from 1 A, else
//     B); the income comes as the gold item in award_list and number is
//     [level, income of floor 1, 2...];
//   - a level is reached when every condition of upgrade_task holds (rounds,
//     orders done, the last round's income, a floor's last income); the
//     new level is number[1] of cmd 2 and 3;
//   - CS_11202 cmd 1 starts an order (arg1; unlock_lv and unlock_time
//     reached, none in hand; arg_list the staff, order_need's count and
//     attribute sums; order_cost_gold paid; number[1] its start), cmd 2
//     completes it (cost_time passed; order_reward_show), cmd 3 runs a round
//     (refused once the PT page's last open target is in reach, mallscene),
//     cmd 4 puts arg1 gold in the PT page (its resource, config_data[2]),
//     cmd 6 touches a story point of the levels reached, cmd 7 sets the
//     floors' staff (arg_list: every open floor's slots in order), cmd 8
//     gives a Manjuu's attributes (number: index, value pairs).
// The six Manjuu of config_data[3] are the staff a commander starts with:
// no screen reads them, and without staff no order can start. How a
// Manjuu's attributes are rolled has no source (rollMallStaff).

import (
	"context"
	"encoding/json"
	"maps"
	"math"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	activityTypeMall = 140 // ACTIVITY_TYPE_MALL
	mallMaxGold      = 999_999_999

	// the mall's state, kept as key-value lists (not sent as such)
	mallFields      = 0xB0FF8C01 // the fields below
	mallOrderStaff  = 0xB0FF8C02 // slot -> staff of the order in hand
	mallOrdersDone  = 0xB0FF8C03 // order -> 1
	mallStories     = 0xB0FF8C04 // point -> 1
	mallStaff       = 0xB0FF8C05 // staff -> template
	mallStaffAttrs  = 0xB0FF8C06 // staff*4 + attribute -> value
	mallFloorStaff  = 0xB0FF8C07 // floor*16 + slot -> staff
	mallFloorIncome = 0xB0FF8C08 // floor -> last income
)

// mallFields keys
const (
	mallFieldStarted = iota + 1
	mallFieldLevel
	mallFieldGold
	mallFieldRound
	mallFieldOrder
	mallFieldOrderStart
	mallFieldNextStaff
	mallFieldBalance
)

var (
	errMallOrder = refusal{"not an order to start or complete now", resultFailed}
	errMallStaff = refusal{"not the commander's free staff, or not enough of them", resultFailed}
	errMallRound = refusal{"the PT page's last open target is in reach", resultFailed}
	errMallPoint = refusal{"not a story point of the levels reached", resultFailed}
)

// activity_mall_template row: a floor
type mallFloorRow struct {
	NeedStaffCount   uint32            `json:"need_staff_count"`
	NeedMallLevel    uint32            `json:"need_mall_level"`
	FloorBasicProfit []json.RawMessage `json:"floor_basic_profit"` // [[lo, hi], [type, id, income]]
	FloorTarget      []json.RawMessage `json:"floor_target"`       // [[lo, hi], [[base, top] by attribute]]
}

// activity_mall_level row
type mallLevelRow struct {
	Lv          uint32            `json:"lv"`
	UpgradeTask []json.RawMessage `json:"upgrade_task"` // [kind, [args]]
	UnlockParam json.RawMessage   `json:"unlock_param"` // {"story_id": [...]}
}

// activity_mall_staff_template row
type mallStaffRow struct {
	Attr [][]uint32 `json:"attr"` // [lo, hi] by attribute
}

// activity_mall_custom_order row
type mallOrderRow struct {
	OrderNeed       []uint32        `json:"order_need"` // [staff, attribute sums...]
	OrderCostGold   uint32          `json:"order_cost_gold"`
	OrderCostShow   json.RawMessage `json:"order_cost_show"`
	OrderRewardShow [][]uint32      `json:"order_reward_show"`
	CostTime        uint32          `json:"cost_time"`
	UnlockLv        uint32          `json:"unlock_lv"`
	UnlockTime      uint32          `json:"unlock_time"`
}

type mallTablesT struct {
	floors  map[uint32]mallFloorRow
	levels  map[uint32]mallLevelRow // by lv
	staff   map[uint32]mallStaffRow
	orders  map[uint32]mallOrderRow
	factors map[uint32]float64 // rank -> factor
}

var mallTables = sync.OnceValues(func() (mallTablesT, error) {
	var t mallTablesT
	var err error
	if t.floors, err = gamedata.Table[mallFloorRow]("activity_mall_template"); err != nil {
		return t, err
	}
	levels, err := gamedata.Table[mallLevelRow]("activity_mall_level")
	if err != nil {
		return t, err
	}
	t.levels = map[uint32]mallLevelRow{}
	for _, row := range levels {
		t.levels[row.Lv] = row
	}
	if t.staff, err = gamedata.Table[mallStaffRow]("activity_mall_staff_template"); err != nil {
		return t, err
	}
	if t.orders, err = gamedata.Table[mallOrderRow]("activity_mall_custom_order"); err != nil {
		return t, err
	}
	var factors [][]float64
	if err := gamedata.GamesetDescription("activity_mall_profit_factor", &factors); err != nil {
		return t, err
	}
	t.factors = map[uint32]float64{}
	for _, f := range factors {
		if len(f) == 2 {
			t.factors[uint32(f[0])] = f[1]
		}
	}
	return t, nil
})

// mallRanges reads a [[lo, hi], value] list at level: the value of the
// range holding it.
func mallRanges(entries []json.RawMessage, level uint32, value any) bool {
	for _, raw := range entries {
		var pair []json.RawMessage
		if json.Unmarshal(raw, &pair) != nil || len(pair) != 2 {
			continue
		}
		var span []uint32
		if json.Unmarshal(pair[0], &span) != nil || len(span) != 2 || level < span[0] || level > span[1] {
			continue
		}
		return json.Unmarshal(pair[1], value) == nil
	}
	return false
}

// mallFloorRanks (MallUtil.FLOOR_RANK)
const (
	mallRankS     = 1
	mallRankA     = 2
	mallRankB     = 3
	mallRankClose = 4
)

// mallFloorRank is MallUtil.GetFloorRank of the staff's attributes against
// the floor's targets at level (the attributes with a base and a top).
func mallFloorRank(floor mallFloorRow, level uint32, attrs [][]uint32) uint32 {
	var targets [][]uint32
	mallRanges(floor.FloorTarget, level, &targets)
	cur, base := 0.0, 0.0
	for i, target := range targets {
		if len(target) < 2 || target[0] == 0 || target[1] == 0 {
			continue
		}
		base += float64(target[0])
		for _, staff := range attrs {
			if i < len(staff) {
				cur += float64(staff[i])
			}
		}
	}
	ratio := cur / base
	switch {
	case ratio <= 0:
		return mallRankClose
	case ratio >= 1.5:
		return mallRankS
	case ratio >= 1:
		return mallRankA
	}
	return mallRankB
}

// mallFloorIncome is a floor's round income: its base income at level times
// its rank's factor.
func (t mallTablesT) floorIncome(floor mallFloorRow, level uint32, attrs [][]uint32) uint32 {
	var profit []uint32
	if !mallRanges(floor.FloorBasicProfit, level, &profit) || len(profit) < 3 {
		return 0
	}
	return uint32(math.Round(float64(profit[2]) * t.factors[mallFloorRank(floor, level, attrs)]))
}

// mallState is a commander's mall.
type mallState struct {
	fields  map[uint32]uint32
	order   []uint32 // the order's staff
	done    []uint32 // orders done
	stories []uint32
	staff   map[uint32]uint32   // id -> template
	attrs   map[uint32][]uint32 // id -> attributes
	floors  map[uint32][]uint32 // floor -> staff by slot
	income  map[uint32]uint32   // floor -> last income
}

func (s mallState) level() uint32 { return max(s.fields[mallFieldLevel], 1) }

// mallStateOf reads the mall; a new commander starts at level 1 with the
// Manjuu of config_data[3] (ids 1 to 6).
func mallStateOf(config activityConfig, lists map[uint32][]*protobuf.KEYVALUE_P11, t mallTablesT) mallState {
	read := func(list uint32) map[uint32]uint32 {
		m := map[uint32]uint32{}
		for _, entry := range lists[list] {
			m[entry.GetKey()] = entry.GetValue()
		}
		return m
	}
	s := mallState{fields: read(mallFields), staff: read(mallStaff), income: read(mallFloorIncome), attrs: map[uint32][]uint32{}, floors: map[uint32][]uint32{}}
	for _, slot := range slices.Sorted(maps.Keys(read(mallOrderStaff))) {
		if id := read(mallOrderStaff)[slot]; id != 0 {
			s.order = append(s.order, id)
		}
	}
	for id, v := range read(mallOrdersDone) {
		if v != 0 {
			s.done = append(s.done, id)
		}
	}
	for id, v := range read(mallStories) {
		if v != 0 {
			s.stories = append(s.stories, id)
		}
	}
	slices.Sort(s.done)
	slices.Sort(s.stories)
	for key, value := range read(mallStaffAttrs) {
		id, i := key/4, key%4
		for len(s.attrs[id]) < int(i) {
			s.attrs[id] = append(s.attrs[id], 0)
		}
		s.attrs[id][i-1] = value
	}
	for key, id := range read(mallFloorStaff) {
		floor, slot := key/16, key%16
		for len(s.floors[floor]) < int(slot) {
			s.floors[floor] = append(s.floors[floor], 0)
		}
		s.floors[floor][slot-1] = id
	}
	if s.fields[mallFieldStarted] == 0 {
		s.fields[mallFieldStarted], s.fields[mallFieldLevel] = 1, 1
		var data []json.RawMessage
		_ = json.Unmarshal(config.ConfigData, &data)
		if len(data) >= 3 {
			for i, tid := range gamedata.IDs(data[2]) {
				s.staff[uint32(i+1)] = tid
			}
		}
		s.fields[mallFieldNextStaff] = uint32(len(s.staff) + 1)
	}
	return s
}

// busy is whether a Manjuu works in the order or on a floor.
func (s mallState) busy(id uint32) bool {
	if slices.Contains(s.order, id) {
		return true
	}
	for _, staff := range s.floors {
		if slices.Contains(staff, id) {
			return true
		}
	}
	return false
}

// save stores the mall.
func (tx *Tx) saveMall(config activityConfig, s mallState) error {
	set := func(list, key, value uint32) error {
		return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, list, key, value)
	}
	for key, value := range s.fields {
		if err := set(mallFields, key, value); err != nil {
			return err
		}
	}
	for slot := range uint32(8) {
		id := uint32(0)
		if int(slot) < len(s.order) {
			id = s.order[slot]
		}
		if err := set(mallOrderStaff, slot+1, id); err != nil {
			return err
		}
	}
	for _, id := range s.done {
		if err := set(mallOrdersDone, id, 1); err != nil {
			return err
		}
	}
	for _, id := range s.stories {
		if err := set(mallStories, id, 1); err != nil {
			return err
		}
	}
	for id, tid := range s.staff {
		if err := set(mallStaff, id, tid); err != nil {
			return err
		}
	}
	for id, attrs := range s.attrs {
		for i, value := range attrs {
			if err := set(mallStaffAttrs, id*4+uint32(i+1), value); err != nil {
				return err
			}
		}
	}
	for floor, staff := range s.floors {
		for i, id := range staff {
			if err := set(mallFloorStaff, floor*16+uint32(i+1), id); err != nil {
				return err
			}
		}
	}
	for floor, income := range s.income {
		if err := set(mallFloorIncome, floor, income); err != nil {
			return err
		}
	}
	return nil
}

// mallInfo is the mall as the client reads it (ACTIVITYINFO.mall); the
// client builds every floor itself and reads mall unchecked.
func mallInfo(config activityConfig, info *protobuf.ACTIVITYINFO, lists map[uint32][]*protobuf.KEYVALUE_P11) {
	t, err := mallTables()
	if err != nil {
		return
	}
	s := mallStateOf(config, lists, t)
	mall := &protobuf.PB_ACTIVITY_MALL{
		Level: proto.Uint32(s.level()), Gold: proto.Uint32(s.fields[mallFieldGold]), Round: proto.Uint32(s.fields[mallFieldRound]),
		Order: &protobuf.PB_ORDER{
			CurOrder: proto.Uint32(s.fields[mallFieldOrder]), ActiveTime: proto.Uint32(s.fields[mallFieldOrderStart]),
			EmployeeList: s.order, FinishOrderList: s.done,
		},
		StoryList: s.stories,
		LastRound: &protobuf.PB_LAST_ROUND{Balance: proto.Uint32(s.fields[mallFieldBalance])},
	}
	for _, id := range slices.Sorted(maps.Keys(s.staff)) {
		employee := &protobuf.PB_EMPLOYEE{Id: proto.Uint32(id), Tid: proto.Uint32(s.staff[id])}
		for i, value := range s.attrs[id] {
			employee.AttrList = append(employee.AttrList, &protobuf.KEYVALUE_P11{Key: proto.Uint32(uint32(i + 1)), Value: proto.Uint32(value)})
		}
		mall.EmployeeList = append(mall.EmployeeList, employee)
	}
	floors := slices.Sorted(maps.Keys(t.floors))
	for _, id := range floors {
		mall.LastRound.FloorIncome = append(mall.LastRound.FloorIncome, s.income[id])
		if s.level() >= t.floors[id].NeedMallLevel {
			mall.FloorList = append(mall.FloorList, &protobuf.PB_FLOOR{Id: proto.Uint32(id), EmployeeList: s.floors[id]})
		}
	}
	info.Mall = mall
}

// mallGoldItem is config_data[1]; mallPTResource config_data[2].
func mallConfigData(config activityConfig) (gold, pt uint32) {
	var data []json.RawMessage
	_ = json.Unmarshal(config.ConfigData, &data)
	if len(data) >= 2 {
		_ = json.Unmarshal(data[0], &gold)
		_ = json.Unmarshal(data[1], &pt)
	}
	return gold, pt
}

// mallItems are the MALL pages' virtual_type 103 items, by page.
var mallItems = sync.OnceValue(func() map[uint32]uint32 {
	items := map[uint32]uint32{}
	vitems, err := gamedata.Table[struct {
		VirtualType uint32 `json:"virtual_type"`
		LinkID      uint32 `json:"link_id"`
	}]("item_virtual_data_statistics")
	if err != nil {
		return items
	}
	for id, row := range vitems {
		if config, ok := activityConfigs[row.LinkID]; ok && config.Type == activityTypeMall && row.VirtualType == vitemTypeActivityPT {
			items[id] = row.LinkID
		}
	}
	return items
})

// vitemRandomManjuu is the Random Manjuu of Luxury Bay's points page (3 to a
// milestone): a placeholder without a link, which the client can't add. The
// server gives the Manjuu drawn.
const vitemRandomManjuu = 65988

// randomManjuu draws count Manjuu for the mall, no two alike, among those
// nobody starts with (config_data[3]). How the official server weighs them
// has no source: each is as likely. The number is left for addMallItem, as
// it is the Manjuu's own id.
func randomManjuu(count uint32) []*protobuf.DROPINFO {
	var pool []uint32
	for item, page := range mallItems() {
		var data []json.RawMessage
		_ = json.Unmarshal(activityConfigs[page].ConfigData, &data)
		gold, _ := mallConfigData(activityConfigs[page])
		if item != gold && len(data) >= 3 && !slices.Contains(gamedata.IDs(data[2]), item) {
			pool = append(pool, item)
		}
	}
	slices.Sort(pool)
	rand.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
	var drops []*protobuf.DROPINFO
	for _, item := range pool[:min(int(count), len(pool))] {
		drops = append(drops, dropInfo(dropTypeVItem, item, 0))
	}
	return drops
}

// addMallItem keeps a mall item as the client adds it: the gold item to
// the gold (up to its top), a Manjuu with count as its id (a new id when
// that one is taken); with the mall closed, a virtual item as before. It
// returns the count the client is to read: a Manjuu's is the id it got.
func (tx *Tx) addMallItem(item, count uint32, now time.Time) (uint32, error) {
	config, open := openActivity(mallItems()[item], now)
	t, err := mallTables()
	if !open || err != nil {
		count = max(count, 1)
		return count, tx.AddVirtualItem(item, count)
	}
	lists, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
	if err != nil {
		return count, err
	}
	s := mallStateOf(config, lists[config.ID], t)
	if gold, _ := mallConfigData(config); item == gold {
		s.fields[mallFieldGold] = uint32(min(uint64(s.fields[mallFieldGold])+uint64(count), mallMaxGold))
	} else {
		id := count
		if _, taken := s.staff[id]; taken || id == 0 {
			id = s.fields[mallFieldNextStaff]
		}
		s.staff[id] = item
		s.fields[mallFieldNextStaff] = max(s.fields[mallFieldNextStaff], id+1)
		count = id
	}
	return count, tx.saveMall(config, s)
}

// mallLevelUp raises the level while every condition of upgrade_task holds.
func (s *mallState) levelUp(t mallTablesT) {
	for {
		row, ok := t.levels[s.level()]
		if _, next := t.levels[s.level()+1]; !ok || !next || len(row.UpgradeTask) == 0 {
			return
		}
		for _, raw := range row.UpgradeTask {
			var cond []json.RawMessage
			_ = json.Unmarshal(raw, &cond)
			var kind uint32
			var args []uint32
			if len(cond) < 2 || json.Unmarshal(cond[0], &kind) != nil || json.Unmarshal(cond[1], &args) != nil || len(args) == 0 {
				return
			}
			have, need := uint32(0), args[0]
			switch kind {
			case 1: // ROUND
				have = s.fields[mallFieldRound]
			case 2: // ROUND_INCOME
				for _, income := range s.income {
					have += income
				}
			case 3: // ORDER
				have = uint32(len(s.done))
			case 4: // FLOOR_INCOME
				if len(args) < 2 {
					return
				}
				have, need = s.income[args[0]], args[1]
			}
			if have < need {
				return
			}
		}
		s.fields[mallFieldLevel] = s.level() + 1
	}
}

// mallOperation is the mall's CS_11202.
func (game *Game) mallOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	reply := &protobuf.SC_11203{Result: result(nil)}
	err := game.tx(ctx, client, func(tx *Tx) error {
		number, drops, err := tx.operateMall(config, req, time.Now())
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

// operateMall runs a mall command: the reply's number and drops (which
// grantDrops adds to the mall).
func (tx *Tx) operateMall(config activityConfig, req *protobuf.CS_11202, now time.Time) ([]uint32, []*protobuf.DROPINFO, error) {
	t, err := mallTables()
	if err != nil {
		return nil, nil, err
	}
	lists, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
	if err != nil {
		return nil, nil, err
	}
	s := mallStateOf(config, lists[config.ID], t)
	goldItem, ptResource := mallConfigData(config)
	stamp := uint32(now.Unix())
	var number []uint32
	var drops []*protobuf.DROPINFO
	switch req.GetCmd() {
	case 1: // START_ORDER
		order, ok := t.orders[req.GetArg1()]
		if !ok || s.fields[mallFieldOrder] != 0 || slices.Contains(s.done, req.GetArg1()) || s.level() < order.UnlockLv || activityDayIndex(config, now) < int(order.UnlockTime) {
			return nil, nil, errMallOrder
		}
		staff := req.GetArgList()
		if len(order.OrderNeed) == 0 || uint32(len(staff)) < order.OrderNeed[0] {
			return nil, nil, errMallStaff
		}
		sums := make([]uint32, max(len(order.OrderNeed)-1, 0))
		for i, id := range staff {
			if _, ok := s.staff[id]; !ok || s.busy(id) || slices.Contains(staff[:i], id) {
				return nil, nil, errMallStaff
			}
			for j := range sums {
				if j < len(s.attrs[id]) {
					sums[j] += s.attrs[id][j]
				}
			}
		}
		for j, need := range order.OrderNeed[1:] {
			if sums[j] < need {
				return nil, nil, errMallStaff
			}
		}
		if s.fields[mallFieldGold] < order.OrderCostGold {
			return nil, nil, ErrNotEnough
		}
		for _, cost := range configDrops(mallCostShow(order)) {
			if err := tx.spendDrop(cost); err != nil {
				return nil, nil, err
			}
		}
		s.fields[mallFieldGold] -= order.OrderCostGold
		s.fields[mallFieldOrder], s.fields[mallFieldOrderStart] = req.GetArg1(), stamp
		s.order = slices.Clone(staff)
		number = []uint32{stamp}
	case 2: // COMPLETE_ORDER
		order, ok := t.orders[req.GetArg1()]
		if !ok || s.fields[mallFieldOrder] != req.GetArg1() || stamp < s.fields[mallFieldOrderStart]+order.CostTime {
			return nil, nil, errMallOrder
		}
		s.done = append(s.done, req.GetArg1())
		s.fields[mallFieldOrder], s.fields[mallFieldOrderStart], s.order = 0, 0, nil
		next := s.fields[mallFieldNextStaff]
		for _, reward := range order.OrderRewardShow {
			if len(reward) < 3 {
				continue
			}
			count := reward[2]
			if reward[0] == dropTypeVItem && reward[1] != goldItem && mallItems()[reward[1]] == config.ID {
				count, next = next, next+1 // a Manjuu: its own id
			}
			drops = append(drops, dropInfo(reward[0], reward[1], count))
		}
		s.levelUp(t)
		number = []uint32{s.level()}
	case 3: // SETTLE_ROUND
		if err := tx.mallRoundAllowed(config, s, now); err != nil {
			return nil, nil, err
		}
		level := s.level()
		total := uint32(0)
		number = []uint32{0}
		for _, id := range slices.Sorted(maps.Keys(t.floors)) {
			income := uint32(0)
			if level >= t.floors[id].NeedMallLevel {
				var attrs [][]uint32
				for _, staff := range s.floors[id] {
					if staff != 0 {
						attrs = append(attrs, s.attrs[staff])
					}
				}
				income = t.floorIncome(t.floors[id], level, attrs)
			}
			s.income[id] = income
			total += income
			number = append(number, income)
		}
		s.fields[mallFieldRound]++
		s.fields[mallFieldBalance] = uint32(min(uint64(s.fields[mallFieldGold])+uint64(total), mallMaxGold))
		s.levelUp(t)
		number[0] = s.level()
		if total > 0 {
			drops = []*protobuf.DROPINFO{dropInfo(dropTypeVItem, goldItem, total)}
		}
	case 4: // INPUT_GOLD
		if req.GetArg1() == 0 || req.GetArg1() > s.fields[mallFieldGold] {
			return nil, nil, ErrNotEnough
		}
		s.fields[mallFieldGold] -= req.GetArg1()
		drops = []*protobuf.DROPINFO{dropInfo(dropTypeResource, ptResource, req.GetArg1())}
	case 6: // TRIGGER_POINT
		if slices.Contains(s.stories, req.GetArg1()) || !slices.Contains(t.unlockedStories(s.level()), req.GetArg1()) {
			return nil, nil, errMallPoint
		}
		s.stories = append(s.stories, req.GetArg1())
	case 7: // SET_FLOOR_STAFF
		if err := s.setFloors(t, req.GetArgList()); err != nil {
			return nil, nil, err
		}
	case 8: // GET_STAFF_DATA
		tid, ok := s.staff[req.GetArg1()]
		if !ok {
			return nil, nil, errMallStaff
		}
		if len(s.attrs[req.GetArg1()]) == 0 {
			s.attrs[req.GetArg1()] = rollMallStaff(t.staff[tid].Attr)
		}
		for i, value := range s.attrs[req.GetArg1()] {
			number = append(number, uint32(i+1), value)
		}
	default:
		return nil, nil, errActivityUnhandled
	}
	if err := tx.saveMall(config, s); err != nil {
		return nil, nil, err
	}
	return number, drops, nil
}

// mallCostShow is order_cost_show as drops ({} none).
func mallCostShow(order mallOrderRow) [][]uint32 {
	var costs [][]uint32
	_ = json.Unmarshal(order.OrderCostShow, &costs)
	return costs
}

// spendDrop takes a cost: a resource or a bag item.
func (tx *Tx) spendDrop(cost *protobuf.DROPINFO) error {
	switch cost.GetType() {
	case dropTypeResource:
		return tx.SpendResource(cost.GetId(), cost.GetNumber())
	case dropTypeItem:
		return tx.SpendItem(cost.GetId(), cost.GetNumber())
	}
	return errMallOrder
}

// unlockedStories are the story points of the levels reached
// (MallLevel:GetUnlockStoryIds).
func (t mallTablesT) unlockedStories(level uint32) []uint32 {
	var ids []uint32
	for lv := uint32(1); lv <= level; lv++ {
		var param struct {
			StoryID []uint32 `json:"story_id"`
		}
		_ = json.Unmarshal(t.levels[lv].UnlockParam, &param)
		ids = append(ids, param.StoryID...)
	}
	return ids
}

// setFloors puts staff on the open floors: arg_list is every open floor's
// slots, floors by id; the commander's Manjuu, not in the order, each once.
func (s *mallState) setFloors(t mallTablesT, list []uint32) error {
	floors := map[uint32][]uint32{}
	at := 0
	for _, id := range slices.Sorted(maps.Keys(t.floors)) {
		floor := t.floors[id]
		if s.level() < floor.NeedMallLevel {
			continue
		}
		if at+int(floor.NeedStaffCount) > len(list) {
			return errMallStaff
		}
		floors[id] = slices.Clone(list[at : at+int(floor.NeedStaffCount)])
		at += int(floor.NeedStaffCount)
	}
	if at != len(list) {
		return errMallStaff
	}
	seen := map[uint32]bool{}
	for _, staff := range floors {
		for _, id := range staff {
			if id == 0 {
				continue
			}
			if _, ok := s.staff[id]; !ok || seen[id] || slices.Contains(s.order, id) {
				return errMallStaff
			}
			seen[id] = true
		}
	}
	for id := range t.floors {
		if staff, ok := floors[id]; ok {
			s.floors[id] = staff
		}
	}
	return nil
}

// mallRoundAllowed is mallscene's start button: no round once the gold and
// the PT earned reach the PT page's last open target while a target is
// still locked.
func (tx *Tx) mallRoundAllowed(config activityConfig, s mallState, now time.Time) error {
	pt, ok := activityConfigs[config.ConfigID]
	tables := eventPages()
	if !ok || tables == nil {
		return nil
	}
	row, ok := tables.pts[pt.ConfigID]
	if !ok || len(row.Target) == 0 {
		return nil
	}
	state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, pt)
	if err != nil {
		return err
	}
	earned, err := ptTotal(tx.ctx, tx.Queries, tx.commanderID, state, row)
	if err != nil {
		return err
	}
	for i := range row.Target {
		if ptUnlocked(row, state, i, now) {
			continue
		}
		// the first target is locked: the client compares with nothing
		if i == 0 {
			return nil
		}
		if row.Target[i-1] <= earned+s.fields[mallFieldGold] {
			return errMallRound
		}
		return nil
	}
	return nil
}

// rollMallStaff is a Manjuu's attributes, each within its [lo, hi] of
// activity_mall_staff_template.attr.
//
// Inferred: that they are drawn evenly; no source says how.
func rollMallStaff(ranges [][]uint32) []uint32 {
	attrs := make([]uint32, len(ranges))
	for i, r := range ranges {
		if len(r) == 2 && r[1] >= r[0] {
			attrs[i] = r[0] + rand.Uint32N(r[1]-r[0]+1)
		}
	}
	return attrs
}
