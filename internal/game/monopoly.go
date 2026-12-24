package game

// The Monopoly board (activity type 51, MONOPOLY): 4933
// (Yume's Journey, board 4001-4018, MonopolyWorldScene, opened from the Grid
// Academy) and 51111 (Scorching Summer Wavechasers, board 7001-7011,
// MonopolyCar2026Scene, opened from the Rapid Seaside page).
//
// What the client fixes [client: controller/command/activity/
// monopolyopcommand.lua; view/main/monopolyworldscene.lua; view/activity/
// subpages/monopolyworld/monopolyworldgame.lua, monopolycar2024/*,
// monopolycar2026/*; corepage/rapidseaside/rapidseasidemonopolypage.lua;
// model/vo/activity.lua; activity_event_monopoly, _map and _event; gameset
// MONOPOLY_AWARD_LIST]:
//   - the state: data1 when the rolls start counting, data2 the cell (1-based
//     in the board's map order, 1 the start), data3 the steps left, data4 the
//     event waiting on the cell; data1_list [extra rolls, rolls used, laps + 1,
//     the ship picked, auto, the lap award claimed], data2_list [roll awards
//     earned, claimed, closed], data3_list the ships picked, data4_list the
//     dialogues read. The pages index data1_list[1..3], data2_list[1..2] and
//     the cell unchecked (laps are data1_list[3] - 1, the board's cell
//     data2): a new commander starts on cell 1 at lap 1;
//   - rolls left: ceil((now - data1) / 86400) * daily_time + data1_list[1] -
//     data1_list[2];
//   - SC_11203.number is [steps left, data4, the cells walked...]; a walk
//     through cell 1 is a lap (data1_list[3] + 1, and a ship to pick again:
//     data1_list[4] 0);
//   - cmd 1 rolls (the dice the pages show go from 1 to 6), 2 walks the steps,
//     3 runs the cell's event (its drop, go_forward n cells, reroll), 4 claims
//     a roll award (reward_time rolls each), 5 claims the last bonus once
//     drop_times[1] rolls are used (data2_list[3] says it is), 6 picks a ship of ship_reward
//     (one picked waits until all are), 7 auto (after 10 rolls), 8 marks a
//     dialogue read, 9 claims a lap award (the laps of gameset
//     MONOPOLY_AWARD_LIST, the drops sum_lap_reward_show shows for them).
//
// Ying Swei's Spring Travels (4232, board 3002-3018, Monopoly3thRePage) names
// no roll award: its button counts the ones earned and opens the red envelopes,
// so each is an envelope of the event ("for every 5 explorations, you will
// obtain a Red Envelope" [wiki EN, Happy Lunar New Year 2022]).
//
// What the official server decides without a source is the layer's
// the roll, which event a
// cell holds, what a server drop id gives, what passing the start and each
// lap give. Off, the board refuses to roll.

import (
	"context"
	"encoding/json"
	"slices"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	activityTypeMonopoly = 51 // ACTIVITY_TYPE_MONOPOLY

	// the lists the ACTIVITYINFO row has no column for, kept as key-value
	// lists (not sent as such): data2_list by index, data3_list and
	// data4_list as keys
	monopolyAwardList    = 0xB0FF3302
	monopolyPickList     = 0xB0FF3303
	monopolyDialogueList = 0xB0FF3304

	monopolyAutoRolls = 10 // EnableAuto: useCount < 10 refuses
)

// data1_list indexes (0-based)
const (
	monopolyExtraRolls = iota
	monopolyUsedRolls
	monopolyLaps // laps + 1
	monopolyShip
	monopolyAuto
	monopolyLapAward
	monopolyListLen
)

var (
	errMonopolyNoRoll   = refusal{"no roll left", resultFailed}
	errMonopolyBusy     = refusal{"steps or an event are pending", resultFailed}
	errMonopolyIdle     = refusal{"no steps or event pending", resultFailed}
	errMonopolyNoDice   = refusal{"no roll: the board's rules are off (local monopoly.json)", resultFailed}
	errMonopolyBadArg   = refusal{"not a ship, dialogue, lap award or roll award of the board", resultFailed}
	errMonopolyNoConfig = refusal{"no activity_event_monopoly row", resultFailed}
)

// activity_event_monopoly row
type monopolyConfig struct {
	DailyTime        uint32          `json:"daily_time"`
	RewardTime       uint32          `json:"reward_time"`
	EffectiveTimes   uint32          `json:"effective_times"`
	DropTimes        []uint32        `json:"drop_times"` // [rolls, server drop id] of the last bonus, or none
	Map              []uint32        `json:"map"`
	Reward           json.RawMessage `json:"reward"`              // server drop ids
	RewardExtra      json.RawMessage `json:"reward_extra"`        // server drop ids
	ShipReward       json.RawMessage `json:"ship_reward"`         // [[ship, drop id], ...] or ""
	ShipDialog       json.RawMessage `json:"ship_dialog"`         // [[ship, [[kind, [dialogue, ...]], ...]], ...] or ""
	SumLapRewardShow json.RawMessage `json:"sum_lap_reward_show"` // [[type, id, count], ...] or ""
}

// activity_event_monopoly_map row: a cell
type monopolyCell struct {
	Icon string `json:"icon"`
	Type uint32 `json:"type"` // 1 the start
}

// activity_event_monopoly_event row
type monopolyEvent struct {
	Drop   uint32          `json:"drop"`   // a server drop id, 0 none
	Effect json.RawMessage `json:"effect"` // ["go_forward", n], ["reroll"] or none
}

var monopolyTables = sync.OnceValues(func() (struct {
	configs map[uint32]monopolyConfig
	cells   map[uint32]monopolyCell
	events  map[uint32]monopolyEvent
}, error) {
	var tables struct {
		configs map[uint32]monopolyConfig
		cells   map[uint32]monopolyCell
		events  map[uint32]monopolyEvent
	}
	var err error
	if tables.configs, err = gamedata.Table[monopolyConfig]("activity_event_monopoly"); err != nil {
		return tables, err
	}
	if tables.cells, err = gamedata.Table[monopolyCell]("activity_event_monopoly_map"); err != nil {
		return tables, err
	}
	tables.events, err = gamedata.Table[monopolyEvent]("activity_event_monopoly_event")
	return tables, err
})

// board is the cells in walking order (the pages sort them by id).
func (config monopolyConfig) board() []uint32 {
	cells := slices.Clone(config.Map)
	slices.Sort(cells)
	return cells
}

// ships are the ships the board lets pick, with the drop id of each.
func (config monopolyConfig) ships() ([]uint32, map[uint32]uint32) {
	var pairs [][]uint32
	_ = json.Unmarshal(config.ShipReward, &pairs)
	var ships []uint32
	drops := map[uint32]uint32{}
	for _, pair := range pairs {
		if len(pair) == 2 {
			ships = append(ships, pair[0])
			drops[pair[0]] = pair[1]
		}
	}
	return ships, drops
}

// dialogues are the dialogue ids of ship_dialog.
func (config monopolyConfig) dialogues() []uint32 {
	var ships [][2]json.RawMessage
	_ = json.Unmarshal(config.ShipDialog, &ships)
	var ids []uint32
	for _, ship := range ships {
		var kinds [][2]json.RawMessage
		_ = json.Unmarshal(ship[1], &kinds)
		for _, kind := range kinds {
			ids = append(ids, gamedata.IDs(kind[1])...)
		}
	}
	return ids
}

// lapAward is the drop of a lap award (cmd 9): the lap's place in gameset
// MONOPOLY_AWARD_LIST ({3, 6, 9} without it, as the page reads it) picks
// sum_lap_reward_show's entry.
func (config monopolyConfig) lapAward(lap uint32) ([]uint32, bool) {
	laps := []uint32{3, 6, 9}
	var set []uint32
	if gamedata.GamesetDescription("MONOPOLY_AWARD_LIST", &set) == nil && len(set) > 0 {
		laps = set
	}
	at := slices.Index(laps, lap)
	var shown [][]uint32
	_ = json.Unmarshal(config.SumLapRewardShow, &shown)
	if at < 0 || at >= len(shown) || len(shown[at]) < 3 {
		return nil, false
	}
	return shown[at], true
}

// monopolyLapsInOrder are the boards whose page claims its lap awards in
// order (MonopolyCar2024Page, UpdateTurnAwards: arg1 is the claimed count
// + 1, given at that many laps, sum_lap_reward_show[arg1]; data1_list[6]
// the count claimed), not by the laps of gameset MONOPOLY_AWARD_LIST.
var monopolyLapsInOrder = sync.OnceValue(func() map[uint32]bool {
	rows, err := gamedata.Table[struct {
		Type     uint32          `json:"type"`
		PageInfo json.RawMessage `json:"page_info"`
	}]("activity_template")
	ids := map[uint32]bool{}
	if err != nil {
		return ids
	}
	for id, row := range rows {
		var page struct {
			ClassName string `json:"class_name"`
		}
		if row.Type == activityTypeMonopoly && json.Unmarshal(row.PageInfo, &page) == nil && page.ClassName == "MonopolyCar2024Page" {
			ids[id] = true
		}
	}
	return ids
})

// lapAwardAt is the lap award at place n of sum_lap_reward_show, the next
// after the claimed ones.
func (config monopolyConfig) lapAwardAt(n, claimed uint32) ([]uint32, bool) {
	var shown [][]uint32
	_ = json.Unmarshal(config.SumLapRewardShow, &shown)
	if n != claimed+1 || n < 1 || int(n) > len(shown) || len(shown[n-1]) < 3 {
		return nil, false
	}
	return shown[n-1], true
}

// effect is an event's effect: its name and its number.
func (event monopolyEvent) effect() (string, uint32) {
	var parts []json.RawMessage
	if json.Unmarshal(event.Effect, &parts) != nil || len(parts) == 0 {
		return "", 0
	}
	var name string
	_ = json.Unmarshal(parts[0], &name)
	var n uint32
	if len(parts) > 1 {
		_ = json.Unmarshal(parts[1], &n)
	}
	return name, n
}

// monopolyState is a commander's board: the activity row and the lists
// kept aside.
type monopolyState struct {
	db.CommanderActivity
	awards    [3]uint32 // data2_list
	picked    []uint32  // data3_list
	dialogues []uint32  // data4_list
}

// normalize makes a board the pages can index: a new commander's (all
// zeros) counts its rolls from the activity's start, on cell 1 at lap 1;
// every data1_list entry is there.
func (s *monopolyState) normalize(config activityConfig) {
	if s.Data1 == 0 && !config.Time.Start.IsZero() {
		s.Data1 = uint32(config.Time.Start.Unix())
	}
	s.Data1 = monopolyRollStartExt(config.ConfigID, s.Data1, time.Now()) // motor: an extension point (motor_ext.go)
	if s.Data2 == 0 {
		s.Data2 = 1
	}
	for len(s.Data1List) < monopolyListLen {
		s.Data1List = append(s.Data1List, 0)
	}
	if s.Data1List[monopolyLaps] == 0 {
		s.Data1List[monopolyLaps] = 1
	}
	s.Data1List[monopolyUsedRolls] = monopolyUsedRollsExt(*s, config, time.Now()) // motor: an extension point (motor_ext.go)
}

// monopolyStateOf reads a commander's board from its row and lists.
func monopolyStateOf(row db.CommanderActivity, config activityConfig, lists map[uint32][]*protobuf.KEYVALUE_P11) monopolyState {
	s := monopolyState{CommanderActivity: row}
	s.Data1List = slices.Clone(row.Data1List)
	s.normalize(config)
	for _, entry := range lists[monopolyAwardList] {
		if key := entry.GetKey(); key >= 1 && key <= 3 {
			s.awards[key-1] = entry.GetValue()
		}
	}
	for _, entry := range lists[monopolyPickList] {
		if entry.GetValue() != 0 {
			s.picked = append(s.picked, entry.GetKey())
		}
	}
	for _, entry := range lists[monopolyDialogueList] {
		if entry.GetValue() != 0 {
			s.dialogues = append(s.dialogues, entry.GetKey())
		}
	}
	slices.Sort(s.picked)
	slices.Sort(s.dialogues)
	return s
}

// monopolyInfo is the board as the pages read it (SC_11200).
func monopolyInfo(config activityConfig, state db.CommanderActivity, info *protobuf.ACTIVITYINFO, lists map[uint32][]*protobuf.KEYVALUE_P11) {
	s := monopolyStateOf(state, config, lists)
	info.Data1, info.Data2 = &s.Data1, &s.Data2
	info.Data1List = s.Data1List
	info.Data2List = s.awards[:]
	info.Data3List = s.picked
	info.Data4List = s.dialogues
}

// rollsLeft is the client's count of the rolls left at now.
func (s monopolyState) rollsLeft(config monopolyConfig, now time.Time) int64 {
	elapsed := now.Unix() - int64(s.Data1)
	days := elapsed / 86400
	if elapsed%86400 > 0 {
		days++
	}
	return days*int64(config.DailyTime) + int64(s.Data1List[monopolyExtraRolls]) - int64(s.Data1List[monopolyUsedRolls])
}

// walk moves steps cells forward from the board's cell, through cell 1 to
// the end: the cells walked, and whether one was the start (a lap).
func (s *monopolyState) walk(board []uint32, steps uint32) ([]uint32, bool) {
	var path []uint32
	lap := false
	cell := s.Data2
	for range steps {
		cell++
		if int(cell) > len(board) {
			cell = 1
		}
		path = append(path, cell)
		lap = lap || cell == 1
	}
	if len(path) > 0 {
		s.Data2 = cell
	}
	if lap {
		s.Data1List[monopolyLaps]++
		s.Data1List[monopolyShip] = 0
	}
	return path, lap
}

// monopolyMove is what a walk leaves: the cells walked and what passing the
// start gave.
type monopolyMove struct {
	path  []uint32
	drops []*protobuf.DROPINFO
}

// arrive walks steps cells and sets the event of the cell reached; passing
// the start gives the layer's start and lap drops.
func (s *monopolyState) arrive(config activityConfig, row monopolyConfig, cells map[uint32]monopolyCell, steps uint32, move *monopolyMove) {
	board := row.board()
	path, lap := s.walk(board, steps)
	move.path = append(move.path, path...)
	if lap {
		move.drops = append(move.drops, monopolyLapDropsExt(config.ConfigID, s.Data1List[monopolyLaps]-1)...) // motor: an extension point (motor_ext.go), what the start and the lap give
	}
	s.Data4 = 0
	if len(path) > 0 {
		s.Data4 = monopolyCellEventExt(config.ConfigID, cells[board[s.Data2-1]].Icon) // motor: an extension point (motor_ext.go), the event a cell holds
	}
}

// monopolyOperation is the board's CS_11202.
func (game *Game) monopolyOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	now := time.Now()
	reply := &protobuf.SC_11203{Result: result(nil)}
	err := game.tx(ctx, client, func(tx *Tx) error {
		number, drops, err := tx.operateMonopoly(config, req.GetCmd(), req.GetArg1(), now)
		if err != nil {
			return err
		}
		tx.questStateChanged() // motor: the laps' tasks, 109 (questmore.go)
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

// operateMonopoly runs a board command: the reply's number and drops.
func (tx *Tx) operateMonopoly(config activityConfig, cmd, arg uint32, now time.Time) ([]uint32, []*protobuf.DROPINFO, error) {
	tables, err := monopolyTables()
	if err != nil {
		return nil, nil, err
	}
	row, ok := tables.configs[config.ConfigID]
	if !ok {
		return nil, nil, errMonopolyNoConfig
	}
	stored, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
	if err != nil {
		return nil, nil, err
	}
	lists, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
	if err != nil {
		return nil, nil, err
	}
	s := monopolyStateOf(stored, config, lists[config.ID])
	var move monopolyMove
	var drops []*protobuf.DROPINFO
	switch cmd {
	case 1: // MONOPOLY_OP_THROW
		if s.Data3 > 0 || s.Data4 > 0 {
			return nil, nil, errMonopolyBusy
		}
		if s.rollsLeft(row, now) <= 0 {
			return nil, nil, errMonopolyNoRoll
		}
		roll, ok := monopolyRollExt() // motor: an extension point (motor_ext.go), the roll
		if !ok {
			return nil, nil, errMonopolyNoDice
		}
		s.Data3 = roll
		s.Data1List[monopolyUsedRolls]++
		s.awards[0] = 0
		if row.RewardTime > 0 {
			used := s.Data1List[monopolyUsedRolls]
			if row.EffectiveTimes != 0 {
				used = min(used, row.EffectiveTimes)
			}
			s.awards[0] = used / row.RewardTime
			if rewards := gamedata.IDs(row.Reward); len(rewards) == 0 && len(row.DropTimes) > 0 && s.Data1List[monopolyUsedRolls] == used && used%row.RewardTime == 0 {
				if envelope := openRedPacketItem(now); envelope != 0 {
					drops = mergeDrop(drops, dropTypeVItem, envelope, 1)
				}
			}
		}
	case 2: // MONOPOLY_OP_MOVE
		if s.Data3 == 0 || s.Data4 > 0 {
			return nil, nil, errMonopolyIdle
		}
		steps := s.Data3
		s.Data3 = 0
		s.arrive(config, row, tables.cells, steps, &move)
	case 3: // MONOPOLY_OP_TRIGGER
		if s.Data4 == 0 {
			return nil, nil, errMonopolyIdle
		}
		event := tables.events[s.Data4]
		s.Data4 = 0
		if event.Drop != 0 {
			drops = append(drops, monopolyDropsExt(event.Drop)...) // motor: an extension point (motor_ext.go), what a server drop id gives
		}
		switch name, n := event.effect(); name {
		case "go_forward":
			s.arrive(config, row, tables.cells, n, &move)
		case "reroll":
			roll, ok := monopolyRollExt() // motor: an extension point (motor_ext.go), the roll
			if !ok {
				return nil, nil, errMonopolyNoDice
			}
			s.Data3 = roll
		}
	case 4: // MONOPOLY_OP_AWARD
		if s.awards[0] <= s.awards[1] {
			return nil, nil, errMonopolyBadArg
		}
		at := int(s.awards[1])
		s.awards[1]++
		rewards, extra := gamedata.IDs(row.Reward), gamedata.IDs(row.RewardExtra)
		drop := uint32(0)
		if at < len(rewards) {
			drop = rewards[at]
		} else if len(extra) > 0 {
			drop = extra[(at-len(rewards))%len(extra)] // inferred: in turn (wiki JP: from the 8th on, one of the five)
		} else if envelope := openRedPacketItem(now); envelope != 0 { // the board of 2020 has none: a red envelope [W EN: "for every 5 dice rolls you use, you will obtain a Red Envelope"]
			drops = mergeDrop(drops, dropTypeVItem, envelope, 1)
		}
		drops = append(drops, monopolyDropsExt(drop)...) // motor: an extension point (motor_ext.go), what a server drop id gives
	case 5: // MONOPOLY_OP_LAST
		if len(row.DropTimes) < 2 || s.Data1List[monopolyUsedRolls] < row.DropTimes[0] || s.awards[2] != 0 {
			return nil, nil, errMonopolyBadArg
		}
		s.awards[2] = 1
		drops = append(drops, monopolyDropsExt(row.DropTimes[1])...) // motor: an extension point (motor_ext.go), what a server drop id gives
	case 6: // MONOPOLY_OP_PICK
		ships, shipDrops := row.ships()
		if !slices.Contains(ships, arg) || (len(s.picked) < len(ships) && slices.Contains(s.picked, arg)) {
			return nil, nil, errMonopolyBadArg
		}
		s.Data1List[monopolyShip] = arg
		if !slices.Contains(s.picked, arg) {
			s.picked = append(s.picked, arg)
			drops = append(drops, monopolyDropsExt(shipDrops[arg])...) // motor: an extension point (motor_ext.go), what a server drop id gives
		}
	case 7: // MONOPOLY_OP_AUTO
		if arg > 1 || (arg == 1 && s.Data1List[monopolyUsedRolls] < monopolyAutoRolls) {
			return nil, nil, errMonopolyBadArg
		}
		s.Data1List[monopolyAuto] = arg
	case 8: // MONOPOLY_OP_DIALOGUE
		if !slices.Contains(row.dialogues(), arg) {
			return nil, nil, errMonopolyBadArg
		}
		if !slices.Contains(s.dialogues, arg) {
			s.dialogues = append(s.dialogues, arg)
		}
	case 9: // MONOPOLY_OP_ROUND_AWD
		award, ok := row.lapAward(arg)
		if monopolyLapsInOrder()[config.ID] {
			award, ok = row.lapAwardAt(arg, s.Data1List[monopolyLapAward])
		}
		if !ok || s.Data1List[monopolyLaps]-1 < arg || s.Data1List[monopolyLapAward] >= arg {
			return nil, nil, errMonopolyBadArg
		}
		s.Data1List[monopolyLapAward] = arg
		drops = append(drops, dropInfo(award[0], award[1], award[2]))
	default:
		return nil, nil, errActivityUnhandled
	}
	if err := tx.saveMonopoly(config, s); err != nil {
		return nil, nil, err
	}
	number := append([]uint32{s.Data3, s.Data4}, move.path...)
	return number, append(drops, move.drops...), nil
}

// boardDice are the extra rolls given as a prize (virtual_type 9), by item: their
// board's activity (link_id).
var boardDice = sync.OnceValue(func() map[uint32]uint32 {
	dice := map[uint32]uint32{}
	virtual, err := gamedata.Table[struct {
		VirtualType uint32 `json:"virtual_type"`
		LinkID      uint32 `json:"link_id"`
	}]("item_virtual_data_statistics")
	if err != nil {
		return dice
	}
	for id, row := range virtual {
		if row.VirtualType == 9 {
			dice[id] = row.LinkID
		}
	}
	return dice
})

// addBoardRolls gives count extra rolls to the open board of item, as the client
// adds them to its data1_list [client: model/vo/drop.lua, virtual_type 9].
// Without its board open they are for nothing.
func (tx *Tx) addBoardRolls(item, count uint32, now time.Time) error {
	config, open := runningOfType(boardDice()[item], activityTypeMonopoly, now)
	if !open {
		return nil
	}
	state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
	if err != nil {
		return err
	}
	board := monopolyStateOf(state, config, nil)
	board.Data1List[monopolyExtraRolls] += count
	board.CommanderID, board.ActivityID = tx.commanderID, config.ID
	return tx.SaveActivity(tx.ctx, db.SaveActivityParams(board.CommanderActivity))
}

// saveMonopoly stores the board: the row and the lists aside.
func (tx *Tx) saveMonopoly(config activityConfig, s monopolyState) error {
	s.CommanderID, s.ActivityID = tx.commanderID, config.ID
	if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(s.CommanderActivity)); err != nil {
		return err
	}
	for i, value := range s.awards {
		if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, monopolyAwardList, uint32(i+1), value); err != nil {
			return err
		}
	}
	for _, ship := range s.picked {
		if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, monopolyPickList, ship, 1); err != nil {
			return err
		}
	}
	for _, dialogue := range s.dialogues {
		if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, monopolyDialogueList, dialogue, 1); err != nil {
			return err
		}
	}
	return nil
}
