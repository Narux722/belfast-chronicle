//go:build !core

package game

// Specialized Core sin tope mensual (capa).
//
// El juego oficial da como mucho 5000 Specialized Core por mes (gameset
// urpt_chapter_max) y el motor lo cuenta como el cliente (corelimit.go). Con
// esta función prendida no hay tope, como antes (modo fácil): el
// servidor los da todos y le manda al juego 0 en limit_list al entrar. El
// juego igual cuenta los suyos durante la sesión; al volver a entrar empiezan
// de 0.
//
// server/specialized_cores.json: {"enabled": true}

import (
	"fmt"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

const specializedCoresFile = "specialized_cores.json"

var specializedCoresUncapped bool

func loadSpecializedCores() error {
	specializedCoresUncapped = false
	raw, err := gamedata.ServerFile(specializedCoresFile)
	if err != nil || raw == nil {
		return err
	}
	var config struct {
		Enabled bool `json:"enabled"`
	}
	if err := gamedata.DecodeStrict(raw, &config); err != nil {
		return fmt.Errorf("server/%s: %w", specializedCoresFile, err)
	}
	specializedCoresUncapped = config.Enabled
	if specializedCoresUncapped {
		logger.WithFields("SpecializedCores").Info("on: no monthly cap on Specialized Cores (urpt_chapter_max)")
	}
	return nil
}

// specializedCoreCapLifted dice si la capa saca el tope mensual.
func specializedCoreCapLifted() bool {
	return specializedCoresUncapped
}

// specializedCoreClientCap is the cap the game gets with the cap lifted: one
// it never reaches. The game counts its own Specialized Cores during a session
// (BagProxy:GetLimitCntById) and cuts what it shows and adds to that cap
// (ShipCalcHelper.CalcDestoryRes on retire, the map drops): with 5000 it
// showed less than the server gave and said the month's cap was reached.
const specializedCoreClientCap = 9999999

// clientSpecializedCoreCap sets gameset urpt_chapter_max for the game
// (ClientDerived) when the layer lifts the cap.
func clientSpecializedCoreCap(setKey func(table, key, field string, value any)) {
	if !specializedCoreCapLifted() || specializedCoreCap[0] == 0 {
		return
	}
	setKey("gameset", "urpt_chapter_max", "description", []uint32{specializedCoreCap[0], specializedCoreClientCap})
}

// The layer comes in through the engine's extension points.
func init() {
	coreCapLiftedExt = specializedCoreCapLifted
}
