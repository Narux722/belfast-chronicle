//go:build !core

package game

// Operación Sirena sin trampas (capa).
//
// El motor pone las trampas como el oficial (worldtraps.go): los efectos 28
// y 46 de las tablas las ponen y las sacan, pisarlas deja su anomalía en la
// flota (Maelstrom, fuego, EMP, frío, interferencia) y el fuego quema un 5 %
// de la vida actual por capa en cada paso. Con esta función prendida
// (no_traps), el servidor no pone ninguna trampa, como antes: el
// modo queda más fácil y nada de eso pasa.
//
// El motor también manda los refuerzos de las Obscured (worldreinforce.go):
// una oleada cada 5 turnos mientras quede un Rally Point y otra al destruir
// uno. Con no_reinforcements no llega ninguna, como antes.
//
// server/world_hazards.json: {"enabled": true, "no_traps": true, "no_reinforcements": true}

import (
	"fmt"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

const worldHazardsFile = "world_hazards.json"

var worldHazards struct {
	noTraps          bool
	noReinforcements bool
}

func loadWorldHazards() error {
	worldHazards.noTraps, worldHazards.noReinforcements = false, false
	raw, err := gamedata.ServerFile(worldHazardsFile)
	if err != nil || raw == nil {
		return err
	}
	var config struct {
		Enabled          bool `json:"enabled"`
		NoTraps          bool `json:"no_traps"`
		NoReinforcements bool `json:"no_reinforcements"`
	}
	if err := gamedata.DecodeStrict(raw, &config); err != nil {
		return fmt.Errorf("server/%s: %w", worldHazardsFile, err)
	}
	worldHazards.noTraps = config.Enabled && config.NoTraps
	worldHazards.noReinforcements = config.Enabled && config.NoReinforcements
	if config.Enabled {
		logger.WithFields("WorldHazards").Info(fmt.Sprintf("on: Operation Siren without traps %v, without the Obscured Zones' reinforcements %v", worldHazards.noTraps, worldHazards.noReinforcements))
	}
	return nil
}

// localNoWorldTraps dice si la capa saca las trampas de Sirena.
func localNoWorldTraps() bool {
	return worldHazards.noTraps
}

// localNoWorldReinforcements dice si la capa saca los refuerzos de las
// Obscured.
func localNoWorldReinforcements() bool {
	return worldHazards.noReinforcements
}

// The layer comes in through the engine's extension points.
func init() {
	noWorldReinforcementsExt = localNoWorldReinforcements
	noWorldTrapsExt = localNoWorldTraps
}
