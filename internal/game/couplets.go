package game

// motor: Songs of Spring (4669, the Lunar New Year of 2023), a puzzle (type 21) whose
// seven pieces are poems, each unlocked by the mission of its day.
//
// [client: view/activity/subpages/springcoupletpage.lua: data1_list are the poems
// unlocked and data2_list the ones put in order (cmd 2, ActivityMemoryOPCommand); the
// missions are those of config_client.linkActID, one a day; with the seven, cmd 1.
// gametip couplete_help: "Completing a mission allows you to arrange a new Spring
// Couplet. There are a total of 7 couplets" ... "Completing the couplets will allow you to
// obtain Red Envelopes. Complete all 7 to get the limited gear, 'Plum-Petal Poetry.'"]
// [W EN: Happy Lunar New Year 2023, "Songs of Spring": a Red Envelope for each, up to 7]
// [W CN: the notes of 2023-01-18 say the same.] The envelope and the gear are in
// puzzle_clues.json.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// couplet is a poem of a puzzle and the mission that unlocks it.
type couplet struct{ activity, task, piece uint32 }

// couplets are the poems of every puzzle that has them, in order.
var couplets = sync.OnceValue(func() []couplet {
	tables, err := puzzleData()
	if err != nil || tables == nil {
		return nil // puzzleOperation says so
	}
	var all []couplet
	for activity, raw := range tables.clients {
		var client struct {
			Pieces   []uint32 `json:"couplet"`
			Missions uint32   `json:"linkActID"`
		}
		if json.Unmarshal(raw, &client) != nil {
			continue // most puzzles have a list there, or nothing
		}
		missions := activityConfigs[client.Missions].tasks
		for i, piece := range client.Pieces {
			if i < len(missions) {
				all = append(all, couplet{activity, missions[i], piece})
			}
		}
	}
	// The mural of Soaring Apsaras (4889, June 2023): a piece for each of its page's
	// twelve missions, whose rows don't say it, and the outfit for the whole of it
	// [client: view/activity/subpages/linkdunhuangpage.lua, config_client link_act;
	// W EN: "Complete all missions to receive Hai Tien's skin"]. In their order: inferred.
	for activity, row := range puzzleClueRows() {
		missions := activityConfigs[row.Missions].tasks
		for i, piece := range tables.rows[activity].Drop {
			if i < len(missions) {
				all = append(all, couplet{activity, missions[i], piece})
			}
		}
	}
	return all
})

// coupletDrops is the poem a claimed mission unlocks: a virtual item, which the client
// adds to its puzzle by itself.
func coupletDrops(task uint32, now time.Time) []*protobuf.DROPINFO {
	for _, poem := range couplets() {
		if _, open := openActivity(poem.activity, now); poem.task == task && open {
			return []*protobuf.DROPINFO{dropInfo(dropTypeVItem, poem.piece, 1)}
		}
	}
	return nil
}

// coupletUnlocked tells whether piece is a poem whose mission is claimed: one claimed
// while the puzzle was closed gave no virtual item.
func coupletUnlocked(ctx context.Context, q *db.Queries, commanderID, piece uint32) (bool, error) {
	for _, poem := range couplets() {
		if poem.piece != piece {
			continue
		}
		task, err := q.GetTask(ctx, db.GetTaskParams{CommanderID: commanderID, TaskID: poem.task})
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return task.SubmitTime != 0, err
	}
	return false, nil
}
