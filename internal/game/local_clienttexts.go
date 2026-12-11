//go:build !core

package game

// Client help texts that quote a value the server changed (local,
// 2026-11-30):
// the official text has the number written in
// by hand (gametip), so a server value changed in its JSON left the help
// saying the official one ("You may perform Analysis 2 times per day" with
// unlimited summons). Each text here is the official one with its numbers
// rewritten from the same settings the server uses, and goes to the client
// through ClientDerived: changing the JSON and running
// `client-tables` again keeps both sides saying the same.

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// gametipText is a gametip key's first "info" text, "" when it has none.
func gametipText(key string) string {
	tips, err := gametips()
	if err != nil {
		return ""
	}
	row, ok := tips[key]
	if !ok || len(row.Tip) == 0 {
		return ""
	}
	return row.Tip[0].Info
}

type gametipRow struct {
	Tip []struct {
		Info string `json:"info"`
	} `json:"tip"`
}

// gametips is the gametip table by key (the help texts), the rows whose
// tip is a list of pages.
var gametips = sync.OnceValues(func() (map[string]gametipRow, error) {
	rows, err := gamedata.GametipRows()
	if err != nil {
		return nil, err
	}
	tips := map[string]gametipRow{}
	for key, raw := range rows {
		var row gametipRow
		if json.Unmarshal(raw, &row) == nil {
			tips[key] = row
		}
	}
	return tips, nil
})

// worldBossNames are world_joint_boss_template's names by id.
var worldBossNames = sync.OnceValue(func() map[uint32]string {
	rows, err := gamedata.Table[struct {
		Name string `json:"name"`
	}]("world_joint_boss_template")
	names := map[uint32]string{}
	if err != nil {
		return names
	}
	for id, row := range rows {
		names[id] = strings.TrimSpace(row.Name)
	}
	return names
})

var (
	metaHelpDates    = regexp.MustCompile(`From <color=#92fc63>[^<]* to [^<]*</color>`)
	metaHelpAnalysis = regexp.MustCompile(`You may perform Analysis <color=#92fc63>\d+ times?</color> per day`)
	metaHelpCost     = regexp.MustCompile(`You need <color=#92fc63>\d+</color> META Coordinates`)
	metaHelpOil      = regexp.MustCompile(`From the second attempt onwards, the cost of each attempt will gradually drop from <color=#92fc63>\d+</color> Oil to <color=#92fc63>0</color> Oil\.`)
)

// clientTexts rewrites the help texts.
func clientTexts(set func(table, key, field string, value any), now time.Time) {
	if text := metaHelpText(now); text != "" {
		set("gametip", "world_boss_help_meta", "tip", []map[string]string{{"info": text}})
	}
}

// metaHelpText is the META Showdown help (world_boss_help_meta) with the
// season, its boss and the summons as world_boss.json sets them, "" when it
// says the same as the official one.
func metaHelpText(now time.Time) string {
	text := gametipText("world_boss_help_meta")
	if text == "" || !worldBossPlus.Enabled {
		return ""
	}
	out := text
	// the season: its boss and dates (season_rotation_days)
	if rotation, ok := worldBossRotation(); ok {
		boss := rotation.at(now)
		if start, end, ok := rotation.turn(boss, now); ok {
			// the last official season and its first turn are one span (as
			// worldBossClientSeasons gives the client)
			if state := worldBossTemplates[boss].State; boss == rotation.order[0] && start.Unix() == rotation.epoch && !state.Start.IsZero() {
				start = state.Start
			}
			date := func(t time.Time) string {
				t = t.In(gamedata.Zone())
				return fmt.Sprintf("%d/%d/%d", int(t.Month()), t.Day(), t.Year())
			}
			out = metaHelpDates.ReplaceAllString(out, fmt.Sprintf("From <color=#92fc63>%s to %s</color>", date(start), date(end.Add(-time.Second))))
			// the official text names the official season's boss (the
			// names in id order: one may be part of another)
			names := worldBossNames()
			if name := names[boss]; name != "" {
				for _, id := range slices.Sorted(maps.Keys(names)) {
					official := names[id]
					if official != "" && official != name && strings.Contains(out, official) && worldBossTemplates[id].State.Start.Before(now) {
						out = strings.ReplaceAll(out, official, name)
					}
				}
			}
		}
	}
	if worldBossInfiniteSummons() {
		out = metaHelpAnalysis.ReplaceAllString(out, "You may perform Analysis <color=#92fc63>as many times as you want</color> per day")
		out = metaHelpCost.ReplaceAllString(out, "You need <color=#92fc63>0</color> META Coordinates")
	}
	if worldBossFreeOil() {
		out = metaHelpOil.ReplaceAllString(out, "Later attempts don't require Oil either.")
	}
	if out == text {
		return ""
	}
	return out
}
