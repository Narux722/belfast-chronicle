//go:build !core

package game

// Random daily missions: how many a day (layer).
//
// The engine gives one a day (the EN wiki, weak; randomdaily.go). With this
// feature on, per_day (3, as before).
//
// server/random_daily_tasks.json: {"enabled": true, "per_day": 3}
// Read the first time the game asks for them.

import (
	"fmt"
	"sync"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

type randomDailyConfig struct {
	on     bool
	perDay int
}

// randomDailySettings is random_daily_tasks.json, read the first time.
var randomDailySettings = sync.OnceValue(func() randomDailyConfig {
	raw, err := gamedata.ServerFile("random_daily_tasks.json")
	if err != nil || raw == nil {
		return randomDailyConfig{}
	}
	file := struct {
		Enabled bool `json:"enabled"`
		PerDay  int  `json:"per_day"`
	}{}
	if err := gamedata.DecodeStrict(raw, &file); err != nil {
		logger.WithFields("RandomDaily").Warn(fmt.Sprintf("random_daily_tasks.json: %v (the engine's one a day)", err))
		return randomDailyConfig{}
	}
	if !file.Enabled {
		return randomDailyConfig{}
	}
	config := randomDailyConfig{on: true, perDay: max(file.PerDay, 1)}
	logger.WithFields("RandomDaily").Info(fmt.Sprintf("on: %d random daily missions a day", config.perDay))
	return config
})

// localRandomDailyPerDay is how many random missions a day gives: per_day with
// the feature on, the engine's off.
func localRandomDailyPerDay(official int) int {
	if settings := randomDailySettings(); settings.on {
		return settings.perDay
	}
	return official
}

// The layer comes in through the engine's extension points.
func init() {
	randomDailyPerDayExt = localRandomDailyPerDay
}
