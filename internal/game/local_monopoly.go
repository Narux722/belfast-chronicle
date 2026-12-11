//go:build !core

package game

// The Monopoly board's rules without a source (local, 2026-12-01).
// The engine runs the board as the client
// does (monopoly.go); what the official server decides is chosen here:
//   - the roll: uniform within "roll" (the wikis: 1 to 6);
//   - the event of a cell reached: uniform among the board's events listed
//     for the cell's icon (every Monopoly page reads icon_2 as coins and
//     icon_5 as oil); a cell without a list holds none;
//   - what a server drop id gives ("drops"): the events' drop, ship_reward's
//     and reward's. r13's board says it in its events' stories ("You
//     received 100 Coins!"); r02's has no text, its amounts follow r13's
//     (the wikis only say "a small amount");
//   - passing the start ("start", the wikis: a small amount of coins) and
//     each lap ("laps", Yume's Journey: the five Dyna furniture in the order
//     the page shows them and 150-300 Arclight Crystals, wiki EN).
// Off, the board refuses to roll. Read the first time the board is used.
//
// data/<region>/server/monopoly.json:
//
//	{"enabled": true, "roll": [1, 6],
//	 "boards": {"<config_id>": {"cells": {"icon_2": [401, ...]},
//	   "start": [[1, 1, 100]], "laps": [[[5, 84180, 1], [1, 359, 150]], ...]}},
//	 "drops": {"<drop id>": [[type, id, count], ...]}}

import (
	"fmt"
	"math/rand/v2"
	"strconv"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

type monopolyBoardRules struct {
	Cells map[string][]uint32 `json:"cells"`
	Start [][]uint32          `json:"start"`
	Laps  [][][]uint32        `json:"laps"`
	// MaxDays: the official event's length; the rolls count no more days
	// (the rotation keeps a board open for months: 3 a day without end)
	MaxDays uint32 `json:"max_days"`
}

type monopolyRules struct {
	Enabled bool                          `json:"enabled"`
	Roll    [2]uint32                     `json:"roll"`
	Boards  map[string]monopolyBoardRules `json:"boards"`
	Drops   map[string][][]uint32         `json:"drops"`
}

// monopolyLayer is monopoly.json, nil when off (no file, enabled false, no
// roll or an error in it: logged).
var monopolyLayer = sync.OnceValue(func() *monopolyRules {
	raw, err := gamedata.ServerFile("monopoly.json")
	if err != nil || raw == nil {
		return nil
	}
	var config monopolyRules
	if err := gamedata.DecodeStrict(raw, &config); err != nil {
		logger.WithFields("Monopoly").Warn(fmt.Sprintf("monopoly.json: %v (the board refuses to roll)", err))
		return nil
	}
	if !config.Enabled {
		logger.WithFields("Monopoly").Info("board rules: off (the board refuses to roll)")
		return nil
	}
	if config.Roll[0] == 0 || config.Roll[1] < config.Roll[0] {
		logger.WithFields("Monopoly").Warn("monopoly.json: no roll range (the board refuses to roll)")
		return nil
	}
	logger.WithFields("Monopoly").Info(fmt.Sprintf("board rules: on (roll %d-%d, %d boards, %d drops)", config.Roll[0], config.Roll[1], len(config.Boards), len(config.Drops)))
	return &config
})

// localMonopolyRoll is a roll, false when this layer is off.
func localMonopolyRoll() (uint32, bool) {
	config := monopolyLayer()
	if config == nil {
		return 0, false
	}
	return config.Roll[0] + rand.Uint32N(config.Roll[1]-config.Roll[0]+1), true
}

// localMonopolyEvent is the event a board's cell of that icon holds, 0 none.
func localMonopolyEvent(board uint32, icon string) uint32 {
	config := monopolyLayer()
	if config == nil {
		return 0
	}
	events := config.Boards[strconv.FormatUint(uint64(board), 10)].Cells[icon]
	if len(events) == 0 {
		return 0
	}
	return events[rand.IntN(len(events))]
}

// localMonopolyDrops is what a server drop id gives.
func localMonopolyDrops(drop uint32) []*protobuf.DROPINFO {
	config := monopolyLayer()
	if config == nil || drop == 0 {
		return nil
	}
	return configDrops(config.Drops[strconv.FormatUint(uint64(drop), 10)])
}

// localMonopolyStart is what passing a board's start gives, lap the lap it
// completes (from 1).
func localMonopolyStart(board, lap uint32) []*protobuf.DROPINFO {
	config := monopolyLayer()
	if config == nil {
		return nil
	}
	rules := config.Boards[strconv.FormatUint(uint64(board), 10)]
	drops := configDrops(rules.Start)
	if lap >= 1 && int(lap) <= len(rules.Laps) {
		drops = append(drops, configDrops(rules.Laps[lap-1])...)
	}
	return drops
}

// localMonopolyRollStart is when a board's rolls count from: with the
// board's max_days, no earlier than (max_days - 1) days and a second ago, so the page's
// ceil((now - data1) / 86400) * daily_time stops at max_days days of rolls.
func localMonopolyRollStart(board, start uint32, now time.Time) uint32 {
	config := monopolyLayer()
	if config == nil {
		return start
	}
	days := config.Boards[strconv.FormatUint(uint64(board), 10)].MaxDays
	if days == 0 {
		return start
	}
	if from := now.Unix() - int64(days-1)*86400 - 1; from > int64(start) {
		return uint32(from)
	}
	return start
}

// localMonopolyUsedRolls keeps the rolls used within what the board's days
// give: with max_days the page counts at most max_days days of rolls, and a
// board played before its max_days was set (r06, 2026-12-06: 51 rolls used,
// 42 given) showed a negative count ("Remaining: -9 attempts").
// The rolls over that are dropped from the count: 0 left.
func localMonopolyUsedRolls(s monopolyState, config activityConfig, now time.Time) uint32 {
	used := s.Data1List[monopolyUsedRolls]
	layer := monopolyLayer()
	if layer == nil || layer.Boards[strconv.FormatUint(uint64(config.ConfigID), 10)].MaxDays == 0 {
		return used
	}
	tables, err := monopolyTables()
	if err != nil {
		return used
	}
	board, ok := tables.configs[config.ConfigID]
	if !ok {
		return used
	}
	if left := s.rollsLeft(board, now); left < 0 {
		return used - uint32(-left)
	}
	return used
}

// The layer comes in through the engine's extension points.
func init() {
	monopolyRollStartExt = localMonopolyRollStart
	monopolyUsedRollsExt = localMonopolyUsedRolls
	monopolyLapDropsExt = localMonopolyStart
	monopolyCellEventExt = localMonopolyEvent
	monopolyRollExt = localMonopolyRoll
	monopolyDropsExt = localMonopolyDrops
}
