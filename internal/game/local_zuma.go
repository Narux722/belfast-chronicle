//go:build !core

package game

// Zuma (Youkai Resort, activity 4990): what each round gives (layer).
//
// The engine (zuma.go) runs the rounds as the client does: the story ones,
// the exclusive ones, the endless round's record and the invitation. What
// each one gives is the official server's drop tables (9006xx), which neither
// the client nor the wikis carry. With this feature on, each drop gives what
// server/zuma.json says: the mini-game's PT (resource 369) spread so that,
// with the event's 40 tasks (2000 PT), it covers its whole shop (4500 PT).
//
// server/zuma.json: {"enabled": true, "drops": {"<drop>": [[type, id, n]...]}}
// Read the first time a round gives a reward.

import (
	"fmt"
	"strconv"
	"sync"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

// zumaSettings is zuma.json, read the first time: what each drop gives.
var zumaSettings = sync.OnceValue(func() map[uint32][][]uint32 {
	raw, err := gamedata.ServerFile("zuma.json")
	if err != nil || raw == nil {
		return nil
	}
	file := struct {
		Enabled bool                  `json:"enabled"`
		Drops   map[string][][]uint32 `json:"drops"`
	}{}
	if err := gamedata.DecodeStrict(raw, &file); err != nil {
		logger.WithFields("Zuma").Warn(fmt.Sprintf("zuma.json: %v (the rounds give nothing)", err))
		return nil
	}
	if !file.Enabled {
		return nil
	}
	drops := map[uint32][][]uint32{}
	for key, list := range file.Drops {
		if id, err := strconv.ParseUint(key, 10, 32); err == nil {
			drops[uint32(id)] = list
		}
	}
	logger.WithFields("Zuma").Info(fmt.Sprintf("on: %d drops of the Zuma rounds give what zuma.json says", len(drops)))
	return drops
})

// localZumaDrops is what a Zuma round's drop gives: nothing with the feature
// off or for a drop the JSON doesn't name.
func localZumaDrops(id uint32) [][]uint32 {
	return zumaSettings()[id]
}

// The layer comes in through the engine's extension points.
func init() {
	zumaDropsExt = localZumaDrops
}
