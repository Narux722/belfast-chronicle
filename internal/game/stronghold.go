package game

// The Stronghold of the Atelier Yumia collab (activity type 127,
// ACTIVITY_TYPE_STRONGHOLD; r09's 50063): furniture made with
// the Atelier's materials raises the comfort of the stronghold's three
// areas, and each area's comfort reaches rewards.
//
// What the client fixes [cliente: controller/command/activity/
// activityoperationcommand.lua, STRONGHOLD; view/activity/
// youmiyastrongholdlayer.lua and youmiyastrongholdmediator.lua;
// activity_ryza_furniture; activity_template 50063 config_client.rewards]:
//   - data1_list holds the furniture made (activity_ryza_furniture ids);
//     an area's comfort is the com_add of its made furniture (type 1-3);
//   - CS_11202 cmd 1, arg1 a furniture: on result 0 the client adds it to
//     data1_list and takes its material ([1001, item, n] from the open
//     Atelier activity's items, [1, 6, n] the resource 6, dormMoney); the
//     make button is only active with every material at hand;
//   - CS_11202 cmd 2, arg1 an area: the client sets data1KeyValueList[1][area]
//     to canGetIndex, how many of the area's rewards
//     (config_client.rewards[area], {comfort, drop}) its comfort reaches; it
//     claims them all at once from the first not taken.
// The server makes a furniture once, with its material; it gives the rewards
// the client shows (config_client.rewards) from the first not taken up to the
// last the comfort reaches. A furniture made gives no dormitory item: the
// client doesn't add one and nothing says the official server did (no source).

import (
	"context"
	"encoding/json"
	"slices"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	activityTypeStronghold = 127 // ACTIVITY_TYPE_STRONGHOLD
	strongholdRewardList   = 1   // data1KeyValueList[1]: area -> rewards taken
)

var (
	errStrongholdFurniture = refusal{"furniture unknown or made already", resultFailed}
	errStrongholdArea      = refusal{"no stronghold reward to claim in this area", resultFailed}
)

// activity_ryza_furniture row
type strongholdFurniture struct {
	Type     uint32     `json:"type"`
	ComAdd   uint32     `json:"com_add"`
	Material [][]uint32 `json:"material"`
}

var strongholdFurnitures = sync.OnceValue(func() map[uint32]strongholdFurniture {
	rows, err := gamedata.Table[strongholdFurniture]("activity_ryza_furniture")
	if err != nil {
		return map[uint32]strongholdFurniture{}
	}
	return rows
})

// strongholdReward is a config_client.rewards entry: {comfort, [type, id, n]}.
type strongholdReward struct {
	comfort uint32
	drop    *protobuf.DROPINFO
}

// strongholdClients are the stronghold activities' config_client.
var strongholdClients = sync.OnceValue(func() map[uint32]json.RawMessage {
	out := map[uint32]json.RawMessage{}
	rows, err := gamedata.Table[struct {
		Type         uint32          `json:"type"`
		ConfigClient json.RawMessage `json:"config_client"`
	}]("activity_template")
	if err != nil {
		return out
	}
	for id, row := range rows {
		if row.Type == activityTypeStronghold {
			out[id] = row.ConfigClient
		}
	}
	return out
})

// strongholdRewards are an area's rewards (1-3), in order.
func strongholdRewards(config activityConfig, area uint32) []strongholdReward {
	var client struct {
		Rewards [][][]json.RawMessage `json:"rewards"`
	}
	if json.Unmarshal(strongholdClients()[config.ID], &client) != nil || area < 1 || int(area) > len(client.Rewards) {
		return nil
	}
	var out []strongholdReward
	for _, entry := range client.Rewards[area-1] {
		var comfort uint32
		var drop []uint32
		if len(entry) < 2 || json.Unmarshal(entry[0], &comfort) != nil || json.Unmarshal(entry[1], &drop) != nil || len(drop) < 3 {
			continue
		}
		out = append(out, strongholdReward{comfort, &protobuf.DROPINFO{Type: &drop[0], Id: &drop[1], Number: &drop[2]}})
	}
	return out
}

// strongholdOperation is the stronghold's CS_11202: cmd 1 makes a furniture,
// cmd 2 claims an area's rewards.
func (game *Game) strongholdOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	reply := &protobuf.SC_11203{Result: result(nil)}
	err := error(errActivityUnhandled)
	switch req.GetCmd() {
	case 1:
		err = game.tx(ctx, client, func(tx *Tx) error {
			return tx.makeStrongholdFurniture(config, req.GetArg1(), time.Now())
		})
	case 2:
		err = game.tx(ctx, client, func(tx *Tx) error {
			drops, err := tx.claimStrongholdRewards(config, req.GetArg1())
			if err != nil {
				return err
			}
			reply.AwardList = drops
			return tx.grantDrops(drops)
		})
	}
	if refused(err) {
		return game.refuseActivityOperation(client, req, config, true, err)
	}
	if err != nil {
		return err
	}
	return client.Send(reply)
}

// makeStrongholdFurniture makes a furniture once, taking its material.
func (tx *Tx) makeStrongholdFurniture(config activityConfig, id uint32, now time.Time) error {
	furniture, ok := strongholdFurnitures()[id]
	if !ok {
		return errStrongholdFurniture
	}
	state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
	if err != nil {
		return err
	}
	if slices.Contains(state.Data1List, id) {
		return errStrongholdFurniture
	}
	for _, cost := range furniture.Material {
		if len(cost) < 3 || cost[2] == 0 {
			continue
		}
		switch cost[0] {
		case dropTypeRyza:
			n, err := tx.SpendAtelierItem(tx.ctx, db.SpendAtelierItemParams{CommanderID: tx.commanderID, ItemID: cost[1], Count: cost[2]})
			if err != nil {
				return err
			}
			if n == 0 {
				return ErrNotEnough
			}
		case dropTypeResource:
			if err := tx.SpendResource(cost[1], cost[2]); err != nil {
				return err
			}
		default:
			return gamedata.Missing("activity_ryza_furniture", "%d: material type %d", id, cost[0])
		}
	}
	state.Data1List = append(slices.Clone(state.Data1List), id)
	return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
}

// claimStrongholdRewards gives an area's rewards from the first not taken up
// to the last its comfort reaches (canGetIndex) and records how many.
func (tx *Tx) claimStrongholdRewards(config activityConfig, area uint32) ([]*protobuf.DROPINFO, error) {
	rewards := strongholdRewards(config, area)
	if len(rewards) == 0 {
		return nil, errStrongholdArea
	}
	state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
	if err != nil {
		return nil, err
	}
	comfort := uint32(0)
	for _, id := range state.Data1List {
		if furniture, ok := strongholdFurnitures()[id]; ok && furniture.Type == area {
			comfort += furniture.ComAdd
		}
	}
	lists, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
	if err != nil {
		return nil, err
	}
	taken := uint32(0)
	for _, entry := range lists[config.ID][strongholdRewardList] {
		if entry.GetKey() == area {
			taken = entry.GetValue()
		}
	}
	reach := uint32(0)
	for i, reward := range rewards {
		if reward.comfort <= comfort && uint32(i) >= taken {
			reach = uint32(i) + 1
		}
	}
	if reach <= taken {
		return nil, errStrongholdArea
	}
	var drops []*protobuf.DROPINFO
	for _, reward := range rewards[taken:reach] {
		drops = append(drops, reward.drop)
	}
	return drops, tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, strongholdRewardList, area, reach)
}
