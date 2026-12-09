//go:build !core

package game

// Construction times without a source (layer).
//
// The limited banners' ships that have no time in build_times.json
// (upstream's Cargo) nor in build_times.wiki.json (the wikis, engine) take the
// median of their rarity (the layer's choice). Without a time, the engine
// doesn't draw them.
//
// server/build_times.local.json: {"enabled": true, "<template id>": seconds, ...}

import (
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// localBuildTimes adds to times (replacing none) the times of
// build_times.local.json with the feature on.
func localBuildTimes(times map[uint32]uint32) error {
	raw, err := gamedata.ServerFile("build_times.local.json")
	if err != nil || raw == nil {
		return err
	}
	var file map[string]json.RawMessage
	if err := gamedata.DecodeStrict(raw, &file); err != nil {
		return fmt.Errorf("build times (local): %w", err)
	}
	var enabled bool
	if json.Unmarshal(file["enabled"], &enabled) != nil || !enabled {
		return nil
	}
	for key, value := range file {
		id, err := strconv.ParseUint(key, 10, 32)
		if err != nil {
			continue // "_comment", "enabled"
		}
		var seconds uint32
		if json.Unmarshal(value, &seconds) == nil && seconds > 0 && times[uint32(id)] == 0 {
			times[uint32(id)] = seconds
		}
	}
	return nil
}

// The layer comes in through the engine's extension points.
func init() {
	buildTimesExt = localBuildTimes
}
