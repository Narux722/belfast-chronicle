//go:build !core

package game

// Sobres rojos: la "cantidad al azar" de oro y petróleo de un sobre común
// (capa).
//
// El motor (redpackets.go) da lo que la wiki EN fija: las gemas y el oro de
// los 15 especiales, el objeto del sobre común y las skins de 15 y 25
// abiertos. De los comunes la wiki solo dice "random amount of coins and
// oil", sin cantidades: con esta función prendida cada sobre común suma oro y
// petróleo entre los topes de acá.
//
// server/red_packets.json: {"enabled": true, "coins": [200, 1000], "oil": [50, 200]}
// Se lee la primera vez que se abre un sobre.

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

// redPacketSettings es red_packets.json, leído la primera vez.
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

// localRedPacketExtras es el oro y el petróleo al azar de un sobre común: nada
// con la función apagada.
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
