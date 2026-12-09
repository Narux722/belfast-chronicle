//go:build !core

package game

// Blueprints of the PR-Catchup activities (layer).
//
// The engine gives the blueprints of the open type 69 activity when a
// Research Academy project is claimed (blueprintcatchupact.go), but no source
// says how many per project: the EN wiki (Blueprint Completion Plan) says
// "for every research you complete", without a number. The layer's choice:
// one per hours_per_blueprint hours of the project (at least one), up to the
// activity's cap (obtain_max, 30).
//
// server/research_catchup_activity.json: {"enabled": true, "hours_per_blueprint": 2}
// Off (or without the file), the engine gives no blueprints of the activity.

import (
	"fmt"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

const catchupActivityFile = "research_catchup_activity.json"

// catchupActivityHours is hours_per_blueprint with the feature on; 0 off.
var catchupActivityHours uint32

func loadCatchupActivity() error {
	catchupActivityHours = 0
	raw, err := gamedata.ServerFile(catchupActivityFile)
	if err != nil || raw == nil {
		return err
	}
	var config struct {
		Enabled           bool   `json:"enabled"`
		HoursPerBlueprint uint32 `json:"hours_per_blueprint"`
	}
	if err := gamedata.DecodeStrict(raw, &config); err != nil {
		return fmt.Errorf("server/%s: %w", catchupActivityFile, err)
	}
	if !config.Enabled {
		return nil
	}
	catchupActivityHours = max(1, config.HoursPerBlueprint)
	logger.WithFields("CatchupActivity").Info(fmt.Sprintf("on: a research project gives one blueprint of the open PR-Catchup activity per %d hours (at least one)", catchupActivityHours))
	return nil
}

// catchupActivityUnits is how many PR-Catchup activity blueprints a project
// gives: 0 with the feature off (the engine gives none).
func catchupActivityUnits(config researchConfig) uint32 {
	if catchupActivityHours == 0 {
		return 0
	}
	return max(1, config.Time/(3600*catchupActivityHours))
}

// The layer comes in through the engine's extension points.
func init() {
	catchupActivityUnitsExt = catchupActivityUnits
}
