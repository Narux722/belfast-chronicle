//go:build !core

package game

// The Springtide Inn's rules without a source (local).
// The engine runs the inn as the client does
// (town2.go); what the official server decides is chosen here:
//   - a bubble gives the coins of activity_town_2's bubble, read literally:
//     its base (3000) times its ratio by order (100, 90, 80, 70, 70, 70 %),
//     six bubbles 14,400 coins;
//   - raising a place first collects its uncollected coins (in the same
//     reply's award_list), instead of losing them with the clock the client
//     starts again.
// The frontier town (type 116, frontiertown.go) has the same gap:
//   - a pioneer's bubble gives the ingots of gameset activity_town_bubble,
//     read the same way: its base (1500) times its ratio by order (100, 90,
//     80 %), three bubbles 4,050 Ingots ("a small amount of ingots"). No
//     source says what the official gave; the choice of 2026-12-04
//     is the reading closest to it, and that is this one, in Ingots as the
//     game shows them: with 9 pioneers about 8,100 an hour, near 10 % of the
//     town's top production (79,200 an hour, as the community reports it);
//     in thousandths a bubble would give 1 or 2 Ingots and its 90/80 % would
//     change nothing.
// Off, bubbles give nothing and a raise drops the place's coins. Read the
// first time the inn or the town is used.
//
// data/<region>/server/town.json:
//
//	{"enabled": true, "bubble_coins": true, "collect_on_upgrade": true}

import (
	"encoding/json"
	"fmt"
	"sync"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

type townRules struct {
	Enabled          bool `json:"enabled"`
	BubbleCoins      bool `json:"bubble_coins"`
	CollectOnUpgrade bool `json:"collect_on_upgrade"`
}

// townLayer is town.json, nil when off (no file, enabled false or an error
// in it: logged).
var townLayer = sync.OnceValue(func() *townRules {
	raw, err := gamedata.ServerFile("town.json")
	if err != nil || raw == nil {
		return nil
	}
	var config townRules
	if err := gamedata.DecodeStrict(raw, &config); err != nil {
		logger.WithFields("Town").Warn(fmt.Sprintf("town.json: %v (bubbles give nothing, a raise drops the coins)", err))
		return nil
	}
	logger.WithFields("Town").Info(fmt.Sprintf("inn rules: %v (bubble coins %v, collect on upgrade %v)", config.Enabled, config.BubbleCoins, config.CollectOnUpgrade))
	if !config.Enabled {
		return nil
	}
	return &config
})

// localTownBubbleCoins are the coins of count bubbles of one slot: the base
// times each bubble's ratio (in ten thousandths).
func localTownBubbleCoins(town townConfig, count uint32) uint32 {
	if config := townLayer(); config == nil || !config.BubbleCoins {
		return 0
	}
	_, _, base, ratios := town.bubbles()
	coins := uint32(0)
	for i := range min(int(count), len(ratios)) {
		coins += base * ratios[i] / 10000
	}
	return coins
}

// localTownCollectOnUpgrade is whether raising a place collects its coins.
func localTownCollectOnUpgrade() bool {
	config := townLayer()
	return config != nil && config.CollectOnUpgrade
}

// localFrontierBubbleIngots are the Ingots of count bubbles of one pioneer of
// the frontier town: activity_town_bubble's base times each bubble's ratio
// (in ten thousandths).
func localFrontierBubbleIngots(count uint32) uint32 {
	if config := townLayer(); config == nil || !config.BubbleCoins {
		return 0
	}
	var bubble []json.RawMessage
	if gamedata.GamesetDescription("activity_town_bubble", &bubble) != nil || len(bubble) < 2 {
		return 0
	}
	var second []json.RawMessage
	var base uint32
	var ratios []uint32
	if json.Unmarshal(bubble[1], &second) != nil || len(second) < 3 {
		return 0
	}
	_ = json.Unmarshal(second[1], &base)
	_ = json.Unmarshal(second[2], &ratios)
	ingots := uint32(0)
	for i := range min(int(count), len(ratios)) {
		ingots += base * ratios[i] / 10000
	}
	return ingots
}

// The layer comes in through the engine's extension points.
func init() {
	frontierBubbleIngotsExt = localFrontierBubbleIngots
	townCollectOnUpgradeExt = localTownCollectOnUpgrade
	townBubbleCoinsExt = localTownBubbleCoins
}
