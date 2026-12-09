//go:build !core

package game

// Operation Siren without traps (layer).
//
// The engine places traps as the official game does (worldtraps.go): the
// tables' effects 28 and 46 place and remove them, stepping on one leaves its
// anomaly on the fleet (Maelstrom, fire, EMP, cold, interference) and fire
// burns 5 % of the current HP per stack at each step. With this feature on
// (no_traps), the server places no trap, as before: the mode is easier and
// none of that happens.
//
// The engine also sends the Obscured zones' reinforcements
// (worldreinforce.go): a wave every 5 turns while a Rally Point is left and
// another when one is destroyed. With no_reinforcements none arrives, as before.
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

// localNoWorldTraps tells whether the layer removes Siren traps.
func localNoWorldTraps() bool {
	return worldHazards.noTraps
}

// localNoWorldReinforcements tells whether the layer removes the Obscured
// zones' reinforcements.
func localNoWorldReinforcements() bool {
	return worldHazards.noReinforcements
}

// The layer comes in through the engine's extension points.
func init() {
	noWorldReinforcementsExt = localNoWorldReinforcements
	noWorldTrapsExt = localNoWorldTraps
}
