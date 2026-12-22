//go:build !core

package game

// Daily map quotas without a limit (layer).
//
// The engine counts the day's quotas as the official game does
// (dailyquotas.go): 3 wins a day on Hard maps (gameset elite_quota) and the
// stages with a chapter_template count (the SP ones, one a day), and refuses
// a sortie without quota. With this feature on, the server doesn't apply
// them (easy mode): it always lets the fleet sortie. The game counts the
// day's wins too (DailyLevelProxy) and refuses the sortie itself once they
// reach the quota of its tables (TrackingCommand), so it gets those rows
// with a quota no day reaches (clientMapQuotas): with the official ones an
// SP stage closed after its first win, and Hard maps after the third, until
// the next login started the count again. The counts sent are the day's
// wins, what the game holds already: it shows what is left ("998/999").
//
// server/map_quotas.json: {"enabled": true}

import (
	"fmt"
	"maps"
	"slices"
	"strconv"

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
		logger.WithFields("MapQuotas").Info(fmt.Sprintf("on: no daily quotas on Hard maps and SP stages (the game shows %d)", clientMapQuota))
	}
	return nil
}

// mapQuotasLifted tells whether the layer lifts the daily quotas.
func mapQuotasLifted() bool {
	return mapQuotasOff
}

// localMapQuotas are the quotas used sent to the game: the day's wins, the
// Hard maps' at most the quota it has, the lifted one with the feature on.
func localMapQuotas(elite uint32, chapters []*protobuf.EXPEDITION_DAILY_COUNT) (uint32, []*protobuf.EXPEDITION_DAILY_COUNT) {
	quota := eliteQuota()
	if mapQuotasOff {
		quota = clientMapQuota
	}
	return min(elite, quota), chapters
}

// clientMapQuota is the daily quota the game gets with the quotas lifted:
// one no day reaches. The game shows what is left of it ("999/999") and cuts
// the multiple sorties to it (Chapter:GetMaxBattleCount).
const clientMapQuota = 999

// clientMapQuotas sets, for the game (ClientDerived), the rows it checks its
// own count of the day's wins against when the layer lifts the quotas:
// gameset elite_quota, and the count of the chapters that have one. Never 0:
// a count is also what makes a chapter an SP stage for the game
// (Chapter:IsSpChapter, the tab's name, the stage's window and its tip).
func clientMapQuotas(setKey func(table, key, field string, value any)) {
	if !mapQuotasLifted() {
		return
	}
	setKey("gameset", "elite_quota", "key_value", clientMapQuota)
	rules := chapterQuotaRules()
	for _, id := range slices.Sorted(maps.Keys(rules)) {
		if rules[id].count > 0 {
			setKey("chapter_template", strconv.FormatUint(uint64(id), 10), "count", clientMapQuota)
		}
	}
}

// The layer comes in through the engine's extension points.
func init() {
	mapQuotaCountsExt = localMapQuotas
	mapQuotasLiftedExt = mapQuotasLifted
}
