//go:build !core

package game

// The event PT the game shows before a battle (local, 2026-11-30).
// The chapter info
// (LevelInfoView.getChapterAwards, icon and amount) and the fleet screen
// before an enemy (ChapterPreCombatLayer, icon only) list
// expedition_activity_template pt_drop_display entries {activity, type, id,
// count} of the expeditions of the chapter, the ones whose activity runs.
// The server pays its own PT (event_pt.json's formula and the official rows
// x table_multiplier, eventPTBattleDrops; the companion pages' trust,
// companiontrust.go): most expeditions had no row (no icon) and the rows there
// were said the official amount, many in the old 3-value form, which the
// chapter info can't read and the fleet screen hangs on (oldptboss.go).
//
// For every expedition of the chapters of the open events, and the bosses
// that give a companion page's trust or a Puzzle Connect page's fragments,
// the client gets the entries of what the
// server pays, 4 values each, the map's activity as the one that runs. A boss
// that pays the same thing for two pages (the Energy Fragments of an event's
// points and the campaign's of its puzzle page) has one entry with both: the
// game shows a single one of each thing. Only
// the client's table changes (ClientDerived): the server's copy stays the
// official one it scales.

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// eventPTFromServer tells whether an open event is paid by event_pt_drops.json: the
// client's own rows of its bosses are empty.
func eventPTFromServer(now time.Time) bool {
	for _, entries := range eventPTDropsWithoutClient() {
		for _, entry := range entries {
			if _, open := openActivity(entry[0], now); open {
				return true
			}
		}
	}
	return false
}

// clientEventPT sets pt_drop_display of the expeditions that pay PT now.
func clientEventPT(set func(table, key, field string, value any), now time.Time) {
	id := func(n uint32) string { return strconv.FormatUint(uint64(n), 10) }
	companions := slices.DeleteFunc(slices.Clone(companionPages()), func(page companionPage) bool {
		_, open := openActivity(page.Activity, now)
		return !open
	})
	puzzle := slices.ContainsFunc(openActivities(now), func(page activityConfig) bool { return page.Type == activityTypePuzzleConnect })
	if !eventPTChangesPay() && len(companions) == 0 && !puzzle && !eventPTFromServer(now) {
		return
	}
	known := expeditionActivityRows()
	rows := map[uint32][][]uint32{}
	for _, chapterID := range sortedChapterIDs() {
		template := chapterTemplates[chapterID]
		activity, eventMap := eventMapActivities()[template.mapID]
		if eventMap {
			if _, open := openActivity(activity, now); !open {
				eventMap = false
			}
		}
		// what a battle of this chapter pays, one entry of each thing
		var paid [][]uint32
		same := func(entries [][]uint32, entry []uint32) int {
			return slices.IndexFunc(entries, func(e []uint32) bool { return e[1] == entry[1] && e[2] == entry[2] })
		}
		pay := func(drops []*protobuf.DROPINFO, act uint32) {
			for _, drop := range drops {
				entry := []uint32{act, drop.GetType(), drop.GetId(), drop.GetNumber()}
				if i := same(paid, entry); i < 0 {
					paid = append(paid, entry)
				} else {
					paid[i][3] += entry[3]
				}
			}
		}
		// an enemy several chapters have lists what the best of them pays
		list := func(expedition uint32) {
			for _, entry := range paid {
				if i := same(rows[expedition], entry); i < 0 {
					rows[expedition] = append(rows[expedition], entry)
				} else if entry[3] > rows[expedition][i][3] {
					rows[expedition][i] = entry
				}
			}
			paid = nil
		}
		for _, boss := range everyBossOf(template) {
			if eventMap {
				pay(eventPTBattleDrops(template, boss, true, now), activity)
			} else {
				// other maps' bosses: the official entries that pay now, each
				// with its activity (the fireworks' stars on the campaign)
				for _, entry := range eventPTTables()[boss] {
					if drop := eventPTEntryDrop(entry, clientTableScale(), now); drop != nil {
						pay([]*protobuf.DROPINFO{drop}, entry[0])
					}
				}
			}
			for _, page := range companions {
				if drop := companionPageTrust(page, template, boss, now); drop != nil {
					pay([]*protobuf.DROPINFO{drop}, page.Activity)
				}
			}
			// the Puzzle Connect fragments of a campaign boss (puzzleconnect.go)
			// in activity order: the row lists its entries as added
			fragments := puzzleConnectPageFragments(template, now)
			for _, activity := range slices.Sorted(maps.Keys(fragments)) {
				pay(fragments[activity], activity)
			}
			list(boss)
		}
		if !eventMap {
			continue
		}
		var others []uint32
		for _, enemy := range template.enemies {
			others = append(others, enemy.id)
		}
		others = append(append(others, template.elites...), template.ambushes...)
		for _, expedition := range others {
			pay(eventPTBattleDrops(template, expedition, false, now), activity)
			list(expedition)
		}
	}
	keys := mapsKeys(rows)
	slices.Sort(keys)
	for _, expedition := range keys {
		key := id(expedition)
		if !known[expedition] {
			// a row the client lacks: a whole one
			set("expedition_activity_template", key, "id", expedition)
			set("expedition_activity_template", key, "bonus_rate", 0)
			set("expedition_activity_template", key, "bonus_time", 0)
		}
		set("expedition_activity_template", key, "pt_drop_display", rows[expedition])
	}
}

// everyBossOf are a chapter's bosses, also the ones that come one after another
// (chapterbosses.go), which the chapter info lists too (getChapterAwards).
func everyBossOf(template *chapterTemplate) []uint32 {
	bosses := slices.Clone(template.bosses)
	for _, boss := range template.stageBosses {
		bosses = append(bosses, boss.expedition)
	}
	return bosses
}

// eventPTChangesPay tells whether event_pt.json changes what a battle pays:
// off, or with no PT of its own (base 0) and the official drops x1, the game
// keeps its own lists.
func eventPTChangesPay() bool {
	settings := eventPTSettings()
	return settings.on && (settings.base > 0 || settings.tableMultiplier != 1)
}

// clientTableScale is what the official per-enemy drops are paid times:
// event_pt.json's table_multiplier with the layer on (localEventPT), else 1.
func clientTableScale() float64 {
	if settings := eventPTSettings(); settings.on {
		return settings.tableMultiplier
	}
	return 1
}

// expeditionActivityIDs are every expedition_activity_template id.
var expeditionActivityIDs = sync.OnceValue(func() map[uint32]bool {
	rows, err := gamedata.Table[struct{}]("expedition_activity_template")
	ids := map[uint32]bool{}
	if err != nil {
		return ids
	}
	for id := range rows {
		ids[id] = true
	}
	return ids
})

// expeditionActivityRows are the expedition_activity_template ids the
// client's table has.
func expeditionActivityRows() map[uint32]bool {
	known := map[uint32]bool{}
	for id := range eventPTTables() {
		known[id] = true
	}
	for id := range expeditionActivityIDs() {
		known[id] = true
	}
	return known
}

// sortedChapterIDs are chapterTemplates' ids in order.
func sortedChapterIDs() []uint32 {
	ids := make([]uint32, 0, len(chapterTemplates))
	for id := range chapterTemplates {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

func mapsKeys[V any](m map[uint32]V) []uint32 {
	keys := make([]uint32, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

// clientTaskAwards are the missions' awards the server gives where the client's
// table says others (taskawards.go).
func clientTaskAwards(set func(table, key, field string, value any)) {
	for _, id := range slices.Sorted(maps.Keys(officialTaskAwards())) {
		set("task_data_template", strconv.FormatUint(uint64(id), 10), "award_display", officialTaskAwards()[id])
	}
}

// clientMiniGameRounds are the lists the mini-games' screens show of what each
// round gives, for the hubs whose rounds give another (minigamestagedrops.go):
// one prize a round, the first.
func clientMiniGameRounds(set func(table, key, field string, value any)) {
	for _, id := range slices.Sorted(maps.Keys(miniGames)) {
		game := miniGames[id]
		rounds, ok := miniGameStageDrops().hubs[game.HubID]
		if !ok || len(game.stages) == 0 {
			continue
		}
		shown := make([][]uint32, 0, len(rounds))
		for _, drops := range rounds {
			if len(drops) > 0 {
				shown = append(shown, drops[0])
			}
		}
		if len(shown) != len(rounds) || slices.EqualFunc(shown, game.stages, slices.Equal) {
			continue
		}
		simple := map[string]any{}
		if json.Unmarshal(game.SimpleConfigData, &simple) != nil {
			continue
		}
		list := "drop_ids"
		if _, named := simple[list]; !named {
			list = "drop"
		}
		simple[list] = shown
		set("mini_game", strconv.FormatUint(uint64(id), 10), "simple_config_data", simple)
	}
}
