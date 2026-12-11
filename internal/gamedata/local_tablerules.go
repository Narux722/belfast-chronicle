//go:build !core

package gamedata

// The local layer's rules on the config tables: table_overrides.json (the
// server folder's and, with a profile, the profile's: local_profile.go),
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
	"sort"
	"strings"
	"sync"

	"github.com/ggmolly/belfast/internal/logger"
)

// overridesFile is the rules file, in the region's server dir.
const overridesFile = "table_overrides.json"

// namedRule is a rule of table_overrides.json with its optional name: a
// profile's rule named like one of the server folder's takes its place.
// A rule without "name" whose comment starts with "[<name>] " is named
// that way, so the server folder can name its rules in a form any version
// of the server reads.
type namedRule struct {
	Name string `json:"name,omitempty"`
	Rule
}

// commentName is the "[<name>] " a comment starts with, "" when none.
func commentName(comment string) string {
	if !strings.HasPrefix(comment, "[") {
		return ""
	}
	end := strings.Index(comment, "] ")
	if end < 2 || strings.ContainsAny(comment[1:end], "[] ") {
		return ""
	}
	return comment[1:end]
}

// readRulesFile reads one table_overrides.json, by table. A missing file is
// no rules; a broken file or table is left out (and logged when loud), so a
// typo never keeps the server from starting with the official data.
func readRulesFile(path string, loud bool) map[string][]namedRule {
	out := map[string][]namedRule{}
	complain := func(message string) {
		if loud {
			logOverride("Load", message, logger.LOG_LEVEL_ERROR)
		}
	}
	raw, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return out
	case err != nil:
		complain(fmt.Sprintf("%s: %v (ignored)", path, err))
		return out
	}
	var file map[string]json.RawMessage
	if err := json.Unmarshal(raw, &file); err != nil {
		complain(fmt.Sprintf("%s: %v (ignored)", path, err))
		return out
	}
	for table, value := range file {
		if table == "" || table[0] == '_' { // "_comment" keys
			continue
		}
		var list []namedRule
		if err := DecodeStrict(value, &list); err != nil {
			complain(fmt.Sprintf("%s: %s: %v (ignored)", path, table, err))
			continue
		}
		for i := range list {
			if list[i].Name == "" {
				list[i].Name = commentName(list[i].Comment)
			}
		}
		out[table] = list
	}
	return out
}

// configRuleFiles are table_overrides.json's rules as written, by table: the
// server folder's with the active profile's laid over them, and the name of
// what was read.
func configRuleFiles(loud bool) (map[string][]namedRule, string) {
	files := readRulesFile(filepath.Join(RegionDir(), "server", overridesFile), loud)
	if dir := ProfileDir(); dir != "" {
		return mergeProfileRules(files, readRulesFile(filepath.Join(dir, overridesFile), loud)),
			fmt.Sprintf("%s (profile %q)", overridesFile, ProfileName())
	}
	return files, overridesFile
}

// mergeProfileRules lays a profile's rules over the server folder's: per
// table, a rule named like one of the folder's takes its place (in its
// position), any other one goes after the folder's, in the profile's order.
func mergeProfileRules(base, profile map[string][]namedRule) map[string][]namedRule {
	for table, list := range profile {
		for _, rule := range list {
			if rule.Name != "" {
				replaced := false
				for i := range base[table] {
					if base[table][i].Name == rule.Name {
						base[table][i] = rule
						replaced = true
						break
					}
				}
				if replaced {
					continue
				}
			}
			base[table] = append(base[table], rule)
		}
	}
	return base
}

// configRules are table_overrides.json's enabled rules, by table: the server
// folder's with the active profile's laid over them. Read once.
var configRules = sync.OnceValue(func() map[string][]Rule {
	files, source := configRuleFiles(true)
	tables := make([]string, 0, len(files))
	for table := range files {
		tables = append(tables, table)
	}
	sort.Strings(tables)
	rules := map[string][]Rule{}
	for _, table := range tables {
		list := files[table]
		on := make([]Rule, 0, len(list))
		for _, rule := range list {
			if !rule.Disabled {
				on = append(on, rule.Rule)
			}
		}
		rules[table] = on
		message := fmt.Sprintf("%s: %d rules on %s", source, len(on), table)
		if off := len(list) - len(on); off > 0 {
			message += fmt.Sprintf(" (%d disabled)", off)
		}
		logOverride("Load", message, logger.LOG_LEVEL_INFO)
	}
	return rules
})

// tableRules are the rules of every table: table_overrides.json's, then the
// deleted event runs' and the event rotation's. Read once.
var tableRules = sync.OnceValue(func() map[string][]Rule {
	rules := map[string][]Rule{}
	for table, list := range configRules() {
		rules[table] = append(rules[table], list...)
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
