//go:build !core

package gamedata

// The local layer's rules on the config tables: table_overrides.json,
// the rows of the deleted event runs (local_deletedevents.go) and the event
// rotation's (local_rotation.go), applied after the overlay (overrides.go) to
// what the server reads.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/ggmolly/belfast/internal/logger"
)

// overridesFile is the rules file, in the region's server dir.
const overridesFile = "table_overrides.json"

// tableRules are the rules of every table: table_overrides.json's, then the
// event rotation's. Read once; a broken file is logged and ignored, so a
// typo never keeps the server from starting with the official data.
var tableRules = sync.OnceValue(func() map[string][]Rule {
	rules := map[string][]Rule{}
	raw, err := os.ReadFile(filepath.Join(RegionDir(), "server", overridesFile))
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		logOverride("Load", fmt.Sprintf("%s: %v (ignored)", overridesFile, err), logger.LOG_LEVEL_ERROR)
	default:
		var file map[string]json.RawMessage
		if err := json.Unmarshal(raw, &file); err != nil {
			logOverride("Load", fmt.Sprintf("%s: %v (ignored)", overridesFile, err), logger.LOG_LEVEL_ERROR)
			break
		}
		for table, value := range file {
			if table == "" || table[0] == '_' { // "_comment" keys
				continue
			}
			var list []Rule
			if err := DecodeStrict(value, &list); err != nil {
				logOverride("Load", fmt.Sprintf("%s: %s: %v (ignored)", overridesFile, table, err), logger.LOG_LEVEL_ERROR)
				continue
			}
			on := list[:0]
			for _, rule := range list {
				if !rule.Disabled {
					on = append(on, rule)
				}
			}
			rules[table] = append(rules[table], on...)
			message := fmt.Sprintf("%s: %d rules on %s", overridesFile, len(on), table)
			if off := len(list) - len(on); off > 0 {
				message += fmt.Sprintf(" (%d disabled)", off)
			}
			logOverride("Load", message, logger.LOG_LEVEL_INFO)
		}
	}
	// the rows of the event runs the client deleted (local_deletedevents.go),
	// before the rotation, which may open them
	for table, list := range deletedEventsRules() {
		rules[table] = append(rules[table], list...)
	}
	rotation, err := rotationRules()
	if err != nil {
		logOverride("Rotation", fmt.Sprintf("%s: %v (ignored, official calendar)", RotationFile, err), logger.LOG_LEVEL_ERROR)
	}
	for table, list := range rotation {
		rules[table] = append(rules[table], list...)
	}
	return rules
})

// localTableRules is a table's rules (applyOverrides' hook).
func localTableRules(name string) []Rule {
	return tableRules()[name]
}

func init() { tableRulesExt = localTableRules }
