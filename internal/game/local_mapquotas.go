//go:build !core

package game

// Cupos diarios del mapa sin límite (capa).
//
// El motor cuenta los cupos del día como el oficial (dailyquotas.go): 3
// victorias por día en los mapas difíciles (gameset elite_quota) y las etapas
// con chapter_template count (las SP, una por día), y rechaza la salida sin
// cupo. Con esta función prendida, el servidor no los cuenta ni los aplica,
// como antes (modo fácil): manda 0 al juego y deja salir siempre. El
// juego igual cuenta los suyos durante la sesión (DailyLevelProxy), como
// antes; al volver a entrar empiezan de 0.
//
// server/map_quotas.json: {"enabled": true}

import (
	"fmt"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const mapQuotasFile = "map_quotas.json"

var mapQuotasOff bool

func loadMapQuotas() error {
	mapQuotasOff = false
	raw, err := gamedata.ServerFile(mapQuotasFile)
	if err != nil || raw == nil {
		return err
	}
	var config struct {
		Enabled bool `json:"enabled"`
	}
	if err := gamedata.DecodeStrict(raw, &config); err != nil {
		return fmt.Errorf("server/%s: %w", mapQuotasFile, err)
	}
	mapQuotasOff = config.Enabled
	if mapQuotasOff {
		logger.WithFields("MapQuotas").Info("on: no daily quotas on Hard maps and SP stages (the server neither counts nor applies them)")
	}
	return nil
}

// mapQuotasLifted dice si la capa saca los cupos diarios.
func mapQuotasLifted() bool {
	return mapQuotasOff
}

// localMapQuotas son los cupos que se le mandan al juego: con la función
// prendida, ninguno usado; apagada, los del motor.
func localMapQuotas(elite uint32, chapters []*protobuf.EXPEDITION_DAILY_COUNT) (uint32, []*protobuf.EXPEDITION_DAILY_COUNT) {
	if mapQuotasOff {
		return 0, nil
	}
	return elite, chapters
}

// The layer comes in through the engine's extension points.
func init() {
	mapQuotaCountsExt = localMapQuotas
	mapQuotasLiftedExt = mapQuotasLifted
}
