package game

// motor: the fireworks of the Spring Fireworks Party (Lunar New Year 2025 and 2026):
// each year's twelve are the pieces of a picture puzzle (activity type 21, 5788 and
// 50422) that a won battle brings and the party's page launches.
//
// "There is a chance for fireworks to drop when you clear a main story stage in chapter 3
// or higher, or when you participate in the Joint Operation event. Launch your fireworks
// to obtain rewards and Festivity Pts" [client: gametip firework_2025_tip]; each launched,
// 400 Festivity Pts [EN wiki, "Happy Lunar New Year 2025" and "2026"]. A firework the
// commander has doesn't come again: the page has a place for each [client:
// fireworkandspringscene.lua].
//
// Inferred: the chance, which nothing gives (puzzle_clues.json "wins"), and that the
// firework is any of the ones that lack. With 30 in 100 the twelve take about forty clears,
// three a day of the event's two weeks.

import (
	"context"
	"maps"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// puzzleWins is how won battles bring a puzzle's pieces.
type puzzleWins struct {
	Chapter uint32 `json:"chapter"` // from this chapter of the campaign on, its bosses
	Bosses  bool   `json:"bosses"`  // and the battles of a boss battle event
	Chance  uint32 `json:"chance"`  // out of 10000
}

// campaignChapterOf is the main campaign's chapter a map is of, normal or hard (map 200 + N
// is chapter N's hard mode), 0 for any other map.
func campaignChapterOf(template *chapterTemplate) uint32 {
	const hardMaps, chapters = 200, 100
	if _, event := eventMapActivities()[template.mapID]; event {
		return 0
	}
	switch {
	case template.mapID < chapters:
		return template.mapID
	case template.mapID > hardMaps && template.mapID < hardMaps+chapters:
		return template.mapID - hardMaps
	}
	return 0
}

// rollPuzzleWin is the source of the chance.
var rollPuzzleWin = func() uint32 { return rand.Uint32N(10000) }

// puzzleWinDrops is the piece a won battle brings of each open puzzle that has them:
// template is the map whose boss fell, nil for a boss battle event's stage.
func puzzleWinDrops(ctx context.Context, q *db.Queries, commanderID uint32, template *chapterTemplate, now time.Time) ([]*protobuf.DROPINFO, error) {
	rows := puzzleClueRows()
	var drops []*protobuf.DROPINFO
	for _, activity := range slices.Sorted(maps.Keys(rows)) {
		wins := rows[activity].Wins
		if wins.Chance == 0 {
			continue
		}
		if config, open := openActivity(activity, now); !open || config.Type != activityTypePuzzle {
			continue
		}
		if template == nil && !wins.Bosses || template != nil && campaignChapterOf(template) < wins.Chapter {
			continue
		}
		if rollPuzzleWin() >= wins.Chance {
			continue
		}
		tables, err := puzzleData()
		if err != nil || tables == nil {
			return drops, err
		}
		var lack []uint32
		for _, piece := range tables.rows[activity].Drop {
			held, err := puzzlePieceHeld(ctx, q, commanderID, piece)
			if err != nil {
				return nil, err
			}
			if !held {
				lack = append(lack, piece)
			}
		}
		if len(lack) > 0 {
			drops = append(drops, dropInfo(dropTypeVItem, lack[rand.IntN(len(lack))], 1))
		}
	}
	return drops, nil
}
