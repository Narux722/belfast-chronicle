//go:build !core

package game

// Tiempos de construcción sin fuente (capa).
//
// Las naves de banners limitados que no tienen tiempo ni en build_times.json
// (la Cargo de upstream) ni en build_times.wiki.json (las wikis, motor)
// toman la mediana de su rareza (elección de la capa).
// Sin tiempo, el motor no las sortea.
//
// server/build_times.local.json: {"enabled": true, "<id de plantilla>": segundos, ...}

import (
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// localBuildTimes agrega a times (sin reemplazar ninguno) los tiempos de
// build_times.local.json con la función prendida.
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
