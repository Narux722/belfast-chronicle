//go:build !core

package game

// Daily orders of the one-battle events (type 112): how many a day (layer).
//
// The client doesn't say how many orders the official server offers a day;
// the engine (singleevents.go) offers them all. With this feature on,
// per_day at random among the event's.
//
// server/single_events.json: {"enabled": true, "per_day": 3}
// Read the first time the game asks for the day's orders.

import (
	"fmt"
	"sync"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

// singleEventsPerDay is single_events.json's per_day, 0 with the feature off.
var singleEventsPerDay = sync.OnceValue(func() int {
	raw, err := gamedata.ServerFile("single_events.json")
	if err != nil || raw == nil {
		return 0
	}
	file := struct {
		Enabled bool `json:"enabled"`
		PerDay  int  `json:"per_day"`
	}{}
	if err := gamedata.DecodeStrict(raw, &file); err != nil {
		logger.WithFields("SingleEvents").Warn(fmt.Sprintf("single_events.json: %v (every request is offered each day)", err))
		return 0
	}
	if !file.Enabled || file.PerDay <= 0 {
		return 0
	}
	logger.WithFields("SingleEvents").Info(fmt.Sprintf("on: %d requests a day on the single events' map", file.PerDay))
	return file.PerDay
})

// localSingleEventsPerDay is how many orders a day offers: per_day with the
// feature on, all of them (official) off.
func localSingleEventsPerDay(official int) int {
	if n := singleEventsPerDay(); n > 0 {
		return min(n, official)
	}
	return official
}

// The layer comes in through the engine's extension points.
func init() {
	singleEventsPerDayExt = localSingleEventsPerDay
}
