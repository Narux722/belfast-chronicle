package game

// The Springtide Inn (activity type 135, TOWN2): r11's 50434,
// ActivityConst.LiquorFloor_ACT_ID.
//
// What the client fixes [client: model/vo/activityvos/townactivity2.lua;
// model/vo/liquor/townworkplace2.lua, townbubbleslot2.lua; controller/command/
// activity/activitytownopcommand.lua; view/activity/liquorfloor/
// liquorfloormapscene.lua, liquorfloormapmediator.lua; model/vo/drop.lua
// (virtual_type 103 of a TOWN2); activity_town_2, activity_town_work_level_2]:
//   - date1_key_value_list: 1 the places (key the level row, value when it
//     started producing), 2 the parlor's slots in order (key the ship, value
//     when its bubbles started), 3 the coins stored (units, millions,
//     billions), 4 the Sycee (its first entry), 5 the coins ever earned (same
//     split); the client indexes a place of every group (GetLimitGold) and
//     each slot up to the parlor's count;
//   - a producing place (type 1) gives type_param coins a second since its
//     start, up to gold_time_limit seconds (OnStartTime); the warehouse (type
//     2) caps the coins usable (GetLimitGold: totalGold = min(stored, cap));
//     the parlor (type 3) opens type_param slots; the inn's level comes from
//     the coins ever earned against level_up_gold summed (TownLevel);
//   - a drop of the coin item (bubble_drop's, Old Coins 66011) adds to the
//     coins stored and earned, of the other item (Sycee 66012) to the Sycee:
//     the client adds them itself from award_list;
//   - CS_11202 cmd 2 raises a place (arg1 its level row): its town_level
//     reached, upgrade paid from the usable coins and the Sycee, the next row
//     of its group starting at number[1]; cmd 3 sets slots (kvargs1 {slot,
//     ship}; a slot's clock starts with its first ship); cmd 4 claims the
//     bubbles of the slots of arg_list (one an hour up to bubble[2][1],
//     their clocks start again at number); cmd 5 collects a place (arg1;
//     number {place, start}) and cmd 6 all of them (number the pairs), the
//     coins in award_list, refused with the warehouse full.
// What a bubble gives (bubbleCoins) and what raising a place does with its
// uncollected coins (cmd 2) have no source.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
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
	activityTypeTown2 = 135 // ACTIVITY_TYPE_TOWN2

	townPlaceProduce = 1 // TownWorkplace2.TYPE.NUMBER
	townPlaceStore   = 2 // TYPE.RATIO: the coins' cap
	townPlaceSlots   = 3 // TYPE.ROLE: the parlor's slots

	// the inn's state, kept as key-value lists (not sent as such)
	townPlaces     = 0xB0FF8701 // group -> level row
	townPlaceStart = 0xB0FF8702 // group -> start
	townSlotShip   = 0xB0FF8703 // slot -> ship
	townSlotStart  = 0xB0FF8704 // slot -> start
	townCoins      = 0xB0FF8705 // 1, 2: stored (low 9 digits, high); 3, 4: earned; 5: Sycee

	townMillion = 1_000_000
	townBillion = 1_000_000_000
)

var (
	errTownPlace = refusal{"not a place of the inn, at its top, or the inn's level too low", resultFailed}
	errTownFull  = refusal{"the warehouse is full, or nothing to collect", resultFailed}
	errTownSlot  = refusal{"not a slot of the parlor, a ship of the commander's, or a ship in two slots", resultFailed}
)

// activity_town_2 row
type townConfig struct {
	Bubble        []json.RawMessage `json:"bubble"`      // [[interval], [max, base, [ratio...]]]
	BubbleDrop    []json.RawMessage `json:"bubble_drop"` // [[type, item], ...]
	GoldTimeLimit uint32            `json:"gold_time_limit"`
	LevelUpGold   []uint64          `json:"level_up_gold"`
}

// activity_town_work_level_2 row
type townPlaceRow struct {
	Group     uint32     `json:"group"`
	Level     uint32     `json:"level"`
	Type      uint32     `json:"type"`
	TypeParam uint64     `json:"type_param"`
	Upgrade   [][]uint32 `json:"upgrade"` // [[8, item, count], ...]
	TownLevel uint32     `json:"town_level"`
}

var townTables = sync.OnceValues(func() (struct {
	configs map[uint32]townConfig
	places  map[uint32]townPlaceRow
}, error) {
	var tables struct {
		configs map[uint32]townConfig
		places  map[uint32]townPlaceRow
	}
	var err error
	if tables.configs, err = gamedata.Table[townConfig]("activity_town_2"); err != nil {
		return tables, err
	}
	tables.places, err = gamedata.Table[townPlaceRow]("activity_town_work_level_2")
	return tables, err
})

// bubbles are bubble's interval, most bubbles, base and ratios.
func (config townConfig) bubbles() (interval, most, base uint32, ratios []uint32) {
	if len(config.Bubble) < 2 {
		return 0, 0, 0, nil
	}
	var first []uint32
	_ = json.Unmarshal(config.Bubble[0], &first)
	if len(first) > 0 {
		interval = first[0]
	}
	var second []json.RawMessage
	_ = json.Unmarshal(config.Bubble[1], &second)
	if len(second) >= 3 {
		_ = json.Unmarshal(second[0], &most)
		_ = json.Unmarshal(second[1], &base)
		_ = json.Unmarshal(second[2], &ratios)
	}
	return interval, most, base, ratios
}

// bubbleCoins are the coins of count bubbles of one slot.
//
// Inferred: activity_town_2.bubble read literally, its base (3000) times each
// bubble's ratio by order (100, 90, 80, 70, 70, 70 %).
func (config townConfig) bubbleCoins(count uint32) uint32 {
	_, _, base, ratios := config.bubbles()
	return bubbleSum(base, ratios, count)
}

// bubbleSum is base times the ratios (in ten thousandths) of the first count
// bubbles.
func bubbleSum(base uint32, ratios []uint32, count uint32) uint32 {
	sum := uint32(0)
	for i := range min(int(count), len(ratios)) {
		sum += base * ratios[i] / 10000
	}
	return sum
}

// coinItem is bubble_drop's item: the inn's coins.
func (config townConfig) coinItem() uint32 {
	if len(config.BubbleDrop) == 0 {
		return 0
	}
	var drop []uint32
	_ = json.Unmarshal(config.BubbleDrop[0], &drop)
	if len(drop) < 2 {
		return 0
	}
	return drop[1]
}

// townLevel is TownActivity2:TownLevel, its edges included: the first level
// whose summed level_up_gold the coins earned don't reach; past the last,
// one more; exactly on the last, 0.
func (config townConfig) townLevel(earned uint64) uint32 {
	var sums []uint64
	total := uint64(0)
	for _, gold := range config.LevelUpGold {
		total += gold
		sums = append(sums, total)
	}
	if len(sums) == 0 {
		return 0
	}
	level := uint32(0)
	for i, sum := range sums {
		if earned < sum {
			level = uint32(i + 1)
			break
		}
	}
	if earned > sums[len(sums)-1] {
		level = uint32(len(sums) + 1)
	}
	return level
}

// townState is a commander's inn.
type townState struct {
	places, starts map[uint32]uint32 // by group
	ships, clocks  map[uint32]uint32 // by slot
	stored, earned uint64
	sycee          uint32
}

// townStateOf reads the inn; without places yet, each group at its first
// level, started with the activity.
func townStateOf(config activityConfig, lists map[uint32][]*protobuf.KEYVALUE_P11, rows map[uint32]townPlaceRow) townState {
	read := func(list uint32) map[uint32]uint32 {
		m := map[uint32]uint32{}
		for _, entry := range lists[list] {
			m[entry.GetKey()] = entry.GetValue()
		}
		return m
	}
	s := townState{places: read(townPlaces), starts: read(townPlaceStart), ships: read(townSlotShip), clocks: read(townSlotStart)}
	coins := read(townCoins)
	s.stored = uint64(coins[1]) + uint64(coins[2])*townBillion
	s.earned = uint64(coins[3]) + uint64(coins[4])*townBillion
	s.sycee = coins[5]
	if len(s.places) == 0 {
		start := uint32(0)
		if !config.Time.Start.IsZero() {
			start = uint32(config.Time.Start.Unix())
		}
		for id, row := range rows {
			if current, ok := s.places[row.Group]; !ok || row.Level < rows[current].Level {
				s.places[row.Group] = id
				s.starts[row.Group] = start
			}
		}
	}
	return s
}

// placeOf is the place of a type (the first group with one).
func (s townState) placeOf(kind uint32, rows map[uint32]townPlaceRow) townPlaceRow {
	for _, group := range slices.Sorted(maps.Keys(s.places)) {
		if row := rows[s.places[group]]; row.Type == kind {
			return row
		}
	}
	return townPlaceRow{}
}

// limit is GetLimitGold: the warehouse's type_param.
func (s townState) limit(rows map[uint32]townPlaceRow) uint64 {
	return s.placeOf(townPlaceStore, rows).TypeParam
}

// usable is GetGold / GetTotalGold: the coins stored up to the cap.
func (s townState) usable(rows map[uint32]townPlaceRow) uint64 {
	return min(s.stored, s.limit(rows))
}

// produced is a place's coins since its start (TownWorkplace2:OnStartTime).
func (s townState) produced(group uint32, config townConfig, rows map[uint32]townPlaceRow, now time.Time) uint64 {
	row := rows[s.places[group]]
	if row.Type != townPlaceProduce {
		return 0
	}
	elapsed := now.Unix() - int64(s.starts[group])
	if elapsed <= 0 {
		return 0
	}
	return row.TypeParam * uint64(min(elapsed, int64(config.GoldTimeLimit)))
}

// townInfo is the inn as the client reads it (SC_11200).
func townInfo(config activityConfig, info *protobuf.ACTIVITYINFO, lists map[uint32][]*protobuf.KEYVALUE_P11) {
	tables, err := townTables()
	if err != nil {
		return
	}
	s := townStateOf(config, lists, tables.places)
	kv := func(key, value uint32) *protobuf.KEYVALUE_P11 {
		return &protobuf.KEYVALUE_P11{Key: proto.Uint32(key), Value: proto.Uint32(value)}
	}
	split := func(gold uint64) []*protobuf.KEYVALUE_P11 {
		return []*protobuf.KEYVALUE_P11{kv(1, uint32(gold%townMillion)), kv(2, uint32(gold/townMillion%1000)), kv(3, uint32(gold/townBillion))}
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
	info.Date1KeyValueList = []*protobuf.KEYVALUELIST_P11{
		{Key: proto.Uint32(1), ValueList: places},
		{Key: proto.Uint32(2), ValueList: slots},
		{Key: proto.Uint32(3), ValueList: split(s.stored)},
		{Key: proto.Uint32(4), ValueList: []*protobuf.KEYVALUE_P11{kv(1, s.sycee)}},
		{Key: proto.Uint32(5), ValueList: split(s.earned)},
	}
}

// saveTown stores the inn.
func (tx *Tx) saveTown(config activityConfig, s townState) error {
	set := func(list, key, value uint32) error {
		return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, list, key, value)
	}
	for group, id := range s.places {
		if err := set(townPlaces, group, id); err != nil {
			return err
		}
		if err := set(townPlaceStart, group, s.starts[group]); err != nil {
			return err
		}
	}
	for slot, ship := range s.ships {
		if err := set(townSlotShip, slot, ship); err != nil {
			return err
		}
		if err := set(townSlotStart, slot, s.clocks[slot]); err != nil {
			return err
		}
	}
	for key, value := range map[uint32]uint32{
		1: uint32(s.stored % townBillion), 2: uint32(s.stored / townBillion),
		3: uint32(s.earned % townBillion), 4: uint32(s.earned / townBillion), 5: s.sycee,
	} {
		if err := set(townCoins, key, value); err != nil {
			return err
		}
	}
	return nil
}

// townCoinItems are the TOWN2 pages' virtual_type 103 items, by page.
var townCoinItems = sync.OnceValue(func() map[uint32]uint32 {
	items := map[uint32]uint32{}
	vitems, err := gamedata.Table[struct {
		VirtualType uint32 `json:"virtual_type"`
		LinkID      uint32 `json:"link_id"`
	}]("item_virtual_data_statistics")
	if err != nil {
		return items
	}
	tables, err := townTables()
	if err != nil {
		return items
	}
	for id, row := range vitems {
		if _, ok := tables.configs[row.LinkID]; ok && row.VirtualType == vitemTypeActivityPT {
			items[id] = row.LinkID
		}
	}
	return items
})

// addTownCoins keeps an inn item as the client adds it: the coins to the
// coins stored and earned, the other item to the Sycee; with the inn
// closed, a virtual item as before.
func (tx *Tx) addTownCoins(item, count uint32, now time.Time) error {
	config, open := openActivity(townCoinItems()[item], now)
	tables, err := townTables()
	if !open || err != nil {
		return tx.AddVirtualItem(item, count)
	}
	lists, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
	if err != nil {
		return err
	}
	s := townStateOf(config, lists[config.ID], tables.places)
	if item == tables.configs[config.ID].coinItem() {
		s.stored += uint64(count)
		s.earned += uint64(count)
	} else {
		s.sycee += count
	}
	return tx.saveTown(config, s)
}

// townOperation is the inn's CS_11202.
func (game *Game) townOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	reply := &protobuf.SC_11203{Result: result(nil)}
	err := game.tx(ctx, client, func(tx *Tx) error {
		number, drops, err := tx.operateTown(config, req, time.Now())
		if err != nil {
			return err
		}
		tx.questStateChanged() // the inn's level and its places' missions, 9008 and 9009 (questmore.go)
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

// operateTown runs an inn command: the reply's number and drops (the coins,
// which grantDrops adds to the inn).
func (tx *Tx) operateTown(config activityConfig, req *protobuf.CS_11202, now time.Time) ([]uint32, []*protobuf.DROPINFO, error) {
	tables, err := townTables()
	if err != nil {
		return nil, nil, err
	}
	rows, town := tables.places, tables.configs[config.ID]
	lists, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
	if err != nil {
		return nil, nil, err
	}
	s := townStateOf(config, lists[config.ID], rows)
	stamp := uint32(now.Unix())
	coins := func(n uint64) []*protobuf.DROPINFO {
		if n == 0 {
			return nil
		}
		return []*protobuf.DROPINFO{dropInfo(dropTypeVItem, town.coinItem(), uint32(min(n, uint64(^uint32(0)))))}
	}
	var number []uint32
	var drops []*protobuf.DROPINFO
	switch req.GetCmd() {
	case 2: // UPGRADE_PLACE
		row, ok := rows[req.GetArg1()]
		if !ok || s.places[row.Group] != req.GetArg1() || len(row.Upgrade) == 0 || row.TownLevel > town.townLevel(s.earned) {
			return nil, nil, errTownPlace
		}
		next := uint32(0)
		for id, other := range rows {
			if other.Group == row.Group && other.Level == row.Level+1 {
				next = id
			}
		}
		if next == 0 {
			return nil, nil, errTownPlace
		}
		cost := func(i int) uint64 {
			if i < len(row.Upgrade) && len(row.Upgrade[i]) >= 3 {
				return uint64(row.Upgrade[i][2])
			}
			return 0
		}
		if s.usable(rows) < cost(0) || uint64(s.sycee) < cost(1) {
			return nil, nil, ErrNotEnough
		}
		// Inferred: a raised place's coins are collected first, rather than lost
		// with the clock the client starts again
		drops = coins(s.produced(row.Group, town, rows, now))
		s.stored -= min(s.stored, cost(0))
		s.sycee -= uint32(cost(1))
		s.places[row.Group], s.starts[row.Group] = next, stamp
		number = []uint32{stamp}
	case 3: // CHANGE_SHIPS
		if err := tx.setTownSlots(&s, rows, req.GetKvargs1(), stamp); err != nil {
			return nil, nil, err
		}
	case 4: // CLICK_BUBBLE
		interval, most, _, _ := town.bubbles()
		total := uint64(0)
		for _, slot := range req.GetArgList() {
			if s.ships[slot] == 0 || s.clocks[slot] == 0 || interval == 0 {
				return nil, nil, errTownSlot
			}
			count := min(uint32(max(int64(stamp)-int64(s.clocks[slot]), 0))/interval, most)
			total += uint64(town.bubbleCoins(count))
			s.clocks[slot] = stamp
			number = append(number, stamp)
		}
		drops = coins(total)
	case 5, 6: // SETTLE_GOLD, ALL_GOLD
		if s.stored >= s.limit(rows) {
			return nil, nil, errTownFull
		}
		groups := slices.Sorted(maps.Keys(s.places))
		if req.GetCmd() == 5 {
			row, ok := rows[req.GetArg1()]
			if !ok || s.places[row.Group] != req.GetArg1() {
				return nil, nil, errTownPlace
			}
			groups = []uint32{row.Group}
		}
		total := uint64(0)
		for _, group := range groups {
			produced := s.produced(group, town, rows, now)
			if produced == 0 {
				continue
			}
			total += produced
			s.starts[group] = stamp
			number = append(number, s.places[group], stamp)
		}
		if total == 0 {
			if req.GetCmd() == 6 {
				// "Collect Old Coins" is always lit and sends this whenever
				// the inn isn't full: with nothing to collect the client
				// takes an empty answer as such, and shows a refusal as
				// "Invalid Input." That the official server answers it so is
				// inferred.
				return nil, nil, nil
			}
			return nil, nil, errTownFull
		}
		drops = coins(total)
	default:
		return nil, nil, errActivityUnhandled
	}
	if err := tx.saveTown(config, s); err != nil {
		return nil, nil, err
	}
	return number, drops, nil
}

// setTownSlots puts each ship of slots in its slot (0 empties it): slots of
// the parlor, ships the commander has, not lent, none in two slots; a slot's
// clock starts with its first ship (TownBubbleSlot2:ChangeShip).
func (tx *Tx) setTownSlots(s *townState, rows map[uint32]townPlaceRow, slots []*protobuf.KVDATA, stamp uint32) error {
	open := uint32(s.placeOf(townPlaceSlots, rows).TypeParam)
	for _, entry := range slots {
		slot, ship := entry.GetKey(), entry.GetValue()
		if slot < 1 || slot > open {
			return errTownSlot
		}
		if ship != 0 {
			if _, err := tx.GetShip(tx.ctx, db.GetShipParams{ID: ship, CommanderID: tx.commanderID}); errors.Is(err, sql.ErrNoRows) {
				return errTownSlot
			} else if err != nil {
				return err
			}
			if npcLoanOf(tx.commanderID, ship) != 0 {
				return errTownSlot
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
			return errTownSlot
		}
		seen[ship] = true
	}
	return nil
}
