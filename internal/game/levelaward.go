package game

// Commander level rewards (local): ACTIVITY_TYPE_LEVELAWARD (4), the
// "always" activity 4 whose page (LevelAwardPage, view/activity/subpages/
// levelawardpage.lua) lists activity_level_award[config_id].front_drops:
// [[level, drop, drop...], ...]. Claiming one sends CS_11202 cmd 1 arg1 =
// the level; on result 0 the client adds arg1 to data1_list (the claimed
// levels, ActivityOperationCommand) and shows award_list. Belfast refused
// it before (no handler), so every claim showed an error.
//
// activity_level_award isn't in belfast's data: data/EN/ShareCfg/
// activity_level_award.json, converted from the client Lua.

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sync"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// activityTypeLevelAward is ActivityConst.ACTIVITY_TYPE_LEVELAWARD.
const activityTypeLevelAward = 4

// levelAwards are activity_level_award's front_drops by row: level ->
// [type, id, count] drops.
var levelAwards = sync.OnceValue(func() map[uint32]map[uint32][][]uint32 {
	rows, err := gamedata.Table[struct {
		FrontDrops []json.RawMessage `json:"front_drops"`
	}]("activity_level_award")
	awards := map[uint32]map[uint32][][]uint32{}
	if err != nil {
		logger.WithFields("LevelAward").Warn(fmt.Sprintf("activity_level_award: %v", err))
		return awards
	}
	for id, row := range rows {
		levels := map[uint32][][]uint32{}
		for _, raw := range row.FrontDrops {
			var entry []json.RawMessage
			if json.Unmarshal(raw, &entry) != nil || len(entry) == 0 {
				continue
			}
			var level uint32
			if json.Unmarshal(entry[0], &level) != nil {
				continue
			}
			for _, rawDrop := range entry[1:] {
				var drop []uint32
				if json.Unmarshal(rawDrop, &drop) == nil && len(drop) >= 3 {
					levels[level] = append(levels[level], drop)
				}
			}
		}
		awards[id] = levels
	}
	return awards
})

// levelAwardOperation answers a level reward claim (cmd 1, arg1 the level).
func (game *Game) levelAwardOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	reply := &protobuf.SC_11203{Result: result(nil)}
	level := req.GetArg1()
	drops, known := levelAwards()[config.ConfigID][level]
	reason := ""
	err := errRefused
	if req.GetCmd() == 1 && known {
		err = game.tx(ctx, client, func(tx *Tx) error {
			commander, err := tx.GetCommander(ctx, tx.commanderID)
			if err != nil {
				return err
			}
			if commander.Level < level {
				reason = fmt.Sprintf("commander level %d < %d", commander.Level, level)
				return errRefused
			}
			state, err := activityState(ctx, tx.Queries, tx.commanderID, config)
			if err != nil {
				return err
			}
			if slices.Contains(state.Data1List, level) {
				reason = "already claimed"
				return errRefused
			}
			// what belfast can store (what it can't is left out rather than
			// failing the claim); a mystery tech pack, which configDrops draws, too
			var storable [][]uint32
			for _, drop := range drops {
				if storableDrop(drop[0], drop[1]) || drop[0] == dropTypeItem && mysteryPlaceholder(drop[1]) {
					storable = append(storable, drop)
				}
			}
			reply.AwardList = configDrops(storable)
			if err := tx.grantDrops(reply.AwardList); err != nil {
				return err
			}
			state.Data1List = append(state.Data1List, level)
			return tx.SaveActivity(ctx, db.SaveActivityParams(state))
		})
	} else if !known {
		reason = fmt.Sprintf("no reward for level %d", level)
	}
	if err != nil && !refused(err) {
		return err
	}
	if err != nil {
		reply.Result = result(err)
		logger.WithFields("LevelAward", logger.FieldValue("act_id", config.ID), logger.FieldValue("level", level)).Warn("level reward refused: " + reason)
	}
	return client.Send(reply)
}
