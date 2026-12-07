//go:build !core

package gamedata

// What the server's rules change in the config tables (table_overrides.json
// and the event rotation), against the client's own copy of the tables: the
// data dir plus the overlay (the rows of the client version, 9.3.397). The
// client never sees these rules, so it hides or shows things by its own data
// (a rotation's event "ended in 2024", a shop row out of its dates).
// `belfast client-tables` writes it as JSON and
// a client-side table patch is made from it,
// so the game reads the same rows as the server.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
)

// TableDiff is one table's changes: per row id, the fields the rules set to
// another value (Changed) and the rows they added (Added, whole rows).
type TableDiff struct {
	Changed map[string]map[string]json.RawMessage `json:"changed"`
	Added   map[string]json.RawMessage            `json:"added,omitempty"`
	// Rules are the comments of the table's rules, in order
	Rules []string `json:"rules"`
}

// ClientDiff is every table's TableDiff, for the tables some rule touches.
func ClientDiff() (map[string]TableDiff, error) {
	out, _, err := ClientDiffRows()
	return out, err
}

// ClientDiffRows is ClientDiff with the client's own rows of those tables
// (ClientRows), which it reads anyway.
func ClientDiffRows() (map[string]TableDiff, map[string]map[string]map[string]json.RawMessage, error) {
	out := map[string]TableDiff{}
	clientRows := map[string]map[string]map[string]json.RawMessage{}
	names := make([]string, 0, len(tableRules()))
	for name := range tableRules() {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		rules := tableRules()[name]
		if len(rules) == 0 {
			continue
		}
		raw, err := rawFile(name)
		if err != nil {
			return nil, nil, err
		}
		base := raw
		if overlay := overlayRule(name); overlay != nil {
			if base, _, _, err = applyRules(name, raw, []Rule{*overlay}); err != nil {
				return nil, nil, err
			}
		}
		effective, _, _, err := applyRules(name, base, rules)
		if err != nil {
			return nil, nil, err
		}
		before, err := rowsByKey(base)
		if err != nil {
			return nil, nil, fmt.Errorf("config table %s: %w", name, err)
		}
		after, err := rowsByKey(effective)
		if err != nil {
			return nil, nil, fmt.Errorf("config table %s: %w", name, err)
		}
		clientRows[name] = before
		diff := TableDiff{Changed: map[string]map[string]json.RawMessage{}, Added: map[string]json.RawMessage{}}
		for key, row := range after {
			old, ok := before[key]
			if !ok {
				whole, err := json.Marshal(row)
				if err != nil {
					return nil, nil, err
				}
				diff.Added[key] = whole
				continue
			}
			for field, value := range row {
				if !bytes.Equal(compactJSON(old[field]), compactJSON(value)) {
					if diff.Changed[key] == nil {
						diff.Changed[key] = map[string]json.RawMessage{}
					}
					diff.Changed[key][field] = value
				}
			}
		}
		for _, rule := range rules {
			diff.Rules = append(diff.Rules, rule.Comment)
		}
		out[name] = diff
	}
	return out, clientRows, nil
}

// ClientRows is the client's own copy of a table: the data dir plus the
// overlay, without the server's rules, keyed like rowsByKey.
func ClientRows(name string) (map[string]map[string]json.RawMessage, error) {
	raw, err := rawFile(name)
	if err != nil {
		return nil, err
	}
	if overlay := overlayRule(name); overlay != nil {
		if raw, _, _, err = applyRules(name, raw, []Rule{*overlay}); err != nil {
			return nil, err
		}
	}
	return rowsByKey(raw)
}

// rowsByKey reads a table's rows (either layout) keyed by their id, or by
// their name in the tables keyed by name (gameset).
func rowsByKey(raw []byte) (map[string]map[string]json.RawMessage, error) {
	out := map[string]map[string]json.RawMessage{}
	if len(raw) > 0 && raw[0] == '[' {
		var list []map[string]json.RawMessage
		if err := json.Unmarshal(raw, &list); err != nil {
			return nil, err
		}
		for _, row := range list {
			var id uint32
			if json.Unmarshal(row["id"], &id) == nil {
				out[strconv.FormatUint(uint64(id), 10)] = row
			}
		}
		return out, nil
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil {
		return nil, err
	}
	for key, value := range object {
		var row map[string]json.RawMessage
		if json.Unmarshal(value, &row) == nil {
			out[key] = row
		}
	}
	return out, nil
}
