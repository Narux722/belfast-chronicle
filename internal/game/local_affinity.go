//go:build !core

package game

// Affinity x3 for a single player (local, 2026-12-05).
// Every affinity gain the engine gives is
// multiplied: a won battle's (affinity.go), the main secretary's
// (affinity.go), the backyard's hearts (dorm.go) and the gifts (gifts.go);
// what the game computes itself, the gifts' affection
// (ShipGiftScene:OnGiftSuccess reads item_data_statistics usage_arg), it
// reads multiplied through `client-tables` (local_clientsync.go).
// Losses (a battle at morale 0) and the caps (100.00, 200.00 oathed, the
// secretary's 90.00) stay official.
//
// data/<region>/server/affinity.json:
//
//	{"enabled": true, "multiplier": 3}

import (
	"fmt"
	"sync"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

type affinityRules struct {
	Enabled    bool    `json:"enabled"`
	Multiplier float64 `json:"multiplier"`
}

// affinityLayer is affinity.json's multiplier, 1 when off (no file, enabled
// false, a multiplier under 1 or an error in it: logged).
var affinityLayer = sync.OnceValue(func() float64 {
	raw, err := gamedata.ServerFile("affinity.json")
	if err != nil || raw == nil {
		return 1
	}
	var config affinityRules
	if err := gamedata.DecodeStrict(raw, &config); err != nil {
		logger.WithFields("Affinity").Warn(fmt.Sprintf("affinity.json: %v (affinity as the official game)", err))
		return 1
	}
	logger.WithFields("Affinity").Info(fmt.Sprintf("affinity gains x%v: %v", config.Multiplier, config.Enabled))
	if !config.Enabled || config.Multiplier < 1 {
		return 1
	}
	return config.Multiplier
})

// localAffinityGain is an affinity gain (1/100) times the layer's multiplier.
func localAffinityGain(gain uint32) uint32 {
	return uint32(float64(gain) * affinityLayer())
}

// The layer comes in through the engine's extension points.
func init() {
	affinityGainExt = localAffinityGain
}
