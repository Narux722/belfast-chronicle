//go:build !core

package game

// Misiones diarias al azar: cuántas por día (capa).
//
// El motor da una por día (la wiki EN, débil; randomdaily.go). Con esta
// función prendida, per_day (3 como antes).
//
// server/random_daily_tasks.json: {"enabled": true, "per_day": 3}
// Se lee la primera vez que el juego las pide.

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

// randomDailySettings es random_daily_tasks.json, leído la primera vez.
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

// localRandomDailyPerDay es cuántas misiones al azar da un día: per_day con
// la función prendida, las del motor apagada.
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
