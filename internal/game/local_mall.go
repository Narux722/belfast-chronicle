//go:build !core

package game

// The Luxury Bay mall's attribute roll (local,
// 2026-12-01). The engine runs the mall as the client does
// (mall.go), its floors' income included (MallUtil and gameset
// activity_mall_profit_factor); what a Manjuu's attributes come out as has
// no source: here each is drawn evenly within its activity_mall_staff_template
// attr range. Off, the mall can't give a Manjuu attributes (cmd 8 refused).
// Read the first time a Manjuu's attributes are asked for.
//
// data/<region>/server/mall.json:
//
//	{"enabled": true}

import (
	"fmt"
	"math/rand/v2"
	"sync"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

// mallLayer is whether mall.json is on (no file, enabled false or an error
// in it: off, logged).
var mallLayer = sync.OnceValue(func() bool {
	raw, err := gamedata.ServerFile("mall.json")
	if err != nil || raw == nil {
		return false
	}
	var config struct {
		Enabled bool `json:"enabled"`
	}
	if err := gamedata.DecodeStrict(raw, &config); err != nil {
		logger.WithFields("Mall").Warn(fmt.Sprintf("mall.json: %v (no Manjuu attributes)", err))
		return false
	}
	logger.WithFields("Mall").Info(fmt.Sprintf("Manjuu attributes rolled evenly within their ranges: %v", config.Enabled))
	return config.Enabled
})

// localMallStaffAttrs are a Manjuu's attributes, each even within its
// [lo, hi]; false when this layer is off.
func localMallStaffAttrs(ranges [][]uint32) ([]uint32, bool) {
	if !mallLayer() {
		return nil, false
	}
	attrs := make([]uint32, len(ranges))
	for i, r := range ranges {
		if len(r) == 2 && r[1] >= r[0] {
			attrs[i] = r[0] + rand.Uint32N(r[1]-r[0]+1)
		}
	}
	return attrs, true
}

// The layer comes in through the engine's extension points.
func init() {
	mallStaffAttrsExt = localMallStaffAttrs
}
