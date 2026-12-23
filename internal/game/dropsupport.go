package game

// The Campaign Drop Support Plan (activity 7000): while it is on, the SR ships
// of eight Main Campaign stages, the normal and the Hard ones, drop more
// often [official notes EN, JP and CN 2026-11-19: 3-4, 6-4, 8-4, 12-4, 13-4,
// 14-4, 15-4 and 16-4; the ships they name are every SR of those stages'
// lists]. expedition_data_template_act says which stages an activity raises:
// the client marks them "drop up" with it (LevelDropUpActUtil).
//
// No source says how much more. A boss's ship that isn't an SR is drawn once
// more here: about twice as many SRs.

import (
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

const rarityOfSR = 5 // ship_data_statistics rarity of the SR ships

// dropSupportStages are the activities that raise each stage's drops.
var dropSupportStages = sync.OnceValue(func() map[uint32][]uint32 {
	rows, err := gamedata.Table[struct {
		Activity uint32 `json:"act_id"`
		Chapter  uint32 `json:"chapter_id"`
	}]("expedition_data_template_act")
	stages := map[uint32][]uint32{}
	if err != nil {
		logger.WithFields("Battle").Warn("drop support: " + err.Error())
		return stages
	}
	for _, row := range rows {
		stages[row.Chapter] = append(stages[row.Chapter], row.Activity)
	}
	return stages
})

// dropSupported tells whether a stage's SR ships drop more often at now.
func dropSupported(chapter uint32, now time.Time) bool {
	for _, activity := range dropSupportStages()[chapter] {
		if _, open := openActivity(activity, now); open {
			return true
		}
	}
	return false
}
