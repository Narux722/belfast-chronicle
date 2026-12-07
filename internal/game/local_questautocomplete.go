//go:build !core

package game

// The Commander's Manual's steps nothing counts taken as done (local,
// 2026-11-29): its steps (task type 17) whose sub type nothing counts ("tap
// Build", "look at the medals", "visit the arcade"...).
//
// data/<region>/server/quests.json:
//
//	{"enabled": true, "manual_autocomplete": true}
//
// Its live_counters and derived (the engine's, questprogress.go) are always
// on: the file can't turn them off any more.

import (
	"fmt"
	"sync"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

// manualUncounted are the sub types of the Commander's Manual's steps
// nothing counts (the 2026-11-29 review), taken as done with
// manual_autocomplete.
var manualUncounted = map[uint32]bool{
	// the motor counts all 45 now (manualsteps.go); a step
	// it couldn't count would go here
}

type questsConfig struct {
	liveCounters, derived, manualAuto bool
	// lax_counts: las misiones 1026 y 1027 se cuentan como antes:
	// estrellas de todos los capítulos terminados, eventos y difícil incluidos
	// (3 por capítulo sin reglas), y naves con cualquier Limit Break
	laxCounts bool
}

// questSettings is quests.json, read the first time it's needed.
var questSettings = sync.OnceValue(func() questsConfig {
	raw, err := gamedata.ServerFile("quests.json")
	if err != nil || raw == nil {
		return questsConfig{liveCounters: true, derived: true}
	}
	file := struct {
		Enabled      bool `json:"enabled"`
		LiveCounters bool `json:"live_counters"`
		Derived      bool `json:"derived"`
		ManualAuto   bool `json:"manual_autocomplete"`
		LaxCounts    bool `json:"lax_counts"`
	}{}
	if err := gamedata.DecodeStrict(raw, &file); err != nil {
		logger.WithFields("Quests").Warn(fmt.Sprintf("quests.json: %v (manual steps off)", err))
		return questsConfig{liveCounters: true, derived: true}
	}
	if !file.Enabled || !file.LiveCounters || !file.Derived {
		logger.WithFields("Quests").Warn("quests.json can't turn off the live counters and the derived progress any more (engine, plan F2 D3): ignored")
	}
	config := questsConfig{liveCounters: true, derived: true, manualAuto: file.Enabled && file.ManualAuto, laxCounts: file.Enabled && file.LaxCounts}
	logger.WithFields("Quests").Info(fmt.Sprintf("on: live counters %v, derived progress %v, manual steps done %v", config.liveCounters, config.derived, config.manualAuto))
	return config
})

// localLaxCampaignStars es la misión 1026 con lax_counts: las estrellas de
// todos los capítulos terminados (eventos y difícil incluidos), 3 por
// capítulo sin reglas, como antes; ok false con la opción apagada.
func localLaxCampaignStars(chapters map[uint32]db.ChapterProgress) (uint32, bool) {
	if !questSettings().laxCounts {
		return 0, false
	}
	total := uint32(0)
	for id, row := range chapters {
		if row.Progress < 100 {
			continue
		}
		if _, ok := chapterStarRules()[id]; !ok {
			total += 3
			continue
		}
		total += chapterStarsAchieved(id, row)
	}
	return total, true
}

// localLaxLimitBreaks es la misión 1027 con lax_counts: las naves con
// cualquier Limit Break, como antes; ok false con la opción apagada.
func localLaxLimitBreaks(ships []db.Ship) (uint32, bool) {
	if !questSettings().laxCounts {
		return 0, false
	}
	count := uint32(0)
	for _, ship := range ships {
		if ship.TemplateID%10 >= 2 {
			count++
		}
	}
	return count, true
}

// localManualDone tells whether a Commander's Manual step nothing counts is
// taken as done (questState.progress' hook).
func localManualDone(config taskConfig) bool {
	return questSettings().manualAuto && config.Type == taskTypeManual && manualUncounted[config.SubType]
}

// The layer comes in through the engine's extension points.
func init() {
	manualStepDoneExt = localManualDone
	taskStarsCountExt = localLaxCampaignStars
	taskLimitBreaksCountExt = localLaxLimitBreaks
}
