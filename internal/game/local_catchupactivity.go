//go:build !core

package game

// Planos de las actividades PR-Catchup (capa).
//
// El motor da los planos de la actividad tipo 69 abierta al cobrar un
// proyecto de Research Academy (blueprintcatchupact.go), pero ninguna fuente
// dice cuántos por proyecto: la wiki EN (Blueprint Completion Plan) dice "for
// every research you complete", sin número. Elección de la capa:
// uno cada hours_per_blueprint horas del proyecto
// (como mínimo uno), con el tope de la actividad (obtain_max, 30).
//
// server/research_catchup_activity.json: {"enabled": true, "hours_per_blueprint": 2}
// Apagado (o sin el archivo), el motor no da planos de la actividad.

import (
	"fmt"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

const catchupActivityFile = "research_catchup_activity.json"

// catchupActivityHours es hours_per_blueprint con la función prendida; 0
// apagada.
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

// catchupActivityUnits es cuántos planos de la actividad PR-Catchup da un
// proyecto: 0 con la función apagada (el motor no da ninguno).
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
