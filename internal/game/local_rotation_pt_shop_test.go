//go:build !core

package game

import (
	"context"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestEngine_ShopWithVirtualPT: r06's Remaster shop (1000002) charges with
// its PT, a virtual item (activity_shop_template resource_category 8,
// 221001). The client shows the PT page's balance and lets buy; the server
// only charged resources and items and refused every purchase. Now the item
// goes down and what was spent goes to the saved data1 of the type 174 PT
// page, so the milestones' total does not go down.
func TestEngine_ShopWithVirtualPT(t *testing.T) {
	const shop = 1000002
	rot := rotationWith(t, shop)
	if rot == "" {
		t.Skip("no rotation opens shop 1000002")
	}
	if !withRotationActive(t, rot) {
		return
	}
	var goodsID uint32
	var goods selectableGoods
	for id, g := range eventPages().goods {
		if g.Activity == shop && g.ResourceCategory == dropTypeVItem && len(gamedata.IDs(g.CommodityIDList)) == 0 && len(gamedata.IDs(g.LimitArgs)) == 0 && (goodsID == 0 || id < goodsID) {
			goodsID, goods = id, g
		}
	}
	if goodsID == 0 {
		t.Fatal("shop 1000002 has no items paid with virtual PT")
	}
	var page activityConfig
	for _, config := range openActivities(time.Now()) {
		if row, ok := eventPages().pts[config.ConfigID]; ok && (config.Type == activityTypePTBuff || config.Type == activityTypePTBuffMark2) && ptIsItem(row) && row.Pt == goods.ResourceType {
			page = config
		}
	}
	if page.ID == 0 {
		t.Fatalf("no open PT page counts item %d", goods.ResourceType)
	}
	ctx := context.Background()
	store := newBase(t)
	c := newTestCommander(t, store, time.Now())
	balance := goods.ResourceNum + 500
	if err := store.Queries.AddVirtualItem(ctx, db.AddVirtualItemParams{CommanderID: c.ID, ItemID: goods.ResourceType, Amount: balance}); err != nil {
		t.Fatal(err)
	}
	tx := newTx(ctx, store.Queries, c.ID)
	drops, err := tx.buySelectableGoods(activityConfigs[shop], &protobuf.CS_11202{
		ActivityId: proto.Uint32(shop), Cmd: proto.Uint32(1), Arg1: proto.Uint32(goodsID), Arg2: proto.Uint32(1),
	}, time.Now())
	if err != nil {
		t.Fatalf("the purchase of item %d (%d of item %d) was refused: %v", goodsID, goods.ResourceNum, goods.ResourceType, err)
	}
	if len(drops) == 0 {
		t.Fatal("the purchase gave nothing")
	}
	stays, err := store.Queries.GetVirtualItem(ctx, db.GetVirtualItemParams{CommanderID: c.ID, ItemID: goods.ResourceType})
	if err != nil {
		t.Fatal(err)
	}
	if stays != balance-goods.ResourceNum {
		t.Errorf("%d of the item left, expected %d", stays, balance-goods.ResourceNum)
	}
	state, err := activityState(ctx, store.Queries, c.ID, page)
	if err != nil {
		t.Fatal(err)
	}
	if state.Data1 != goods.ResourceNum {
		t.Errorf("PT page %d saved data1 %d, expected what was spent (%d)", page.ID, state.Data1, goods.ResourceNum)
	}
	// without balance: it is refused
	if _, err := tx.buySelectableGoods(activityConfigs[shop], &protobuf.CS_11202{
		ActivityId: proto.Uint32(shop), Cmd: proto.Uint32(1), Arg1: proto.Uint32(goodsID), Arg2: proto.Uint32(1),
	}, time.Now()); err == nil && stays < goods.ResourceNum {
		t.Error("without balance the purchase went through")
	}
}
