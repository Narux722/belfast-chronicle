package game

// Operation Siren's voucher exchange shop (WorldShopLayer): the
// shop_template rows of the genres "world" and "world_collection_task",
// bought with CS_16001 like the other shops. ShoppingCommand takes the
// price and counts each purchase in World:UpdateWorldShopGoods, and
// SC_33001.out_shop_buy_list gives the counts back; the limit is limit_args
// {"time", N}. The wiki (EN "Exchange Shop", CN 大型作战特别兑换): the "world"
// goods restock with the monthly reset, the Classified Files Mission
// Loggers don't. A logger (world_collection_task, effect_args [world item,
// mission]) is the world item (CommonCommodity: DROP_TYPE_WORLD_ITEM) and
// its file mission, accepted at once: WorldShopLayer hides a logger whose
// mission is known and refuses one while a file mission (type 6) is under
// way (hasDoingCollectionTask, the item's text). These purchases used to be
// refused ("genre not sold"), so the reset's vouchers bought nothing.

import (
	"math/rand/v2"
	"slices"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	genreWorldShop       = "world"
	genreWorldCollection = "world_collection_task"
)

// worldTaskTypeCollection is world_task_data type of the file missions
// (WorldTask:IsTypeCollection).
const worldTaskTypeCollection = 6

// worldShopGenre tells whether a genre is the voucher shop's.
func worldShopGenre(genre string) bool {
	return genre == genreWorldShop || genre == genreWorldCollection
}

// outShopBought is how many of a voucher shop row were bought.
func (state *worldState) outShopBought(id uint32) uint32 {
	for _, goods := range state.OutShopBuys {
		if goods.ID == id {
			return goods.Count
		}
	}
	return 0
}

// countOutShopBuy counts count more of a voucher shop row.
func (state *worldState) countOutShopBuy(id, count uint32) {
	for i := range state.OutShopBuys {
		if state.OutShopBuys[i].ID == id {
			state.OutShopBuys[i].Count += count
			return
		}
	}
	state.OutShopBuys = append(state.OutShopBuys, worldCount{ID: id, Count: count})
}

// collectionTaskAlive tells whether a file mission is under way.
func (state *worldState) collectionTaskAlive() bool {
	return slices.ContainsFunc(state.Tasks, func(task worldTask) bool {
		return task.alive() && worldTasks[task.ID].Type == worldTaskTypeCollection
	})
}

// keptOutShopBuys are the purchases the monthly reset keeps: the loggers'.
func keptOutShopBuys(buys []worldCount) []worldCount {
	var kept []worldCount
	for _, goods := range buys {
		if shopTemplate[goods.ID].Genre == genreWorldCollection {
			kept = append(kept, goods)
		}
	}
	return kept
}

// buyWorldGoods buys count of a voucher shop row: the world activated, the
// row in its window and under its limit; a logger one at a time, with no
// file mission under way and its own not known yet. It returns the drops
// given.
func (tx *Tx) buyWorldGoods(id uint32, goods shopGoods, count uint32, now time.Time) ([]*protobuf.DROPINFO, error) {
	if count == 0 || !goods.Time.Open(now) {
		return nil, refusal{"outside its time window or no count", resultFailed}
	}
	state, err := tx.worldState(now)
	if err != nil {
		return nil, err
	}
	if !state.activated() {
		return nil, refusal{"the world isn't activated", resultFailed}
	}
	if goods.times > 0 && state.outShopBought(id)+count > goods.times {
		return nil, refusal{"bought its times already", resultFailed}
	}
	var mission uint32
	if goods.Genre == genreWorldCollection {
		ids := gamedata.IDs(goods.EffectArgs)
		if len(ids) < 2 {
			return nil, refusal{"logger without its mission", resultFailed}
		}
		mission = ids[1]
		switch {
		case count != 1:
			return nil, refusal{"one logger at a time", resultFailed}
		case state.collectionTaskAlive():
			return nil, refusal{"a file mission is under way", resultFailed}
		case state.task(mission) != nil:
			return nil, refusal{"its file mission is known already", resultFailed}
		}
	}
	price, okPrice := goods.price(count, 100, now)
	amount, okAmount := goods.amount(count, 0)
	if !okPrice || !okAmount {
		return nil, errRefused
	}
	var drops []*protobuf.DROPINFO
	switch {
	case goods.Genre == genreWorldCollection:
		drops = []*protobuf.DROPINFO{dropInfo(dropTypeWorldItem, goods.target, amount)}
	case goods.Type == dropTypeWorldItem || goods.Type == dropTypeResource || goods.Type == dropTypeItem:
		drops = []*protobuf.DROPINFO{dropInfo(goods.Type, goods.target, amount)}
	default:
		return nil, refusal{"goods type not sold", resultFailed}
	}
	if err := tx.SpendShopResource(goods.ResourceType, price); err != nil {
		return nil, err
	}
	if goods.Genre == genreWorldShop {
		drops = openDirectly(drops) // worldopen.go: the loggers open by themselves
	}
	if err := tx.grantWorldDrops(state, drops); err != nil {
		return nil, err
	}
	state.countOutShopBuy(id, count)
	if mission != 0 {
		rng := rand.New(rand.NewPCG(uint64(now.UnixNano()), uint64(tx.commanderID)))
		if tx.acceptWorldTask(state, mission, now, rng) == nil {
			return nil, refusal{"file mission not accepted", resultFailed}
		}
		tx.push(state.taskUpdates([]uint32{mission}))
	}
	return drops, tx.saveWorldState(state)
}
