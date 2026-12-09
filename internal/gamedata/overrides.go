package gamedata

// Overrides of the config tables kept apart from the data dir's own files,
// so updating the data (git pull) never conflicts with them (motor:
// the overlay of a newer client version; the rules are the local
// layer's). The sources, all in <data dir>/<region>/server:
//
//   - overlay/<table>.json: the rows of the client 9.3.397 the data dir lacks
//     or has older (motor);
//
//   - table_overrides.json: per table, a list of rules applied in order to the
//     table's rows. A rule picks rows by id ("ids") and/or by field values
//     ("where": field -> accepted values, every field must match one) and
//     overwrites fields ("set": field -> new value). A rule with neither ids
//     nor where applies to every row.
//
//     {"shop_template": [
//       {"comment": "...", "where": {"genre": ["gem_shop"]}, "set": {"time": "always"}}
//     ]}
//
//   - event_rotation.json: the event rotation (rotation.go), compiled into
//     rules on activity_template (and any table its events list).
//
// Rules only change what the server reads: the client keeps its own copy of
// the tables, so what it shows (a shop's list, an event's banner) may still
// follow the official data.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"

	"github.com/ggmolly/belfast/internal/logger"
)

// Rule is one override of a table's rows. Add holds whole rows (by id) the
// table lacks, e.g. rows of a newer client version than the data dir's:
// they are added before any rule applies (a row the table already has is
// left as it is), so later rules see them too.
type Rule struct {
	Comment string `json:"comment,omitempty"`
	// Disabled leaves the rule out, to turn one off without deleting it
	Disabled bool     `json:"disabled,omitempty"`
	IDs      []uint32 `json:"ids,omitempty"`
	// Keys pick rows by key, for the tables keyed by name (gameset's
	// "max_gold"): those rows are only ever picked this way (local,
	// 2026-11-30)
	Keys  []string                     `json:"keys,omitempty"`
	Where map[string][]json.RawMessage `json:"where,omitempty"`
	Set   map[string]json.RawMessage   `json:"set,omitempty"`
	Add   map[string]json.RawMessage   `json:"add,omitempty"`
	// replace: Add's rows also replace the ones the table has (the overlay)
	replace bool
}

// picks is whether the rule may pick a row by its key alone: its fields are
// left to matches.
func (rule Rule) picks(key string, id uint32, numeric bool) bool {
	if len(rule.Keys) > 0 {
		if !slices.Contains(rule.Keys, key) {
			return false
		}
	} else if !numeric {
		return false
	}
	return len(rule.IDs) == 0 || slices.Contains(rule.IDs, id)
}

// matches is whether the rule picks the row (id, fields).
func (rule Rule) matches(key string, id uint32, numeric bool, row map[string]json.RawMessage) bool {
	if !rule.picks(key, id, numeric) {
		return false
	}
	for field, accepted := range rule.Where {
		value, ok := row[field]
		if !ok {
			return false
		}
		value = compactJSON(value)
		if !slices.ContainsFunc(accepted, func(want json.RawMessage) bool {
			return bytes.Equal(compactJSON(want), value)
		}) {
			return false
		}
	}
	return true
}

func compactJSON(raw json.RawMessage) json.RawMessage {
	var out bytes.Buffer
	if json.Compact(&out, raw) != nil {
		return raw
	}
	return out.Bytes()
}

func logOverride(event, message string, level int) {
	logger.LogEvent("Overrides", event, message, level)
}

// overlayDir is where the rows of a newer client version live, one file per
// table (server/overlay/<table>.json: {"<id>": row}), made from a
// newer client's tables: the rows the data dir lacks or has
// older. They replace or add rows before the rules apply.
const overlayDir = "overlay"

// overlayRule reads a table's overlay as a rule that adds its rows, nil when
// it has none.
func overlayRule(name string) *Rule {
	raw, err := os.ReadFile(filepath.Join(RegionDir(), "server", overlayDir, name+".json"))
	if err != nil {
		return nil
	}
	var rows map[string]json.RawMessage
	if err := json.Unmarshal(raw, &rows); err != nil || len(rows) == 0 {
		if err != nil {
			logOverride("Overlay", fmt.Sprintf("%s/%s.json: %v (ignored)", overlayDir, name, err), logger.LOG_LEVEL_ERROR)
		}
		return nil
	}
	return &Rule{Comment: "overlay", Add: rows, replace: true}
}

// applyOverrides applies the table's overlay and rules to its raw rows (the
// object keyed by id or the list of rows layout), as is when it has none.
func applyOverrides(name string, raw []byte) ([]byte, error) {
	rules := tableRulesExt(name) // motor: an extension point (motor_ext.go)
	if overlay := overlayRule(name); overlay != nil {
		rules = append([]Rule{*overlay}, rules...)
	}
	out, added, changed, err := applyRules(name, raw, rules)
	if err != nil || len(rules) == 0 {
		return out, err
	}
	logOnce(name, fmt.Sprintf("%s: %d rows added or replaced, %d rows changed by %d rules", name, added, changed, len(rules)))
	return out, nil
}

// applyRules applies rules to a table's raw rows: the rows it added or
// replaced and the ones a Set changed. The rotation uses it with the overlay
// alone (the full rules aren't built yet then).
func applyRules(name string, raw []byte, rules []Rule) ([]byte, int, int, error) {
	if len(rules) == 0 {
		return raw, 0, 0, nil
	}
	changed := 0
	byKey := slices.ContainsFunc(rules, func(rule Rule) bool { return len(rule.Keys) > 0 })
	// a rule that only adds rows (the overlay) changes no field
	var setters []Rule
	for _, rule := range rules {
		if len(rule.Set) > 0 {
			setters = append(setters, rule)
		}
	}
	apply := func(key string, id uint32, numeric bool, row map[string]json.RawMessage) bool {
		touched := false
		for _, rule := range setters {
			if rule.matches(key, id, numeric, row) {
				for field, value := range rule.Set {
					row[field] = value
				}
				touched = true
			}
		}
		if touched {
			changed++
		}
		return touched
	}
	added := 0
	var out []byte
	var err error
	if raw[0] == '[' {
		var list []map[string]json.RawMessage
		if err := json.Unmarshal(raw, &list); err != nil {
			return raw, 0, 0, nil // not rows of fields: leave it to the decoder
		}
		have := map[string]int{} // id -> index in list
		for i, row := range list {
			var id uint32
			if json.Unmarshal(row["id"], &id) == nil {
				have[strconv.FormatUint(uint64(id), 10)] = i
			}
		}
		for _, rule := range rules {
			for key, value := range rule.Add {
				var row map[string]json.RawMessage
				index, exists := have[key]
				if (exists && !rule.replace) || json.Unmarshal(value, &row) != nil {
					continue
				}
				if _, ok := row["id"]; !ok {
					row["id"] = json.RawMessage(key)
				}
				if exists {
					list[index] = row
				} else {
					list = append(list, row)
					have[key] = len(list) - 1
				}
				added++
			}
		}
		for _, row := range list {
			var id uint32
			if json.Unmarshal(row["id"], &id) == nil {
				apply(strconv.FormatUint(uint64(id), 10), id, true, row)
			}
		}
		out, err = json.Marshal(list)
	} else {
		var object map[string]json.RawMessage
		if err := json.Unmarshal(raw, &object); err != nil {
			return raw, 0, 0, nil
		}
		for _, rule := range rules {
			for key, value := range rule.Add {
				if _, have := object[key]; have && !rule.replace {
					continue
				}
				object[key] = value
				added++
			}
		}
		// only the rows a rule may pick by their key are decoded, and only
		// the ones it changes are written again: the others stay as they are
		for key, value := range object {
			if len(setters) == 0 {
				break
			}
			id, err := strconv.ParseUint(key, 10, 32)
			numeric := err == nil
			if !numeric && !byKey {
				continue
			}
			if !slices.ContainsFunc(setters, func(rule Rule) bool { return rule.picks(key, uint32(id), numeric) }) {
				continue
			}
			var row map[string]json.RawMessage
			if json.Unmarshal(value, &row) != nil {
				continue
			}
			if apply(key, uint32(id), numeric, row) {
				if object[key], err = joinFields(row); err != nil {
					return nil, 0, 0, err
				}
			}
		}
		out, err = joinRows(object)
	}
	if err != nil {
		return nil, 0, 0, fmt.Errorf("config table %s: overrides: %w", name, err)
	}
	return out, added, changed, nil
}

// joinFields writes a changed row back as an object, its fields in name order
// and each value as it was read or as the rule gave it, less the spaces
// around its parts. The fields no rule set stay what they were byte for
// byte: json.Marshal would escape the <, > and & inside them, and what
// compares a table with and without its rules (the client's tables) would
// take every such field of a changed row for a change.
func joinFields(row map[string]json.RawMessage) (json.RawMessage, error) {
	names := make([]string, 0, len(row))
	for name := range row {
		names = append(names, name)
	}
	slices.Sort(names)
	var out bytes.Buffer
	out.WriteByte('{')
	for i, name := range names {
		key, err := json.Marshal(name)
		if err != nil {
			return nil, err
		}
		if i > 0 {
			out.WriteByte(',')
		}
		out.Write(key)
		out.WriteByte(':')
		if err := json.Compact(&out, row[name]); err != nil {
			return nil, err
		}
	}
	out.WriteByte('}')
	return out.Bytes(), nil
}

// joinRows writes the rows of a table back as the object keyed by id, in key
// order. The rows are JSON already, read from a file or just encoded: they
// go in as they are.
func joinRows(object map[string]json.RawMessage) ([]byte, error) {
	keys := make([]string, 0, len(object))
	size := 2
	for key, row := range object {
		keys = append(keys, key)
		size += len(key) + len(row) + 4
	}
	slices.Sort(keys)
	out := make([]byte, 0, size)
	out = append(out, '{')
	for i, key := range keys {
		name, err := json.Marshal(key)
		if err != nil {
			return nil, err
		}
		if i > 0 {
			out = append(out, ',')
		}
		out = append(out, name...)
		out = append(out, ':')
		out = append(out, object[key]...)
	}
	return append(out, '}'), nil
}

var logged sync.Map

// logOnce logs a table's override summary the first time it is read (tables
// are read by several features).
func logOnce(table, message string) {
	if _, seen := logged.LoadOrStore(table, true); !seen {
		logOverride("Apply", message, logger.LOG_LEVEL_INFO)
	}
}
