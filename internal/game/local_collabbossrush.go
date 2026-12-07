//go:build !core

package game

// The collaboration boss rush for one player (local, 2026-12-04; DATE A
// LANE, r10): officially each sector's boss loses one HP per clear
// of the sector by any commander of the server (collabbossrush.go,
// collabBossRates), and its HP is 300, 700 or 7000: a single player would
// need hundreds or thousands of clears for each sector. server/
// collab_boss_rush.json makes each of the commander's clears count as many
// as it takes for the boss to fall in clears_per_sector:
//
//	{"enabled": true, "clears_per_sector": 3}
//
// Off (or 0), one HP per clear, as the motor.

import (
	"fmt"
	"sync"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

type collabBossRushConfig struct {
	Enabled         bool   `json:"enabled"`
	ClearsPerSector uint32 `json:"clears_per_sector"`
}

// collabBossRushSettings reads server/collab_boss_rush.json once.
var collabBossRushSettings = sync.OnceValue(func() collabBossRushConfig {
	var config collabBossRushConfig
	raw, err := gamedata.ServerFile("collab_boss_rush.json")
	if err == nil && raw != nil {
		err = gamedata.DecodeStrict(raw, &config)
	}
	if err != nil {
		logger.LogEvent("CollabBossRush", "Config", fmt.Sprintf("collab_boss_rush.json: %v: this feature stays off", err), logger.LOG_LEVEL_WARN)
		return collabBossRushConfig{}
	}
	if config.Enabled && config.ClearsPerSector > 0 {
		logger.LogEvent("CollabBossRush", "Config", fmt.Sprintf("on: each collaboration sector's boss falls in %d clears", config.ClearsPerSector), logger.LOG_LEVEL_INFO)
	}
	return config
})

// localCollabClears is how many of the boss's HP the sector's clears take:
// with collab_boss_rush.json on, each clear takes hp / clears_per_sector
// (rounded up), so the boss falls in that many clears.
func localCollabClears(hp, clears uint32) uint32 {
	config := collabBossRushSettings()
	if !config.Enabled || config.ClearsPerSector == 0 || clears == 0 {
		return clears
	}
	per := (hp + config.ClearsPerSector - 1) / config.ClearsPerSector
	return min(clears*per, max(hp, clears))
}

// The layer comes in through the engine's extension points.
func init() {
	collabClearsExt = localCollabClears
}
