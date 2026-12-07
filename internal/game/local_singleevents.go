//go:build !core

package game

// Pedidos diarios de los eventos de una batalla (tipo 112): cuántos por día
// (capa).
//
// El cliente no dice cuántos pedidos ofrece el servidor oficial por día; el
// motor (singleevents.go) ofrece todos. Con esta función prendida, per_day al
// azar entre los del evento.
//
// server/single_events.json: {"enabled": true, "per_day": 3}
// Se lee la primera vez que el juego pide los pedidos del día.

import (
	"fmt"
	"sync"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

// singleEventsPerDay es single_events.json per_day, 0 con la función apagada.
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

// localSingleEventsPerDay es cuántos pedidos ofrece un día: per_day con la
// función prendida, todos (official) apagada.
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
