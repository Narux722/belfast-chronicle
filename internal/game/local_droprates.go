//go:build !core

package game

// More item drops in the campaign (local), asked to make farming
// pleasant. Upstream's loot follows one capture (scenarioDrops, battle.go):
// a common enemy fleet gives 9 coins and nothing else; a boss a Specialized
// Core, 44 coins, one draw of the chapter's tech packs, three of its gear
// parts (the other non-ship award pools) and one ship. The same loot is
// rolled for the Operational Handover's sorties (chapterauto.go).
//
// With data/EN/server/drop_rates.json (read the first time loot is rolled):
//
//	{"enabled": true, "item_multiplier": 5, "enemy_item_draws": 2}
//
//   - item_multiplier multiplies a boss's item draws (tech packs, gear
//     parts and the other item pools) and its Specialized Cores; ships stay
//     as they are;
//   - enemy_item_draws: draws from those item pools for every common enemy
//     fleet beaten, which upstream gave coins only (each draw from the tech
//     packs or the parts at even odds).

import (
	"fmt"
	"math/rand/v2"
	"sync"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

type dropRatesConfig struct {
	on             bool
	itemMultiplier int
	enemyItemDraws int
}

// dropRates is drop_rates.json (off without the file, or with an error in
// it: logged).
var dropRates = sync.OnceValue(func() dropRatesConfig {
	config := dropRatesConfig{itemMultiplier: 1}
	raw, err := gamedata.ServerFile("drop_rates.json")
	if err != nil || raw == nil {
		return config
	}
	file := struct {
		Enabled        bool `json:"enabled"`
		ItemMultiplier int  `json:"item_multiplier"`
		EnemyItemDraws int  `json:"enemy_item_draws"`
	}{}
	if err := gamedata.DecodeStrict(raw, &file); err != nil {
		logger.WithFields("DropRates").Warn(fmt.Sprintf("drop_rates.json: %v (off)", err))
		return config
	}
	if !file.Enabled {
		return config
	}
	config.on = true
	config.itemMultiplier = min(max(file.ItemMultiplier, 1), 100)
	config.enemyItemDraws = min(max(file.EnemyItemDraws, 0), 50)
	logger.WithFields("DropRates").Info(fmt.Sprintf("on: boss item drops x%d, %d item draws per common enemy fleet (ships unchanged)", config.itemMultiplier, config.enemyItemDraws))
	return config
})

// bossItemDraws is how many times a boss draws from an item pool.
func bossItemDraws(base int) int {
	return base * dropRates().itemMultiplier
}

// bossCores is the Specialized Cores a boss gives.
func bossCores() uint32 {
	return uint32(dropRates().itemMultiplier)
}

// enemyItemDrops adds a common enemy fleet's item draws to its loot.
func enemyItemDrops(drops []*protobuf.DROPINFO, techPacks, parts []dropRef) []*protobuf.DROPINFO {
	fromPacks, fromParts := 0, 0
	for range dropRates().enemyItemDraws {
		if len(techPacks) > 0 && (len(parts) == 0 || rand.IntN(2) == 0) {
			fromPacks++
		} else {
			fromParts++
		}
	}
	drops = appendDraws(drops, techPacks, fromPacks)
	return appendDraws(drops, parts, fromParts)
}

// localEnemyItemDrops is a common enemy fleet's drops (scenarioDrops'
// hook): the gold, and enemy_item_draws draws from the chapter's tech pack
// and gear part pools.
func localEnemyItemDrops(template *chapterTemplate, drops []*protobuf.DROPINFO) []*protobuf.DROPINFO {
	var techPacks, parts []dropRef
	for _, award := range template.awards {
		pool := dropPools[award]
		if len(pool) == 0 {
			continue
		}
		switch {
		case pool[0].kind == dropTypeShip:
		case pool[0].id >= 30000:
			techPacks = pool
		default:
			parts = pool
		}
	}
	return enemyItemDrops(drops, techPacks, parts)
}

// The layer comes in through the engine's extension points.
func init() {
	enemyItemDropsExt = localEnemyItemDrops
	bossCoresExt = bossCores
	bossItemDrawsExt = bossItemDraws
}
