package game

import (
	"bytes"
	"encoding/json"
	"maps"
	"math"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

// Clearing Mode's chapters. A sortie with loop_flag 1 runs
// on its chapter's chapter_template_loop row: Chapter:getConfig, while
// isLoop (loopFlag 1, from CURRENTCHAPTERINFO.loop_flag), reads the loop
// row's field unless it is absent or "&&", then chapter_template's; and
// air_dominance / best_air_dominance, which no loop row has, as
// chapter_template's x air_dominance_loop_rate %, floored [client:
// model/vo/chapter.lua getConfig, isLoop, existLoop]. Everything the map
// reads comes through it (ChapterLevelData:update: grids, win_condition,
// wall_prefab...; the waves, ambushes, high efficiency plan): 1015 of the
// 1158 chapters have a loop row, differing in special_operation_list (916),
// is_limit_move, investigation_ratio, is_ai, avoid_ratio, chapter_strategy,
// land_based, ambush_ratio_extra, is_ambush (137: none in Clearing Mode),
// enemy_refresh / boss_refresh (a Hard stage has only its boss, from the
// start), grids (53) and more. The 434 loop rows of chapters
// chapter_template no longer has are left out (the client has no row for
// them either).

// loopSameAsBase is the value of a chapter_template_loop field that reads
// chapter_template's.
const loopSameAsBase = `"&&"`

// chapterLoopTemplates are the Clearing Mode templates by chapter id.
var chapterLoopTemplates map[uint32]*chapterTemplate

// loadChapterLoopTemplates builds chapterLoopTemplates from each loop row
// merged over its chapter_template row (chapterLoopRow). A region without
// the table has none: Clearing Mode then runs on chapter_template.
func loadChapterLoopTemplates() error {
	var base, loop map[uint32]map[string]json.RawMessage
	chapterLoopTemplates = nil
	on, err := gamedata.Feature(gamedata.Load("chapter_template_loop", &loop))
	if err != nil || !on {
		return err
	}
	if err := gamedata.Load("chapter_template", &base)(); err != nil {
		return err
	}
	chapterLoopTemplates = make(map[uint32]*chapterTemplate, len(loop))
	unreadable := 0
	for id, row := range loop {
		merged := chapterLoopRow(base[id], row)
		if merged == nil {
			continue
		}
		raw, err := json.Marshal(merged)
		if err != nil {
			return err
		}
		var config chapterConfig
		if json.Unmarshal(raw, &config) != nil {
			unreadable++ // a row the table reader would skip too (gamedata rows)
			continue
		}
		template, err := newChapterTemplate(id, config)
		if err != nil {
			return err
		}
		template.events = stageEvents(id, true) // chapterevents.go
		template.isAI = false                   // nothing moves in Clearing Mode (chapterchampionmove.go)
		chapterLoopTemplates[id] = template
	}
	if unreadable > 0 {
		logger.WithFields("Chapter", logger.FieldValue("rows", unreadable)).Warn("chapter_template_loop rows that don't read: those chapters' Clearing Mode runs on chapter_template")
	}
	return nil
}

// chapterLoopRow is Chapter:getConfig in Clearing Mode for every field: the
// loop row's value unless absent, null or "&&", else the chapter_template
// row's; air_dominance and best_air_dominance x air_dominance_loop_rate
// when the loop row has the rate and not the field. Nil without a
// chapter_template row.
func chapterLoopRow(base, loop map[string]json.RawMessage) map[string]json.RawMessage {
	if base == nil {
		return nil
	}
	merged := maps.Clone(base)
	for field, value := range loop {
		value = bytes.TrimSpace(value)
		if len(value) == 0 || string(value) == "null" || string(value) == loopSameAsBase {
			continue
		}
		merged[field] = value
	}
	var rate float64
	if json.Unmarshal(loop["air_dominance_loop_rate"], &rate) == nil {
		for _, field := range []string{"air_dominance", "best_air_dominance"} {
			if _, own := loop[field]; own {
				continue
			}
			var value float64
			if json.Unmarshal(base[field], &value) == nil {
				merged[field] = json.RawMessage(formatFloor(value * rate * 0.01))
			}
		}
	}
	return merged
}

// formatFloor is math.floor's result as JSON.
func formatFloor(value float64) string {
	raw, _ := json.Marshal(math.Floor(value))
	return string(raw)
}

// chapterTemplateFor is the template a sortie into chapter id runs on: its
// Clearing Mode one when loop and the chapter has a loop row, else
// chapter_template's (nil for an unknown chapter).
func chapterTemplateFor(id uint32, loop bool) *chapterTemplate {
	if loop {
		if template := chapterLoopTemplates[id]; template != nil {
			return template
		}
	}
	return chapterTemplates[id]
}
