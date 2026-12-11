//go:build !core

package gamedata

// The War Archives of a rotation's time (local): the Archive held only the
// events archived by then, so a rotation closes the re_map_template entries
// added after its period starts (time "stop": the game locks them and the
// server refuses their stages). Without it an event could be live in the
// rotation and in the Archive at once. war_archives.json gives the day each
// entry first appeared in the EN data; an entry it doesn't list was there
// before that history starts and stays open.

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/ggmolly/belfast/internal/logger"
)

// warArchivesFile is the days the War Archives entries were added.
const warArchivesFile = "war_archives.json"

// archiveEpochRules close the War Archives entries added after rotation's
// period starts.
func archiveEpochRules(config RotationConfig, rotation RotationEntry) []Rule {
	start, _, ok := RotationPeriod(config, rotation)
	if !ok {
		return nil
	}
	raw, err := ServerFile(warArchivesFile)
	if err != nil || raw == nil {
		return nil
	}
	var file struct {
		Added map[string]string `json:"added"`
	}
	if err := DecodeStrict(raw, &file); err != nil {
		logger.WithFields("Rotation").Warn(fmt.Sprintf("%s: %v (the Archive stays whole)", warArchivesFile, err))
		return nil
	}
	var closed []uint32
	for key, day := range file.Added {
		id, err := strconv.ParseUint(key, 10, 32)
		added, errDay := time.ParseInLocation(time.DateOnly, day, start.Location())
		if err != nil || errDay != nil {
			logger.WithFields("Rotation").Warn(fmt.Sprintf("%s: entry %q, day %q: left open", warArchivesFile, key, day))
			continue
		}
		if added.After(start) {
			closed = append(closed, uint32(id))
		}
	}
	if len(closed) == 0 {
		return nil
	}
	slices.Sort(closed)
	stop, _ := json.Marshal("stop")
	logOverride("Rotation", fmt.Sprintf("rotation %s: %d War Archives entries added after %s closed", rotation.ID, len(closed), start.Format(time.DateOnly)), logger.LOG_LEVEL_INFO)
	return []Rule{{
		Comment: "rotation " + rotation.ID + ": War Archives entries added after its period starts",
		IDs:     closed,
		Set:     map[string]json.RawMessage{"time": stop},
	}}
}
