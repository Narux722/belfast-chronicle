package game

// motor: the prize pools (activity type 22, LOTTERY): the Manjuu
// temple of From Zero to Hero (5264: pools 17, 18 and 19).
//
// What the client fixes [client: model/vo/activityitempool.lua;
// controller/command/activity/activityoperationcommand.lua (LOTTERY);
// model/vo/activity.lua (updateData, getAwardInfos);
// view/activity/backhills/otherworld/otherworldterminalmediator.lua]:
//   - config_data lists the pools (activity_random_award_template): what a
//     draw costs (resource_category, resource_type, resource_num) and
//     item_list, {prize, how many of it} (activity_random_award_item: what a
//     prize gives). A pool is finite: date1_key_value_list holds, by pool,
//     how many of each prize were drawn, and the page shows what is left;
//   - CS_11202 cmd 1 draws, arg1 how many and arg2 the pool: the client takes
//     the cost, adds each prize of number to the pool's counts and shows
//     award_list; it only asks with resources enough and prizes left, and
//     up to all that is left at once (lotterylayer.lua, the "max" button);
//   - data1 is the pool the page shows, the first one to begin with: a 0, or
//     another number, leaves the window without a pool, and it doesn't open
//     [lotterylayer.lua initActivityPools]; cmd 2 keeps it (data1 = arg1);
//     cmd 3 keeps a list
//     the terminal uses (data2_list = arg_list).
//
// The draw: each prize left with the same chance per unit left (the pool has
// no weights; the official one's order isn't in the client).

import (
	"context"
	"encoding/json"
	"math/rand/v2"
	"slices"
	"sync"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	activityTypeLottery = 22         // ACTIVITY_TYPE_LOTTERY
	lotteryList2        = 0xB0FF1602 // data2_list as cmd 3 left it: key the position, value the entry
)

var (
	errLotteryPool  = refusal{"not a pool of the activity", resultFailed}
	errLotteryEmpty = refusal{"not that many prizes left in the pool", resultFailed}
)

type lotteryPool struct {
	ResourceCategory uint32     `json:"resource_category"`
	ResourceType     uint32     `json:"resource_type"`
	ResourceNum      uint32     `json:"resource_num"`
	ItemList         [][]uint32 `json:"item_list"`
}

type lotteryPrize struct {
	ResourceCategory uint32 `json:"resource_category"`
	CommodityID      uint32 `json:"commodity_id"`
	Num              uint32 `json:"num"`
}

var (
	lotteryPools = sync.OnceValue(func() map[uint32]lotteryPool {
		rows, _ := gamedata.Table[lotteryPool]("activity_random_award_template")
		return rows
	})
	lotteryPrizes = sync.OnceValue(func() map[uint32]lotteryPrize {
		rows, _ := gamedata.Table[lotteryPrize]("activity_random_award_item")
		return rows
	})
)

func lotteryPoolIDs(config activityConfig) []uint32 {
	var ids []uint32
	_ = json.Unmarshal(config.ConfigData, &ids)
	return ids
}

// lotteryInfo is the pools as the client reads them: the one it shows, a list
// per pool with what was drawn, and the list cmd 3 left.
func lotteryInfo(config activityConfig, info *protobuf.ACTIVITYINFO, lists map[uint32][]*protobuf.KEYVALUE_P11) {
	pools := lotteryPoolIDs(config)
	if len(pools) > 0 && !slices.Contains(pools, info.GetData1()) {
		info.Data1 = proto.Uint32(pools[0])
	}
	info.Date1KeyValueList = nil
	for _, pool := range pools {
		info.Date1KeyValueList = append(info.Date1KeyValueList, &protobuf.KEYVALUELIST_P11{Key: proto.Uint32(pool), ValueList: lists[pool]})
	}
	kept := slices.Clone(lists[lotteryList2])
	slices.SortFunc(kept, func(a, b *protobuf.KEYVALUE_P11) int { return int(a.GetKey()) - int(b.GetKey()) })
	info.Data2List = nil
	for _, entry := range kept {
		info.Data2List = append(info.Data2List, entry.GetValue())
	}
}

// lotteryOperation is the pools' CS_11202.
func (game *Game) lotteryOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	reply := &protobuf.SC_11203{Result: result(nil)}
	err := game.tx(ctx, client, func(tx *Tx) error {
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		switch req.GetCmd() {
		case 1:
			count, poolID := req.GetArg1(), req.GetArg2()
			pool, known := lotteryPools()[poolID]
			if !known || !slices.Contains(lotteryPoolIDs(config), poolID) || count == 0 {
				return errLotteryPool
			}
			lists, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
			if err != nil {
				return err
			}
			drawn := map[uint32]uint32{}
			for _, entry := range lists[config.ID][poolID] {
				drawn[entry.GetKey()] = entry.GetValue()
			}
			// the units left, prize by prize
			var left []uint32
			for _, entry := range pool.ItemList {
				if len(entry) < 2 {
					continue
				}
				for n := drawn[entry[0]]; n < entry[1]; n++ {
					left = append(left, entry[0])
				}
			}
			if int(count) > len(left) {
				return errLotteryEmpty
			}
			cost := pool.ResourceNum * count
			switch pool.ResourceCategory {
			case dropTypeResource:
				err = tx.SpendShopResource(pool.ResourceType, cost)
			default:
				err = tx.SpendItem(pool.ResourceType, cost)
			}
			if err != nil {
				return err
			}
			rand.Shuffle(len(left), func(i, j int) { left[i], left[j] = left[j], left[i] })
			var drops []*protobuf.DROPINFO
			for _, prize := range left[:count] {
				row := lotteryPrizes()[prize]
				drops = mergeDrop(drops, row.ResourceCategory, row.CommodityID, row.Num)
				if err := tx.AddActivityKeyValue(tx.ctx, db.AddActivityKeyValueParams{CommanderID: tx.commanderID, ActivityID: config.ID, ListKey: poolID, ItemKey: prize, Value: 1}); err != nil {
					return err
				}
			}
			if err := tx.grantDrops(drops); err != nil {
				return err
			}
			reply.Number, reply.AwardList = left[:count], drops
			return nil
		case 2:
			state.Data1 = req.GetArg1()
			return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
		case 3:
			if err := tx.DeleteActivityKeyValueList(tx.ctx, tx.commanderID, config.ID, lotteryList2); err != nil {
				return err
			}
			for i, value := range req.GetArgList() {
				if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, lotteryList2, uint32(i+1), value); err != nil {
					return err
				}
			}
			return nil
		}
		return errActivityUnhandled
	})
	if refused(err) {
		return game.refuseActivityOperation(client, req, config, true, err)
	}
	if err != nil {
		return err
	}
	return client.Send(reply)
}
