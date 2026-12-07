//go:build !core

package game

// Boosted construction rates (local, single-player): server/build_rates.json
// sets the chance of some rarities in every construction pool, permanent and
// event ones; the other rarities share what is left in proportion to their
// own rates, and a rarity's featured ships (an event's rate-ups) keep their
// share of it. A pool without a rarity (Light has no Ultra Rare) is left as
// it is for that rarity. The client shows its own rates (rate_tip), the
// draws follow these.
//
//	{"enabled": true, "rates": {"ur": 10, "ssr": 40}}

import (
	"fmt"
	"sync"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

// rarity names build_rates.json takes, ship_data_statistics rarities
var buildRateRarities = map[string]uint32{"common": 2, "rare": 3, "elite": 4, "ssr": 5, "ur": 6}

// buildRateTargets is the rate (percent) of each boosted rarity, nil when off.
var buildRateTargets = sync.OnceValue(func() map[uint32]float64 {
	raw, err := gamedata.ServerFile("build_rates.json")
	if err != nil || raw == nil {
		return nil
	}
	var config struct {
		Enabled bool               `json:"enabled"`
		Rates   map[string]float64 `json:"rates"`
	}
	if err := gamedata.DecodeStrict(raw, &config); err != nil {
		logger.WithFields("BuildRates").Warn(fmt.Sprintf("server/build_rates.json: %v (ignored)", err))
		return nil
	}
	if !config.Enabled {
		return nil
	}
	targets := map[uint32]float64{}
	sum := 0.0
	for name, rate := range config.Rates {
		rarity, ok := buildRateRarities[name]
		if !ok || rate < 0 {
			logger.WithFields("BuildRates").Warn(fmt.Sprintf("server/build_rates.json: unknown rarity %q or negative rate (ignored)", name))
			continue
		}
		targets[rarity] = rate
		sum += rate
	}
	if sum >= 100 {
		logger.WithFields("BuildRates").Warn("server/build_rates.json: the rates add up to 100% or more, ignored")
		return nil
	}
	logger.WithFields("BuildRates").Info(fmt.Sprintf("construction rates boosted: %v", config.Rates))
	return targets
})

// boostBuildRates applies buildRateTargets to a pool (newBuildPool's).
func boostBuildRates(pool buildPool) buildPool {
	targets := buildRateTargets()
	if len(targets) == 0 || pool.total <= 0 {
		return pool
	}
	boosted, others := 0.0, 0.0
	for _, r := range pool.rates {
		if target, ok := targets[r.rarity]; ok {
			boosted += target
		} else {
			others += r.rate
		}
	}
	if boosted == 0 || boosted >= pool.total {
		return pool
	}
	scale := 0.0
	if others > 0 {
		scale = (pool.total - boosted) / others
	}
	rates := make([]rarityRate, len(pool.rates))
	total := 0.0
	for i, r := range pool.rates {
		rate := r.rate * scale
		if target, ok := targets[r.rarity]; ok {
			rate = target
		}
		rates[i] = rarityRate{r.rarity, rate}
		total += rate
		// the rarity's featured ships keep their part of it
		if r.rate > 0 {
			ships := make([]featuredShip, len(pool.featured[r.rarity]))
			for j, ship := range pool.featured[r.rarity] {
				ships[j] = featuredShip{ship.template, ship.rate * rate / r.rate}
			}
			if len(ships) > 0 {
				pool.featured[r.rarity] = ships
			}
		}
	}
	pool.rates, pool.total = rates, total
	return pool
}

// The layer comes in through the engine's extension points.
func init() {
	buildRatesExt = boostBuildRates
}
