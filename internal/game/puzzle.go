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
// story]: the field's format, medium); 51413 has none (its
// awards are empty and its pieces unlock pictures, activity_secret_template).
// The egg of its Depot does give something: the screen scrolls to the first
// award and stays loading without one [client: view/equipment/
// storehousescene.lua InitEasterEgg] (puzzle_clues.json "pickup").

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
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

// activity_event_picturepuzzle row (PuzzleActivity)
type puzzleRow struct {
	CD     uint32     `json:"cd"` // seconds between two hints
	Pickup []uint32   `json:"pickup_picturepuzzle"`
	Drop   []uint32   `json:"drop_picturepuzzle"`
	Awards [][]uint32 `json:"awards"` // what each pickup piece gives
}

// pieces are every piece of the puzzle, pickups first.
func (row puzzleRow) pieces() []uint32 {
	return append(slices.Clone(row.Pickup), row.Drop...)
}

// givesByPiece tells whether the puzzle gives something for its pieces, and so may give
// nothing for being complete.
func (row puzzleRow) givesByPiece(activity uint32) bool {
	return len(row.Awards) > 0 || len(puzzleClueRows()[activity].Placed) > 0 || slices.ContainsFunc(row.Pickup, func(piece uint32) bool {
		return len(puzzlePickupDrops(activity, piece)) > 0
	})
}

// puzzleTables are activity_event_picturepuzzle (by activity) and the
// config_client of the puzzle activities, read on first use; nil rows when
// the region has no puzzle table.
type puzzleTables struct {
	rows    map[uint32]puzzleRow
	clients map[uint32]json.RawMessage
}

var puzzleData = sync.OnceValues(func() (*puzzleTables, error) {
	tables := &puzzleTables{clients: map[uint32]json.RawMessage{}}
	if _, err := gamedata.Feature(gamedata.Load("activity_event_picturepuzzle", &tables.rows)); err != nil {
		return nil, err
	}
	var templates map[uint32]eventActivityTemplate
	if err := gamedata.Load("activity_template", &templates)(); err != nil {
		return nil, err
	}
	for id, row := range templates {
		if row.Type == activityTypePuzzle {
			tables.clients[id] = row.ConfigClient
		}
	}
	return tables, nil
})

var (
	errPuzzleData     error = refusal{"no activity_event_picturepuzzle row", resultFailed}
	errPuzzlePiece    error = refusal{"not a piece of the puzzle, or a drop piece not held", resultFailed}
	errPuzzlePlaced   error = refusal{"piece already placed", resultFailed}
	errPuzzleHint     error = refusal{"hint already unlocked, or its cooldown running", resultFailed}
	errPuzzleUnfinish error = refusal{"pieces left to place", resultFailed}
	errPuzzlePrize    error = refusal{"what completing the puzzle gives isn't known", resultFailed} // motor: not taken as given
	errPuzzleDone     error = refusal{"puzzle already completed / extra already earned", resultFailed}
)

// puzzleOperation answers a puzzle's CS_11202 (ActivityPuzzlePicecOPCommand
// for cmd 2 and 3, ActivityOperationCommand for 1 and 4). On result 0 the
// client updates the activity itself (data1, data2_list, data3_list and
// data2) and shows award_list.
func (game *Game) puzzleOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	tables, err := puzzleData()
	if err != nil {
		logger.WithFields("Puzzle").Warn(err.Error())
	}
	reply := &protobuf.SC_11203{Result: result(nil)}
	now := time.Now()
	err = game.tx(context.Background(), client, func(tx *Tx) error {
		if tables == nil {
			return errPuzzleData
		}
		row, ok := tables.rows[config.ID]
		if !ok {
			return errPuzzleData
		}
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		placed, err := tx.ActivityKeyList(tx.ctx, tx.commanderID, config.ID, puzzlePlacedList)
		if err != nil {
			return err
		}
		piece := req.GetArg1()
		switch req.GetCmd() {
		case puzzleComplete:
			if state.Data1 != 0 {
				return errPuzzleDone
			}
			for _, id := range row.pieces() {
				if _, ok := placed[id]; !ok {
					// motor: some pages complete it with the pieces held, without placing them (puzzleclues.go, held)
					if held, err := puzzlePieceHeld(tx.ctx, tx.Queries, tx.commanderID, id); err != nil { // motor: idem
						return err // motor: idem
					} else if held && puzzleClueRows()[config.ID].Held { // motor: idem
						continue // motor: idem
					} // motor: idem
					return errPuzzleUnfinish
				}
			}
			state.Data1 = 1
			reply.AwardList = puzzleCompletionDrops(tables.clients[config.ID])
			if len(reply.AwardList) == 0 {
				reply.AwardList = puzzleCompleteDrops(config.ID) // motor: puzzle_clues.json "complete" (puzzleclues.go, W EN)
			}
			if len(reply.AwardList) == 0 && !row.givesByPiece(config.ID) { // motor: it could never be claimed again
				return errPuzzlePrize
			}
		case puzzleActivate:
			held, err := puzzlePieceHeld(tx.ctx, tx.Queries, tx.commanderID, piece)
			if err != nil {
				return err
			}
			index := slices.Index(row.Pickup, piece)
			if index < 0 && !(slices.Contains(row.Drop, piece) && held) {
				return errPuzzlePiece
			}
			if _, ok := placed[piece]; ok {
				return errPuzzlePlaced
			}
			if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, puzzlePlacedList, piece, 1); err != nil {
				return err
			}
			if index >= 0 && index < len(row.Awards) && len(row.Awards[index]) >= 3 {
				award := row.Awards[index]
				reply.AwardList = []*protobuf.DROPINFO{dropInfo(award[0], award[1], award[2])}
			} else if index >= 0 {
				reply.AwardList = puzzlePickupDrops(config.ID, piece) // motor: the Depot's egg shows the prize it found (puzzleclues.go)
			} else {
				reply.AwardList = configDrops(puzzleClueRows()[config.ID].Placed) // motor: a poem's Red Envelope (couplets.go)
			}
		case puzzleHint:
			hints, err := tx.ActivityKeyList(tx.ctx, tx.commanderID, config.ID, puzzleHintsList)
			if err != nil {
				return err
			}
			if !slices.Contains(row.pieces(), piece) {
				return errPuzzlePiece
			}
			if _, ok := hints[piece]; ok || uint32(now.Unix()) < state.Data2 {
				return errPuzzleHint
			}
			if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, puzzleHintsList, piece, 1); err != nil {
				return err
			}
			state.Data2 = uint32(now.Unix()) + row.CD
		case puzzleExtra:
			if state.Data1 != 1 {
				return errPuzzleDone
			}
			state.Data1 = 2
		default:
			return errEventPageCmd
		}
		if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
			return err
		}
		return tx.grantDrops(reply.AwardList)
	})
	if refused(err) {
		logActivityRefusal(req, config, true, err)
		return client.Send(&protobuf.SC_11203{Result: result(err)})
	}
	if err != nil {
		return err
	}
	logger.WithFields("Puzzle", logger.FieldValue("act_id", config.ID), logger.FieldValue("cmd", req.GetCmd()),
		logger.FieldValue("piece", req.GetArg1()), logger.FieldValue("awards", len(reply.AwardList)),
	).Info("puzzle op done")
	return client.Send(reply)
}

// puzzlePieceHeld tells whether the commander holds a drop piece (the
// virtual item Drop adds to data1_list).
func puzzlePieceHeld(ctx context.Context, q *db.Queries, commanderID, piece uint32) (bool, error) {
	held, err := q.GetVirtualItem(ctx, db.GetVirtualItemParams{CommanderID: commanderID, ItemID: piece})
	if errors.Is(err, sql.ErrNoRows) {
		return coupletUnlocked(ctx, q, commanderID, piece) // motor: a poem whose mission is done (couplets.go)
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

// puzzleInfo fills in a puzzle's ACTIVITYINFO lists: the drop pieces held,
// the pieces placed and the hints unlocked.
func puzzleInfo(ctx context.Context, q *db.Queries, commanderID uint32, config activityConfig, state db.CommanderActivity, info *protobuf.ACTIVITYINFO, keyValues map[uint32]map[uint32][]*protobuf.KEYVALUE_P11) error {
	tables, err := puzzleData()
	if err != nil || tables == nil {
		return nil
	}
	row, ok := tables.rows[config.ID]
	if !ok {
		return nil
	}
	info.Data1List = nil
	for _, piece := range row.Drop {
		held, err := puzzlePieceHeld(ctx, q, commanderID, piece)
		if err != nil {
			return err
		}
		if held {
			info.Data1List = append(info.Data1List, piece)
		}
	}
	info.Data2List = keyValueKeys(keyValues[config.ID][puzzlePlacedList])
	info.Data3List = keyValueKeys(keyValues[config.ID][puzzleHintsList])
	info.Data1 = proto.Uint32(state.Data1)
	return nil
}
