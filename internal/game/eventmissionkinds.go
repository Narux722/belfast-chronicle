package game

// Kinds of missions only events have, most of them of 2018 to 2021, which
// nothing counted:
//
//   - 29, a story battle won: its GO starts it [client: controller/command/
//     task/taskgocommand.lua, SYSTEM_PERFORM with target_id as the stage]:
//     Approaching Storm's P1 and Mikasa's.
//   - 39, "Formally Recruit Ookami Mio": the prize of the points' page that
//     gives the ship an event lends from the start (npcloans.go,
//     lentByMission), claimed; or, with no such page, the ship.
//   - 102, "Collect 8 Puzzle Pieces": a piece of the puzzles that say so in
//     puzzle_clues.json.
//   - 104 and 105, "Leave a Like on" and "Share a Polaris post"
//     (INSTAGRAM_OP_LIKE and INSTAGRAM_OP_SHARE).
//   - 1014, "Obtain the battleship New Jersey" (the Calls to Arms) and
//     "Finish building any Series 1 PR ship": a ship of one of its groups.
//   - 1003, the hand-in of a virtual item the event's bag (type 41) keeps:
//     its progress is what the bag has and the claim takes it [client: model/
//     vo/task/task.lua TASK_SUB_TYPE_GIVE_VIRTUAL_ITEM, submittaskcommand.lua
//     CheckTaskSub]: Mikasa's repair, 150 Ship Model Parts a time.

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

const (
	TaskSubStoryBattle  = 29  // a story battle won, target: its stage
	taskSubRecruited    = 39  // the ship an event lends is the commander's, target: its group
	TaskSubPuzzlePieces = 102 // pieces of a puzzle got
	TaskSubJuusLike     = 104 // a post liked
	TaskSubJuusShare    = 105 // a post shared

	taskSubGiveVItem = 1003 // TASK_SUB_TYPE_GIVE_VIRTUAL_ITEM
	taskSubOwnShip   = 1014 // a ship obtained, target: its group, or any of several
)

// bagItems are the virtual items with no virtual_type that an event's bag
// (activity type 41) keeps, with their bag: their link_id.
var bagItems = sync.OnceValue(func() map[uint32]uint32 {
	var rows map[uint32]struct {
		Kind uint32 `json:"virtual_type"`
		Link uint32 `json:"link_id"`
	}
	if _, err := gamedata.Feature(gamedata.Load("item_virtual_data_statistics", &rows)); err != nil {
		logger.WithFields("Tasks").Warn("item_virtual_data_statistics: " + err.Error())
		return nil
	}
	items := map[uint32]uint32{}
	for id, row := range rows {
		if row.Kind == 0 && activityConfigs[row.Link].Type == activityTypeVirtualBag {
			items[id] = row.Link
		}
	}
	return items
})

// giveVItemTask is what a sub type 1003 mission hands in: the bag, the item
// and how many.
func giveVItemTask(config taskConfig) (bag, item, count uint32, ok bool) {
	ids := gamedata.IDs(config.TargetID)
	if config.SubType != taskSubGiveVItem || len(ids) == 0 {
		return 0, 0, 0, false
	}
	bag = bagItems()[ids[0]]
	return bag, ids[0], config.TargetNum, bag != 0
}

// giveVItemProgress is how many of its item the bag has.
func giveVItemProgress(ctx context.Context, queries *db.Queries, commanderID uint32, config taskConfig) (uint32, bool, error) {
	bag, item, _, ok := giveVItemTask(config)
	if !ok {
		return 0, false, nil
	}
	all, err := activityKeyValues(ctx, queries, commanderID)
	if err != nil {
		return 0, true, err
	}
	for _, entry := range all[bag][virtualBagList] {
		if entry.GetKey() == item {
			return entry.GetValue(), true, nil
		}
	}
	return 0, true, nil
}

// recruited is whether the ship of the group an event lends is the
// commander's: the points' page that gives her has her claimed.
func (s *questState) recruited(group uint32) (uint32, bool, error) {
	for _, page := range openActivities(time.Now()) {
		row, ok := eventPages().pts[page.ConfigID]
		if !ok || !isPTPage(page.Type) {
			continue
		}
		for i, drop := range row.DropClient {
			if len(drop) < 2 || drop[0] != dropTypeShip || shipGroup(drop[1]) != group || i >= len(row.Target) {
				continue
			}
			state, err := activityState(s.ctx, s.queries, s.commanderID, page)
			if err != nil || !slices.Contains(state.Data1List, row.Target[i]) {
				return 0, true, err
			}
			return 1, true, nil
		}
	}
	return s.ownsShip([]uint32{group})
}

// ownsShip is whether the commander has a ship of one of the groups.
func (s *questState) ownsShip(groups []uint32) (uint32, bool, error) {
	ships, err := s.loadShips()
	if err != nil {
		return 0, true, err
	}
	if slices.ContainsFunc(ships, func(ship db.Ship) bool { return slices.Contains(groups, shipGroup(ship.TemplateID)) }) {
		return 1, true, nil
	}
	return 0, true, nil
}

// juusOpEvents are what a post's operation counts for the missions.
func juusOpEvents(cmd uint32) []TaskEvent {
	switch cmd {
	case juusOpLike:
		return []TaskEvent{{SubType: TaskSubJuusLike, Count: 1}}
	case juusOpShare:
		return []TaskEvent{{SubType: TaskSubJuusShare, Count: 1}}
	}
	return nil
}

// puzzlePieceGot counts a piece that wasn't held for the missions that count
// them, and completes with the last one a puzzle no client has a screen for:
// its prize comes by mail.
func (tx *Tx) puzzlePieceGot(piece uint32, now time.Time) error {
	activity := puzzleOfPiece()[piece]
	row, config := puzzleClueRows()[activity], activityConfigs[activity]
	if !row.Mission && !row.Whole {
		return nil
	}
	if _, open := openActivity(activity, now); !open {
		return nil
	}
	if row.Mission {
		tx.event(TaskEvent{SubType: TaskSubPuzzlePieces, Count: 1})
	}
	if !row.Whole {
		return nil
	}
	for _, id := range gamedata.IDs(config.ConfigData) {
		if held, err := puzzlePieceHeld(tx.ctx, tx.Queries, tx.commanderID, id); err != nil || !held {
			return err
		}
	}
	state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
	if err != nil || state.Data1 != 0 {
		return err
	}
	state.Data1 = 1
	if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
		return err
	}
	return tx.SendMail(Mail{
		Title:       "Puzzle Complete",
		Sender:      "Akashi",
		Content:     "You found every piece of the puzzle, nya! Here is what was waiting behind it.",
		Attachments: configDrops(row.Complete),
	})
}

// puzzleOfPiece is the puzzle of each piece of the ones with "mission" or
// "whole".
var puzzleOfPiece = sync.OnceValue(func() map[uint32]uint32 {
	pieces := map[uint32]uint32{}
	for activity, row := range puzzleClueRows() {
		if row.Mission || row.Whole {
			for _, id := range gamedata.IDs(activityConfigs[activity].ConfigData) {
				pieces[id] = activity
			}
		}
	}
	return pieces
})
