//go:build !core

package game

// Red envelopes: the "random amount" of coins and oil of a common envelope
// (layer).
//
// The engine (redpackets.go) gives what the EN wiki fixes: the gems and coins
// of the 15 special ones, the common envelope's item and the skins at 15 and
// 25 opened. Of the common ones the wiki only says "random amount of coins
// and oil", without amounts: with this feature on each common envelope adds
// coins and oil between the bounds here.
//
// server/red_packets.json: {"enabled": true, "coins": [200, 1000], "oil": [50, 200]}
// Read the first time an envelope is opened.

import (
	"fmt"
	"math/rand/v2"
	"sync"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

type redPacketConfig struct {
	on          bool
	coins, oils [2]uint32
}

// redPacketSettings is red_packets.json, read the first time.
var redPacketSettings = sync.OnceValue(func() redPacketConfig {
	raw, err := gamedata.ServerFile("red_packets.json")
	if err != nil || raw == nil {
		return redPacketConfig{}
	}
	file := struct {
		Enabled bool      `json:"enabled"`
		Coins   [2]uint32 `json:"coins"`
		Oil     [2]uint32 `json:"oil"`
	}{}
	if err := gamedata.DecodeStrict(raw, &file); err != nil {
		logger.WithFields("RedPackets").Warn(fmt.Sprintf("red_packets.json: %v (ordinary envelopes give their goods only)", err))
		return redPacketConfig{}
	}
	if !file.Enabled {
		return redPacketConfig{}
	}
	config := redPacketConfig{on: true, coins: file.Coins, oils: file.Oil}
	logger.WithFields("RedPackets").Info(fmt.Sprintf("on: an ordinary red envelope also gives %d-%d coins and %d-%d oil", config.coins[0], config.coins[1], config.oils[0], config.oils[1]))
	return config
})

// localRedPacketExtras is a common envelope's random coins and oil: nothing
// with the feature off.
func localRedPacketExtras() []*protobuf.DROPINFO {
	settings := redPacketSettings()
	if !settings.on {
		return nil
	}
	between := func(bounds [2]uint32) uint32 {
		if bounds[1] <= bounds[0] {
			return bounds[0]
		}
		return bounds[0] + rand.Uint32N(bounds[1]-bounds[0]+1)
	}
	var drops [][]uint32
	if n := between(settings.coins); n > 0 {
		drops = append(drops, []uint32{dropTypeResource, ResourceGold, n})
	}
	if n := between(settings.oils); n > 0 {
		drops = append(drops, []uint32{dropTypeResource, ResourceOil, n})
	}
	return configDrops(drops)
}

// The layer comes in through the engine's extension points.
func init() {
	redPacketExtrasExt = localRedPacketExtras
}
