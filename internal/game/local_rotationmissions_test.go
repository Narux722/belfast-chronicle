//go:build !core

package game

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// TestLocal_Rotation_EveryMissionIsCounted: something counts every mission the
// activities of a rotation hand out: a kind nothing records or works out stays
// at 0 for ever.
func TestLocal_Rotation_EveryMissionIsCounted(t *testing.T) {
	recorded := recordedKinds(t)
	for _, rotation := range rotationIDs(t) {
		t.Run(rotation, func(t *testing.T) {
			openRotation(t, rotation)
			game := newGame(t)
			c := newTestCommander(t, game.DB, time.Now())
			now, missions := time.Now(), 0
			catchup := tecCatchupTasks(now)
			for _, config := range openActivities(now) {
				var ids []uint32
				switch {
				case rotationTaskTypes[config.Type]:
					ids = checkIDs(config.ConfigData)
				case config.Type == activityTypeTurntable:
					ids = slices.Concat(turningRows()[config.ConfigID].TaskTable...)
				}
				for _, id := range ids {
					task, ok := taskConfigs[id]
					kind := task.SubType
					missions++
					if !ok || recorded[kind] || kind > 2000 && kind < 3000 || taskGiveCost(task) != nil || kind == TaskSubFinishTasks || catchup[id] {
						continue
					}
					if _, counted, err := clientTaskProgress(t.Context(), game.DB.Queries, c.ID, task, now); err != nil {
						t.Fatal(id, err)
					} else if !counted {
						t.Errorf("%d hands out %d, of sub_type %d (%s): nothing counts it", config.ID, id, kind, task.TargetID)
					}
				}
			}
			t.Logf("%d missions", missions)
		})
	}
}

// puzzlesWithoutPrize are puzzles nothing is given for the whole of, and why
// that is known.
var puzzlesWithoutPrize = map[uint32]string{
	5093: "the Secret Orbs open the dojo's levels, and the wiki names no prize for the seven",
}

// TestLocal_Rotation_EveryPuzzleCanBeDone: every piece of the puzzles a rotation
// opens comes from something it opens too (a mission, the points, a shop, a
// minigame) or from a map, and completing one gives something.
func TestLocal_Rotation_EveryPuzzleCanBeDone(t *testing.T) {
	tables, err := puzzleData()
	if err != nil {
		t.Fatal(err)
	}
	for _, rotation := range rotationIDs(t) {
		t.Run(rotation, func(t *testing.T) {
			openRotation(t, rotation)
			now := time.Now()
			given := map[uint32]bool{}
			give := func(drops [][]uint32) {
				for _, drop := range configDrops(drops) {
					given[drop.GetId()] = true
				}
			}
			for _, config := range openActivities(now) {
				if hub, ok := miniGameHub[config.ConfigID]; ok && config.Type == activityTypeMiniGameHub {
					for _, drops := range miniGameStageDrops().hubs[hub.ID] {
						give(drops)
					}
				}
				for _, id := range gamedata.IDs(config.ConfigData) {
					give(taskConfigs[id].awards)
				}
				if row, ok := eventPages().pts[config.ConfigID]; ok && isPTPage(config.Type) {
					give(row.DropClient)
				}
				for _, row := range eventPages().goods {
					if row.Activity == config.ID {
						give([][]uint32{{row.CommodityType, row.CommodityID, row.Num}})
					}
				}
				if config.Type == activityTypeBlackWhite {
					for _, drops := range blackWhitePrizes {
						give(drops)
					}
				}
			}
			for _, activity := range slices.Sorted(maps.Keys(puzzleClueRows())) {
				if _, open := openActivity(activity, now); open {
					for _, clue := range puzzleClueRows()[activity].Clues {
						given[clue.Piece] = true
					}
				}
			}
			for _, config := range openActivities(now) {
				if config.Type != activityTypePuzzle {
					continue
				}
				row, ok := tables.rows[config.ID]
				if !ok {
					t.Errorf("%d has no activity_event_picturepuzzle row", config.ID)
					continue
				}
				won := puzzleClueRows()[config.ID].Wins.Chance > 0 // the battles won bring them (springfireworks.go)
				for _, piece := range row.Drop {
					if !won && !given[piece] && !slices.ContainsFunc(couplets(), func(poem couplet) bool { return poem.piece == piece }) {
						t.Errorf("%d: nothing gives the piece %d", config.ID, piece)
					}
				}
				if puzzlesWithoutPrize[config.ID] == "" && len(puzzleClueRows()[config.ID].Placed) == 0 && len(puzzleCompletionDrops(tables.clients[config.ID])) == 0 && len(puzzleCompleteDrops(config.ID)) == 0 {
					t.Errorf("%d gives nothing for the whole puzzle", config.ID)
				}
			}
		})
	}
}
