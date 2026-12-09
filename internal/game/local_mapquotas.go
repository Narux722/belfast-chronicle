//go:build !core

package game

// Daily map quotas without a limit (layer).
//
// The engine counts the day's quotas as the official game does
// (dailyquotas.go): 3 wins a day on Hard maps (gameset elite_quota) and the
// stages with a chapter_template count (the SP ones, one a day), and refuses
// a sortie without quota. With this feature on, the server neither counts
// nor applies them, as before (easy mode): it sends the game 0 and always
// lets the fleet sortie. The game still counts its own during the session
// (DailyLevelProxy), as before; they start from 0 at the next login.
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

// mapQuotasLifted tells whether the layer lifts the daily quotas.
func mapQuotasLifted() bool {
	return mapQuotasOff
}

// localMapQuotas are the quotas sent to the game: with the feature on, none
// used; off, the engine's.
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
