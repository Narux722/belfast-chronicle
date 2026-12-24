package game

// motor: a picture puzzle's drop clues on the campaign maps and its
// completion reward (Golden Awakening, 5267).
//
// What the client fixes [client: model/vo/drop.lua (DROP_TYPE_VITEM,
// virtual_type 1: the clue goes to its puzzle's data1_list, link_id);
// view/battle/levelmediator2.lua (an OpBox whose drops hold a virtual_type 1
// item is a clue found on the map: comStory once every clue is held);
// view/activity/subpages/aprilfooldiscoverypage.lua OnDataSetting (a held
// clue not placed is placed with cmd 2, ActivityMemoryOPCommand); gametip
// caibulin_tip1, 3, 5 and 7: "1-2", "2-2", "1-4" and "2-4" of the Main
// Campaign, the hints of the four drop clues G, l, e, A]; box_data_template
// 10129-10132, "线索" (clue), BoxDrop, icon event8: four boxes for the
// event's four drop clues (2025's 5879 has two drop clues and 10133-10134,
// 2026's 50493 two and 10145-10146) [W EN: Golden Awakening, "In a
// searchable node in Chapter 1-2: G" ...]. Which box carries which clue
// isn't in the client: puzzle_clues.json pairs them in order (medium).
//
// While the puzzle is open and its clue not held, a sortie on the clue's
// chapter finds the box on a free "?" cell (a plain walkable one if none:
// 1-4 has no "?"); OpBox gives the clue. Completing the puzzle (cmd 1) gives
// puzzle_clues.json "complete" when config_client has no reward of its own
// [W EN: Golden Awakening, Reward: Prototype Advanced Weaponry (Prop)].

import (
	"context"
	"encoding/json"
	"maps"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

type puzzleClue struct {
	Chapter uint32     `json:"chapter"`
	Piece   uint32     `json:"piece"`
	Box     uint32     `json:"box"`
	At      *[2]uint32 `json:"at"`      // its cell, [row, column]; none: any free one
	Battles uint32     `json:"battles"` // the fleets to beat before it comes out
	After   uint32     `json:"after"`   // a stage to clear before
}

type puzzleClueRow struct {
	Clues    []puzzleClue          `json:"clues"`
	Complete [][]uint32            `json:"complete"`
	Placed   [][]uint32            `json:"placed"`   // what each piece found elsewhere gives once placed
	Pickup   map[uint32][][]uint32 `json:"pickup"`   // what a piece found in a screen gives
	Wins     puzzleWins            `json:"wins"`     // how won battles bring the pieces (springfireworks.go)
	Missions uint32                `json:"missions"` // the activity whose missions give its pieces, one each
	Mission  bool                  `json:"mission"`  // its pieces move the missions "Collect N Puzzle Pieces"
	Whole    bool                  `json:"whole"`    // the client has no screen for it: the last piece completes it
	Held     bool                  `json:"held"`     // its page completes it with the pieces held, none placed [client: javelincomicskinpage.lua CheckFinalAward]
}

// puzzleClueRows is puzzle_clues.json, by puzzle activity.
var puzzleClueRows = sync.OnceValue(func() map[uint32]puzzleClueRow {
	raw, err := gamedata.ServerFile("puzzle_clues.json")
	if err != nil || raw == nil {
		return nil
	}
	var file struct {
		Activities map[uint32]puzzleClueRow `json:"activities"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		logger.WithFields("Puzzle").Warn("puzzle_clues.json: " + err.Error())
		return nil
	}
	return file.Activities
})

// puzzlePickupDrops is what a piece found in a screen gives when the puzzle's
// own table says nothing (51413, the easter eggs of Veritas Academy).
func puzzlePickupDrops(activityID, piece uint32) []*protobuf.DROPINFO {
	return configDrops(puzzleClueRows()[activityID].Pickup[piece])
}

// placePuzzleClues puts the open puzzles' clue boxes of the session's
// chapter on the map, those of clues the commander doesn't hold: the puzzles
// in id order, each box on the next free cell.
func placePuzzleClues(ctx context.Context, q *db.Queries, commanderID uint32, session *chapterSession, now time.Time) error {
	rows := puzzleClueRows()
	for _, activity := range slices.Sorted(maps.Keys(rows)) {
		row := rows[activity]
		if config, open := openActivity(activity, now); !open || config.Type != activityTypePuzzle {
			continue
		}
		for _, clue := range row.Clues {
			if clue.Chapter != session.template.id {
				continue
			}
			held, err := puzzlePieceHeld(ctx, q, commanderID, clue.Piece)
			if err != nil {
				return err
			}
			if held {
				continue
			}
			if clue.After != 0 {
				if row, err := chapterProgress(ctx, q, commanderID, clue.After); err != nil {
					return err
				} else if row.DefeatCount == 0 {
					continue
				}
			}
			if clue.At != nil {
				session.setMarker(markClue|clue.Box, clue.Battles)
				continue
			}
			cells := session.freeCells(gridBox)
			if len(cells) == 0 {
				cells = session.freePlainCells()
			}
			if len(cells) > 0 {
				setCell(cells[0], attachBox, clue.Box, cellFlagActive)
			}
		}
	}
	session.springClues()
	session.newCells = nil // the map is told whole as it opens
	return nil
}

// markClue marks a box that is to come out: [markClue | box, battles].
const markClue = 1 << 19

// springClues puts on the map the boxes whose battles were won, each on its
// cell, or on the nearest free one.
func (session *chapterSession) springClues() {
	for _, key := range slices.Clone(session.ambushed) {
		if key[0]&markClue == 0 || session.mapFleetBattles() < key[1] {
			continue
		}
		at := clueCells()[clueCell{session.template.id, key[0] &^ markClue}]
		cell := session.nearestFree(at)
		if cell == nil {
			continue
		}
		setCell(cell, attachBox, key[0]&^markClue, cellFlagActive)
		session.newCells = append(session.newCells, cell)
		session.ambushed = slices.DeleteFunc(session.ambushed, func(other [2]uint32) bool { return other[0] == key[0] })
	}
}

// clueCell is a box on a stage's map.
type clueCell struct{ chapter, box uint32 }

// clueCells are the cells of the boxes that have their own.
var clueCells = sync.OnceValue(func() map[clueCell][2]uint32 {
	cells := map[clueCell][2]uint32{}
	for _, row := range puzzleClueRows() {
		for _, clue := range row.Clues {
			if clue.At != nil {
				cells[clueCell{clue.Chapter, clue.Box}] = *clue.At
			}
		}
	}
	return cells
})

// freePlainCells are the empty walkable cells of no kind no fleet stands on,
// shuffled.
func (session *chapterSession) freePlainCells() []*protobuf.CHAPTERCELLINFO_P13 {
	var free []*protobuf.CHAPTERCELLINFO_P13
	for _, grid := range session.template.grids {
		if grid.kind != 0 || !grid.walkable || session.occupied(grid.row, grid.column) {
			continue
		}
		if cell := session.cell(grid.row, grid.column); cell != nil && cell.GetItemType() == attachNone {
			free = append(free, cell)
		}
	}
	rand.Shuffle(len(free), func(i, j int) { free[i], free[j] = free[j], free[i] })
	return free
}

// puzzleClueDrops is what a clue box gives: its clue, a virtual item; nil
// for any other box. A box two runs share (2023's One-Punch! Bulin! has no
// box of its own in the 9.3.397 client and uses 2024's) gives the clue of the
// puzzle open now; with none open, the first run's.
func puzzleClueDrops(box uint32) []*protobuf.DROPINFO {
	now := time.Now()
	var fallback []*protobuf.DROPINFO
	rows := puzzleClueRows()
	for _, activity := range slices.Sorted(maps.Keys(rows)) {
		row := rows[activity]
		for _, clue := range row.Clues {
			if clue.Box != box {
				continue
			}
			drops := []*protobuf.DROPINFO{dropInfo(dropTypeVItem, clue.Piece, 1)}
			// motor: the open run's clue (puzzle_clues.json 4733)
			if _, open := openActivity(activity, now); open {
				return drops
			}
			if fallback == nil {
				fallback = drops
			}
		}
	}
	return fallback
}

// puzzleCompleteDrops is a puzzle's completion reward from puzzle_clues.json.
func puzzleCompleteDrops(activity uint32) []*protobuf.DROPINFO {
	return configDrops(puzzleClueRows()[activity].Complete)
}
