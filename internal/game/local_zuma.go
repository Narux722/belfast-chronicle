//go:build !core

package game

// Zuma (Youkai Resort, activity 4990): what each round gives (layer).
//
// The engine (zuma.go) runs the rounds as the client does: the story ones,
// the exclusive ones, the endless round's record and the invitation. It has what
// the story ones give (wiki EN); the rest of the official server's drop tables
// (9006xx) are in no source. With this feature on, those give what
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

// localZumaDrops is what a Zuma round's drop gives: the official when it is known;
// else what the JSON says, nothing with the feature off or for a drop it doesn't
// name.
func localZumaDrops(id uint32, official [][]uint32) [][]uint32 {
	if len(official) > 0 {
		return official
	}
	return zumaSettings()[id]
}

// The layer comes in through the engine's extension points.
func init() {
	zumaDropsExt = localZumaDrops
}
