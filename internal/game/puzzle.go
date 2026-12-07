package game

// Picture puzzles (local): ACTIVITY_TYPE_PUZZLA (21, Veritas Academy's
// easter egg 51413, config_id 3 PuzzleActivity.CONFIG_ID_TYPE.EASTER_EGG,
// and the jigsaws of older events), over activity_event_picturepuzzle
// (data/EN/ShareCfg, converted from the client Lua: belfast had no copy).
// Nothing was captured; this follows ActivityPuzzlePicecOPCommand,
// ActivityOperationCommand and the pages (EasterEggView,
// EasterEggActivityPage, AprilFoolDiscoveryPage, AprilFoolBulinSubView).
//
// The pieces are pickup_picturepuzzle (found in scenes: the easter egg
// buttons of the Campaign, Depot, Juustagram and Memories screens, or a
// Bulin hidden in pickup_views) and drop_picturepuzzle (virtual items of
// virtual_type 1 dropped elsewhere, which Drop adds to data1_list). The
// activity keeps:
//   - data1: 0, 1 once completed (cmd 1), 2 once the extra is earned (cmd 4);
//   - data2: when the next hint can be unlocked (cmd 3 sets now + cd);
//   - data1_list: the drop pieces held (here: the virtual items held);
//   - data2_list: the pieces placed (cmd 2, arg1 the piece), key-value list
//     puzzlePlacedList;
//   - data3_list: the hints unlocked (cmd 3, arg1 the piece), key-value
//     list puzzleHintsList.
//
// Rewards: placing a pickup piece gives awards[its index] (the Bulin shows
// it as obtained, AprilFoolBulinSubView); completing gives the activity's
// config_client drop when its first entry is one ([[type, id, count],
// story]: the field's format, medio); 51413 has none (its
// awards are empty and its pieces only unlock pictures,
// activity_secret_template) and gives nothing.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// ActivityConst.ACTIVITY_TYPE_PUZZLA
const activityTypePuzzle = 21

// PuzzleActivity.CMD_*
const (
	puzzleComplete = 1
	puzzleActivate = 2
	puzzleHint     = 3
	puzzleExtra    = 4
)

// a puzzle activity's key-value lists
const (
	puzzlePlacedList = 1 // data2_list
	puzzleHintsList  = 2 // data3_list
)

var (
	errPuzzleData     error = refusal{"no activity_event_picturepuzzle row", resultFailed}
	errPuzzlePiece    error = refusal{"not a piece of the puzzle, or a drop piece not held", resultFailed}
	errPuzzlePlaced   error = refusal{"piece already placed", resultFailed}
	errPuzzleHint     error = refusal{"hint already unlocked, or its cooldown running", resultFailed}
	errPuzzleUnfinish error = refusal{"pieces left to place", resultFailed}
	errPuzzleDone     error = refusal{"puzzle already completed / extra already earned", resultFailed}
)

// puzzlePieceHeld tells whether the commander holds a drop piece (the
// virtual item Drop adds to data1_list).
func puzzlePieceHeld(ctx context.Context, q *db.Queries, commanderID, piece uint32) (bool, error) {
	held, err := q.GetVirtualItem(ctx, db.GetVirtualItemParams{CommanderID: commanderID, ItemID: piece})
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return held > 0, err
}

// puzzleCompletionDrops is a puzzle's completion reward: its config_client
// first entry when that is a [type, id, count] drop, none otherwise.
func puzzleCompletionDrops(raw json.RawMessage) []*protobuf.DROPINFO {
	var parts []json.RawMessage
	if json.Unmarshal(raw, &parts) != nil || len(parts) == 0 {
		return nil
	}
	var drop []uint32
	if json.Unmarshal(parts[0], &drop) != nil || len(drop) != 3 || drop[0] == 0 || drop[2] == 0 {
		return nil
	}
	return []*protobuf.DROPINFO{dropInfo(drop[0], drop[1], drop[2])}
}

