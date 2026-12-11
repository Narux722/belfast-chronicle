//go:build !core

package game

// The Energy Fragments of "Help me, Miss Lala!" from the campaign (local, 2026-12-01).
// The page says its
// fragments come from "any campaign stage of chapter 3 and beyond"
// (activity_tolove_jigsaw desc_step; the JP wiki: normal mode only), and how
// many a stage gives has no source; the event's own maps give 40 to 100 per
// boss, but r06 has none of them. While the page runs, this layer gives
// fragments_per_stage (40, the lowest of the event's maps) of the request's
// resource (441) for each boss beaten on a normal Main Campaign map from
// from_chapter (3) on: 200 fragments, a request, are five stages. Read the
// first time a campaign boss falls.
//
// data/<region>/server/puzzle_connect.json:
//
//	{"enabled": true, "fragments_per_stage": 40, "from_chapter": 3}

import (
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

type puzzleConnectRules struct {
	Enabled           bool   `json:"enabled"`
	FragmentsPerStage uint32 `json:"fragments_per_stage"`
	FromChapter       uint32 `json:"from_chapter"`
}

// puzzleConnectLayer is puzzle_connect.json, nil when off (no file, enabled
// false or an error in it: logged).
var puzzleConnectLayer = sync.OnceValue(func() *puzzleConnectRules {
	raw, err := gamedata.ServerFile("puzzle_connect.json")
	if err != nil || raw == nil {
		return nil
	}
	var config puzzleConnectRules
	if err := gamedata.DecodeStrict(raw, &config); err != nil {
		logger.WithFields("PuzzleConnect").Warn(fmt.Sprintf("puzzle_connect.json: %v (no fragments from the campaign)", err))
		return nil
	}
	logger.WithFields("PuzzleConnect").Info(fmt.Sprintf("campaign fragments: %v (%d per boss from chapter %d)", config.Enabled, config.FragmentsPerStage, config.FromChapter))
	if !config.Enabled || config.FragmentsPerStage == 0 {
		return nil
	}
	return &config
})

// puzzleConnectPageFragments are, for a boss beaten on a campaign stage, the
// fragments each running Puzzle Connect page gives (the resource its
// requests ask for), by the page's activity: what the server pays
// (localPuzzleConnectFragments) and the game lists before the battle
// (clientEventPT).
func puzzleConnectPageFragments(template *chapterTemplate, now time.Time) map[uint32][]*protobuf.DROPINFO {
	config := puzzleConnectLayer()
	if config == nil || template == nil {
		return nil
	}
	if chapterQuotaRules()[template.id].mapType != mapTypeScenario || template.mapID < config.FromChapter {
		return nil
	}
	pages := map[uint32][]*protobuf.DROPINFO{}
	var resources []uint32
	for _, page := range openActivities(now) {
		if page.Type != activityTypePuzzleConnect {
			continue
		}
		for _, id := range gamedata.IDs(page.ConfigData) {
			if need := puzzleConnectRequests()[id].Need; len(need) >= 3 && !slices.Contains(resources, need[1]) {
				resources = append(resources, need[1])
				pages[page.ID] = append(pages[page.ID], dropInfo(dropTypeResource, need[1], config.FragmentsPerStage))
			}
		}
	}
	return pages
}

// localPuzzleConnectFragments are the fragments a boss beaten on a campaign
// stage gives while a Puzzle Connect page runs.
func localPuzzleConnectFragments(template *chapterTemplate, boss bool, now time.Time) []*protobuf.DROPINFO {
	if !boss {
		return nil
	}
	pages := puzzleConnectPageFragments(template, now)
	var drops []*protobuf.DROPINFO
	for _, activity := range slices.Sorted(maps.Keys(pages)) {
		drops = append(drops, pages[activity]...)
	}
	return drops
}

// The layer comes in through the engine's extension points.
func init() {
	battleFragmentsExt = localPuzzleConnectFragments
}
