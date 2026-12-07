//go:build !core

package game

// Zuma (Youkai Resort, actividad 4990): lo que da cada ronda (capa).
//
// El motor (zuma.go) lleva las rondas como el cliente: las de historia, las
// exclusivas, el récord de la ronda sin fin y la invitación. Lo que da cada
// una son tablas de drop del servidor oficial (9006xx) que ni el cliente ni
// las wikis traen. Con esta función prendida cada drop da lo que dice
// server/zuma.json: PT del minijuego (recurso 369) repartido para que, con
// las 40 tareas del evento (2000 PT), alcance para toda su tienda (4500 PT).
//
// server/zuma.json: {"enabled": true, "drops": {"<drop>": [[tipo, id, n]...]}}
// Se lee la primera vez que una ronda da premio.

import (
	"fmt"
	"strconv"
	"sync"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

// zumaSettings es zuma.json, leído la primera vez: lo que da cada drop.
var zumaSettings = sync.OnceValue(func() map[uint32][][]uint32 {
	raw, err := gamedata.ServerFile("zuma.json")
	if err != nil || raw == nil {
		return nil
	}
	file := struct {
		Enabled bool                  `json:"enabled"`
		Drops   map[string][][]uint32 `json:"drops"`
	}{}
	if err := gamedata.DecodeStrict(raw, &file); err != nil {
		logger.WithFields("Zuma").Warn(fmt.Sprintf("zuma.json: %v (the rounds give nothing)", err))
		return nil
	}
	if !file.Enabled {
		return nil
	}
	drops := map[uint32][][]uint32{}
	for key, list := range file.Drops {
		if id, err := strconv.ParseUint(key, 10, 32); err == nil {
			drops[uint32(id)] = list
		}
	}
	logger.WithFields("Zuma").Info(fmt.Sprintf("on: %d drops of the Zuma rounds give what zuma.json says", len(drops)))
	return drops
})

// localZumaDrops es lo que da un drop de una ronda del Zuma: nada con la
// función apagada o para un drop que el JSON no nombra.
func localZumaDrops(id uint32) [][]uint32 {
	return zumaSettings()[id]
}

// The layer comes in through the engine's extension points.
func init() {
	zumaDropsExt = localZumaDrops
}
