package game

// motor: Dreamland (activity type 118, DREAMLAND): 5560, the
// amusement park of the anniversary of 2024-09.
//
// What the client fixes [cliente: view/activity/dreamland/const/
// dreamlanddata.lua; controller/command/activity/
// activitydreamlandopcommand.lua; view/activity/dreamland/dreamlandmediator.lua;
// activity_dreamland_map, activity_dreamland_explore]:
//   - a map of the park opens with a story (the client's own record) and has
//     things to explore, by group (activity_dreamland_map.explore;
//     activity_dreamland_explore.group, a group's rows being its variants);
//   - CS_11202 cmd 3 records a thing explored (arg1 its row; data3_list);
//     cmd 1 takes a map's opening prize (arg1 the map; unlock_drop_display;
//     data1_list) and cmd 2 its exploring prize (explore_drop_display;
//     data2_list), once each.
//
// The server can't tell a map open (it is a story the client played): it
// gives the opening prize when asked, once. The exploring prize asks for a
// thing recorded of every group of the map.

import (
	"context"
	"slices"
	"sync"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	activityTypeDreamland = 118 // ACTIVITY_TYPE_DREAMLAND

	dreamlandMapAward     = 1 // DreamlandData.OP_GET_MAP_AWARD
	dreamlandExploreAward = 2 // OP_GET_EXPLORE_AWARD
	dreamlandRecord       = 3 // OP_RECORD_EXPLORE

	// key-value lists (the row has no such columns)
	dreamlandExploreAwards = 0xB0FF7602 // data2_list: map -> 1
	dreamlandRecords       = 0xB0FF7603 // data3_list: thing explored -> 1
)

var (
	errDreamlandMap     = refusal{"not a map of the park, or its prize was taken", resultFailed}
	errDreamlandExplore = refusal{"not a thing to explore, or the map's things aren't all explored", resultFailed}
)

type dreamlandMap struct {
	Explore            []uint32   `json:"explore"`
	UnlockDropDisplay  [][]uint32 `json:"unlock_drop_display"`
	ExploreDropDisplay [][]uint32 `json:"explore_drop_display"`
}

var (
	dreamlandMaps = sync.OnceValue(func() map[uint32]dreamlandMap {
		rows, _ := gamedata.Table[dreamlandMap]("activity_dreamland_map")
		return rows
	})
	// dreamlandGroups are the things to explore, by row: their group
	dreamlandGroups = sync.OnceValue(func() map[uint32]uint32 {
		rows, _ := gamedata.Table[struct {
			Group uint32 `json:"group"`
		}]("activity_dreamland_explore")
		groups := make(map[uint32]uint32, len(rows))
		for id, row := range rows {
			groups[id] = row.Group
		}
		return groups
	})
)

// dreamlandInfo is the park's data2_list and data3_list.
func dreamlandInfo(info *protobuf.ACTIVITYINFO, lists map[uint32][]*protobuf.KEYVALUE_P11) {
	info.Data2List = slices.Sorted(slices.Values(keyValueKeys(lists[dreamlandExploreAwards])))
	info.Data3List = slices.Sorted(slices.Values(keyValueKeys(lists[dreamlandRecords])))
}

// dreamlandOperation is the park's CS_11202.
func (game *Game) dreamlandOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	reply := &protobuf.SC_11203{Result: result(nil)}
	err := game.tx(ctx, client, func(tx *Tx) error {
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		all, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
		if err != nil {
			return err
		}
		lists := all[config.ID]
		id := req.GetArg1()
		var prize [][]uint32
		switch req.GetCmd() {
		case dreamlandRecord:
			if _, known := dreamlandGroups()[id]; !known {
				return errDreamlandExplore
			}
			return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, dreamlandRecords, id, 1)
		case dreamlandMapAward:
			area, known := dreamlandMaps()[id]
			if !known || slices.Contains(state.Data1List, id) {
				return errDreamlandMap
			}
			state.Data1List = append(state.Data1List, id)
			if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
				return err
			}
			prize = area.UnlockDropDisplay
		case dreamlandExploreAward:
			area, known := dreamlandMaps()[id]
			if !known || slices.Contains(keyValueKeys(lists[dreamlandExploreAwards]), id) {
				return errDreamlandMap
			}
			explored := map[uint32]bool{}
			for _, thing := range keyValueKeys(lists[dreamlandRecords]) {
				explored[dreamlandGroups()[thing]] = true
			}
			for _, group := range area.Explore {
				if !explored[group] {
					return errDreamlandExplore
				}
			}
			if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, dreamlandExploreAwards, id, 1); err != nil {
				return err
			}
			prize = area.ExploreDropDisplay
		default:
			return errActivityUnhandled
		}
		drops := configDrops(prize)
		if err := tx.grantDrops(drops); err != nil {
			return err
		}
		reply.AwardList = drops
		return nil
	})
	if refused(err) {
		return game.refuseActivityOperation(client, req, config, true, err)
	}
	if err != nil {
		return err
	}
	return client.Send(reply)
}
