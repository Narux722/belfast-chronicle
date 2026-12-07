//go:build !core

package game

// Old events' bosses hang the client before the battle (local, 2026-11-29).
// The pre-combat screen (ChapterPreCombatLayer
// updateStageView) adds to the stage's drops its expedition_activity_template
// pt_drop_display while that row's activity runs, reading each entry as
// {activity, drop type, id, count}. 309 rows, the bosses of 42 old events
// (r04's Sea of Stars and Snowrealm among them), keep the old 3 value form
// {activity, resource, count}: the resource is taken as a drop type, the drop
// has no config, and the screen stops ("attempt to index a nil value",
// Drop:getDropRarity). Officially those activities never run again; a
// rotation reopens them.
//
// The client skips that screen in Clearing Mode with its "auto battle"
// toggle on (LevelStageView: IsSkipPrecombat = isLoop and
// ChapterProxy:GetSkipPrecombat, the toggle shown only when the chapter's
// loop_flag is 1). So a sortie into a chapter with such a boss, while that
// row's activity is open, runs with loop_flag 1 (on the server that only
// means no ambushes, chapterstars.go). The player turns the toggle on once in
// the map (the client keeps it) and fights the boss without that screen.
// data/EN/ShareCfg/expedition_activity_template.json is the client's table
// (added, it isn't in Belfast's data).

import (
	"encoding/json"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// oldPTExpeditions are the expeditions with an old form pt_drop_display row,
// and its activities.
var oldPTExpeditions = sync.OnceValue(func() map[uint32][]uint32 {
	rows, err := gamedata.Table[struct {
		PTDropDisplay json.RawMessage `json:"pt_drop_display"`
	}]("expedition_activity_template")
	old := map[uint32][]uint32{}
	if err != nil {
		return old
	}
	for id, row := range rows {
		var entries [][]uint32
		if json.Unmarshal(row.PTDropDisplay, &entries) != nil {
			continue
		}
		for _, entry := range entries {
			if len(entry) == 3 {
				old[id] = append(old[id], entry[0])
			}
		}
	}
	return old
})

// oldPTRowsConverted: the client gets the old form rows in the current one
// ({activity, DROP_TYPE_RESOURCE, resource, count}) through
// `client-tables` (ClientDerived, oldPTClientRows), so its pre-combat screen
// reads them and no sortie needs Clearing Mode any more (2026-12-04: the forced
// Clearing Mode left 80 campaign stages and the event maps of r05 without
// ambushes, and the user's submarines off the map).
const oldPTRowsConverted = true

// oldPTClientRows are the expedition_activity_template rows with an old form
// pt_drop_display entry, each entry in the current form.
func oldPTClientRows() map[uint32][][]uint32 {
	rows, err := gamedata.Table[struct {
		PTDropDisplay json.RawMessage `json:"pt_drop_display"`
	}]("expedition_activity_template")
	out := map[uint32][][]uint32{}
	if err != nil {
		return out
	}
	for id, row := range rows {
		var entries [][]uint32
		if json.Unmarshal(row.PTDropDisplay, &entries) != nil {
			continue
		}
		converted, changed := make([][]uint32, 0, len(entries)), false
		for _, entry := range entries {
			if len(entry) == 3 {
				entry, changed = []uint32{entry[0], dropTypeResource, entry[1], entry[2]}, true
			}
			converted = append(converted, entry)
		}
		if changed {
			out[id] = converted
		}
	}
	return out
}

// oldPTChapter tells whether a chapter has an enemy whose old form row's
// activity is open now (its pre-combat screen would hang the client).
func oldPTChapter(template *chapterTemplate, now time.Time) bool {
	if template == nil || oldPTRowsConverted {
		return false
	}
	old := oldPTExpeditions()
	check := func(id uint32) bool {
		for _, activity := range old[id] {
			if _, open := openActivity(activity, now); open {
				return true
			}
		}
		return false
	}
	for _, id := range template.bosses {
		if check(id) {
			return true
		}
	}
	for _, enemy := range template.enemies {
		if check(enemy.id) {
			return true
		}
	}
	for _, id := range template.elites {
		if check(id) {
			return true
		}
	}
	return false
}

// forceOldPTLoop sets loop_flag 1 on such a chapter's sortie.
func forceOldPTLoop(template *chapterTemplate, info *protobuf.CURRENTCHAPTERINFO, now time.Time) {
	if info == nil || info.GetLoopFlag() == 1 || !oldPTChapter(template, now) {
		return
	}
	loop := uint32(1)
	info.LoopFlag = &loop
}

// The layer comes in through the engine's extension points.
func init() {
	oldEventBossLoopExt = oldPTChapter
	oldEventBossForceLoopExt = forceOldPTLoop
}
