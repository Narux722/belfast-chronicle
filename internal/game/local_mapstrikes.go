//go:build !core

package game

// The map's strikes without a source (local):
//   - the missile strategy (18) takes missile_percent of the HP of the
//     non-boss enemy fleet it hits, never sinking it;
//   - an enemy airstrike (the airstrike box of an encounter) takes
//     enemy_airstrike_percent of the max HP of each ship afloat of the
//     fleet, never sinking one (the wiki: "a small percentage", no number).
// Off, they do nothing (the missile as before; the airstrike only plays
// its animation). Read the first time one of them strikes.
//
// data/<region>/server/map_strikes.json:
//
//	{"enabled": true, "missile_percent": 10, "enemy_airstrike_percent": 5}

import (
	"fmt"
	"sync"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

type mapStrikesConfig struct {
	Enabled               bool   `json:"enabled"`
	MissilePercent        uint32 `json:"missile_percent"`
	EnemyAirstrikePercent uint32 `json:"enemy_airstrike_percent"`
}

// mapStrikes is map_strikes.json, the zero value when off (no file, enabled
// false or an error in it: logged).
var mapStrikes = sync.OnceValue(func() mapStrikesConfig {
	raw, err := gamedata.ServerFile("map_strikes.json")
	if err != nil || raw == nil {
		return mapStrikesConfig{}
	}
	var config mapStrikesConfig
	if err := gamedata.DecodeStrict(raw, &config); err != nil {
		logger.WithFields("MapStrikes").Warn(fmt.Sprintf("map_strikes.json: %v (the missile hits nothing)", err))
		return mapStrikesConfig{}
	}
	logger.WithFields("MapStrikes").Info(fmt.Sprintf("map strikes: %v (missile %d%%, enemy airstrike %d%%)", config.Enabled, config.MissilePercent, config.EnemyAirstrikePercent))
	if !config.Enabled {
		return mapStrikesConfig{}
	}
	return config
})

// localMissileDamage is the missile's damage in ten-thousandths of an
// enemy's HP, 0 when the option is off.
func localMissileDamage() uint32 {
	return mapStrikes().MissilePercent * fullHP / 100
}

// localAirStrikeDamage is an enemy airstrike's damage in ten-thousandths of
// a ship's HP, 0 when the option is off.
func localAirStrikeDamage() uint32 {
	return mapStrikes().EnemyAirstrikePercent * fullHP / 100
}

// The layer comes in through the engine's extension points.
func init() {
	enemyAirStrikeDamageExt = localAirStrikeDamage
	missileDamageExt = localMissileDamage
}
