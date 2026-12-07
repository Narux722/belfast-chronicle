//go:build !core

package game

// The campaign's ship drops without a source (local).
// The engine caps each fleet's ship by the
// rarity it shows and gives the boss's ship for sure with S
// (chapterships.go); this layer:
//   - boss_ship_any_rank: the boss drops a ship whatever the score;
//   - otherwise a boss without S drops one with boss_ship_percent, and the
//     other fleets with common_ship_percent;
//   - which ship: a rarity drawn by its weight among the rarities the list
//     holds (common_rarity_weights, boss_rarity_weights; 2 Common, 3 Rare, 4
//     Elite, 5 SR), then one of that rarity at even odds.
// Off, a ship drops only from a boss beaten with S, at even odds. Read the
// first time a ship drop is rolled.
//
// data/<region>/server/map_ships.json:
//
//	{"enabled": true, "boss_ship_any_rank": true, "common_ship_percent": 20,
//	 "boss_ship_percent": 50, "common_rarity_weights": {"2": 60, ...},
//	 "boss_rarity_weights": {"2": 45, ...}}

import (
	"fmt"
	"math/rand/v2"
	"sort"
	"strconv"
	"sync"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

type mapShipsConfig struct {
	Enabled             bool              `json:"enabled"`
	BossShipAnyRank     bool              `json:"boss_ship_any_rank"`
	CommonShipPercent   uint32            `json:"common_ship_percent"`
	BossShipPercent     uint32            `json:"boss_ship_percent"`
	CommonRarityWeights map[string]uint32 `json:"common_rarity_weights"`
	BossRarityWeights   map[string]uint32 `json:"boss_rarity_weights"`
}

// mapShips is map_ships.json, nil when off (no file, enabled false or an
// error in it: logged).
var mapShips = sync.OnceValue(func() *mapShipsConfig {
	raw, err := gamedata.ServerFile("map_ships.json")
	if err != nil || raw == nil {
		return nil
	}
	var config mapShipsConfig
	if err := gamedata.DecodeStrict(raw, &config); err != nil {
		logger.WithFields("MapShips").Warn(fmt.Sprintf("map_ships.json: %v (ships only from a boss beaten with S)", err))
		return nil
	}
	logger.WithFields("MapShips").Info(fmt.Sprintf("map ship drops: %v (boss any rank %v, common %d%%, boss without S %d%%)", config.Enabled, config.BossShipAnyRank, config.CommonShipPercent, config.BossShipPercent))
	if !config.Enabled {
		return nil
	}
	return &config
})

// localShipDropRoll tells whether a fleet that doesn't drop a ship for sure
// drops one, false when the option is off.
func localShipDropRoll(boss bool) bool {
	config := mapShips()
	switch {
	case config == nil:
		return false
	case boss && config.BossShipAnyRank:
		return true
	case boss:
		return rand.Uint32N(100) < config.BossShipPercent
	}
	return rand.Uint32N(100) < config.CommonShipPercent
}

// localShipPick is the index in ships of the one dropped, -1 when the
// option is off (the engine draws at even odds).
func localShipPick(ships []dropRef, boss bool) int {
	config := mapShips()
	if config == nil {
		return -1
	}
	weights := config.CommonRarityWeights
	if boss {
		weights = config.BossRarityWeights
	}
	byRarity := map[uint32][]int{}
	for i, ref := range ships {
		rarity := shipTemplateOf(ref.id).Rarity
		byRarity[rarity] = append(byRarity[rarity], i)
	}
	var rarities []uint32
	total := uint32(0)
	for rarity := range byRarity {
		if w := weights[strconv.FormatUint(uint64(rarity), 10)]; w > 0 {
			rarities = append(rarities, rarity)
			total += w
		}
	}
	if total == 0 {
		return -1
	}
	sort.Slice(rarities, func(i, j int) bool { return rarities[i] < rarities[j] })
	roll := rand.Uint32N(total)
	for _, rarity := range rarities {
		w := weights[strconv.FormatUint(uint64(rarity), 10)]
		if roll < w {
			of := byRarity[rarity]
			return of[rand.IntN(len(of))]
		}
		roll -= w
	}
	return -1
}

// The layer comes in through the engine's extension points.
func init() {
	enemyShipRollExt = localShipDropRoll
	enemyShipPickExt = localShipPick
}
