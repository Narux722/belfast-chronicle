package game

import (
	"context"
	"slices"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// handleWorldPortBatch answers WorldPortShoppingCommand and
// WorldPortNewShoppingCommand of clients from 9.3.400 on (net/protocol/p33_pb
// cs_33411): one request buys several goods of a shop at once. shop_type is 1
// (the active map's port, world_goods_data) or 2 (world_newshop_data, the
// shop unlocked by secured zones without a port); goods_list is one
// {key: goods id, value: count} per goods. The client checks each goods'
// stock and the summed price itself, takes the prices (reducePlayerOwn) and
// adds drop_list after a 0. The purchase is all or nothing: any goods out of
// stock, locked or unpaid refuses the whole request.
func (game *Game) handleWorldPortBatch(client *connection.Client, req *protobuf.CS_33411) error {
	ctx := context.Background()
	now := serverNow()
	var drops []*protobuf.DROPINFO
	err := game.tx(ctx, client, func(tx *Tx) error {
		state, err := tx.worldState(now)
		if err != nil {
			return err
		}
		if !state.activated() || len(req.GetGoodsList()) == 0 {
			return errRefused
		}
		for _, kv := range req.GetGoodsList() {
			goods, err := tx.takeWorldGoods(state, req.GetShopType(), kv.GetKey(), kv.GetValue(), now.Unix())
			if err != nil {
				return err
			}
			if err := tx.spendWorldPrice(state, goods.PriceType, goods.PriceID, goods.PriceNum*kv.GetValue()); err != nil {
				return err
			}
			drops = append(drops, openDirectly([]*protobuf.DROPINFO{dropInfo(goods.ItemType, goods.ItemID, goods.ItemNum*kv.GetValue())})...)
		}
		if err := tx.grantWorldDrops(state, drops); err != nil {
			return err
		}
		return tx.saveWorldState(state)
	})
	if err != nil && !refused(err) {
		return err
	}
	if err != nil {
		drops = nil
	}
	return client.Send(&protobuf.SC_33412{Result: result(err), DropList: drops})
}

// takeWorldGoods takes count of a goods from its shop's stock, as
// handleWorldPortShopping does for one goods: a port goods comes out of the
// active map's port (and counts for the Commander's Manual port step), a
// new-shop goods up to its frequency once unlocked.
func (tx *Tx) takeWorldGoods(state *worldState, shopType, id, count uint32, now int64) (worldGoods, error) {
	if count == 0 {
		return worldGoods{}, errRefused
	}
	var goods worldGoods
	switch shopType {
	case worldShopPort:
		portID := state.shopPort()
		port := state.port(portID)
		if portID == 0 || port == nil || int64(port.NextRefresh) <= now {
			return goods, errRefused
		}
		i := slices.IndexFunc(port.Goods, func(g worldCount) bool { return g.ID == id })
		if i < 0 || port.Goods[i].Count < count {
			return goods, errRefused
		}
		goods = worldPortGoods[id]
		port.Goods[i].Count -= count
		if !slices.Contains(port.Bought, id) {
			port.Bought = append(port.Bought, id)
		}
		state.markPort(port)
		tx.event(manualEvent(manualPortShopStep(state, portID), 0, 1))
	case worldShopNew:
		var ok bool
		if goods, ok = worldNewGoods[id]; !ok || goods.UnlockNum > state.pressingUnlockCount() {
			return goods, errRefused
		}
		bought := uint32(0)
		i := slices.IndexFunc(state.Goods, func(g worldCount) bool { return g.ID == id })
		if i >= 0 {
			bought = state.Goods[i].Count
		}
		if bought+count > goods.Frequency {
			return goods, errRefused
		}
		if i < 0 {
			state.Goods = append(state.Goods, worldCount{ID: id, Count: count})
		} else {
			state.Goods[i].Count += count
		}
	default:
		return goods, errRefused
	}
	if goods.ItemNum == 0 {
		return goods, errRefused
	}
	return goods, nil
}
