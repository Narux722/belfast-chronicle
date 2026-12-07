//go:build !core

package gamedata

// Deleted events (local layer, 2026-12-02): the client 9.3.397 keeps only the
// latest run of each event, and the rows of the runs it deleted (activities,
// their tasks and their maps) come back from the EN history of AzurLaneData. They are
// added to the server's tables like any other rule, so the rotation can open
// them; `belfast client-tables` sees them as
// added rows, so a client patched with its output has them too.
//
// The rows keep their official windows (every one ended before 2024-11): only
// an active rotation opens them. "enabled": false leaves the tables as the
// client's.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"github.com/ggmolly/belfast/internal/logger"
)

// DeletedEventsFile is the rows file, in the region's server dir.
const DeletedEventsFile = "deleted_events.json"

// deletedEvents is the file's rule per table (rows added, never replaced: a
// row the client has wins). Read once; a broken file is logged and ignored.
var deletedEvents = sync.OnceValue(func() map[string]*Rule {
	raw, err := os.ReadFile(filepath.Join(RegionDir(), "server", DeletedEventsFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		logOverride("DeletedEvents", fmt.Sprintf("%s: %v (ignored)", DeletedEventsFile, err), logger.LOG_LEVEL_ERROR)
		return nil
	}
	var file struct {
		Enabled bool                                  `json:"enabled"`
		Tables  map[string]map[string]json.RawMessage `json:"tables"`
	}
	if err := DecodeStrict(raw, &file); err != nil {
		logOverride("DeletedEvents", fmt.Sprintf("%s: %v (ignored: this feature stays off)", DeletedEventsFile, err), logger.LOG_LEVEL_ERROR)
		return nil
	}
	if !file.Enabled {
		logOverride("DeletedEvents", "disabled", logger.LOG_LEVEL_INFO)
		return nil
	}
	rules := map[string]*Rule{}
	names := make([]string, 0, len(file.Tables))
	for name, rows := range file.Tables {
		if len(rows) == 0 {
			continue
		}
		rules[name] = &Rule{Comment: "deleted events (" + DeletedEventsFile + ")", Add: rows}
		names = append(names, fmt.Sprintf("%s %d", name, len(rows)))
	}
	sort.Strings(names)
	logOverride("DeletedEvents", fmt.Sprintf("rows of deleted runs: %v", names), logger.LOG_LEVEL_INFO)
	return rules
})

// deletedEventsRule is a table's rule, or nil.
func deletedEventsRule(name string) *Rule {
	return deletedEvents()[name]
}

// deletedEventsRules are the rules of every table, for tableRules.
func deletedEventsRules() map[string][]Rule {
	out := map[string][]Rule{}
	for name, rule := range deletedEvents() {
		out[name] = []Rule{*rule}
	}
	return out
}
