package game

// What ActivityCommodity lets the client buy in an activity shop: a META
// ship's crystals up to what it still lacks, the copies beyond that turned
// into the shop's other drop, and the goods of a cleared chapter.

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// buyShopGoods buys count of goods in activity act and returns the answer.
func buyShopGoods(t *testing.T, game *Game, commanderID, act, goods, count uint32) *protobuf.SC_11203 {
	t.Helper()
	return operate(t, game, commanderID, &protobuf.CS_11202{ActivityId: proto.Uint32(act), Cmd: proto.Uint32(1), Arg1: proto.Uint32(goods), Arg2: proto.Uint32(count)})
}

// TestEngine_ActivityShop_MetaCrystals: with the META ship of group 970801
// in the dock (4 crystals 21021 to its last Somatic Activation), goods 12001
// (LIMIT_ARGS_META_SHIP_EXISTENCE) sells what it still lacks, not num_limit;
// goods 3055 (LIMIT_ARGS_TRAN_ITEM_WHEN_FULL) sells up to num_limit and turns
// the copies beyond the lack into 10 items 21000 each (pt_shop_tran_tip).
func TestEngine_ActivityShop_MetaCrystals(t *testing.T) {
	official(t)
	const group, meta, crystal, common = 970801, 9708011, 21021, 21000
	if metaBreakouts[meta].Item1 != crystal {
		t.Skip("the META ship changed")
	}
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now())
	openTestActivity(t, 4877, activityTypeEventShop)
	openTestActivity(t, 50007, activityTypeEventShop)
	inTx(t, game, commander.ID, func(tx *Tx) error {
		if _, err := tx.AddShip(meta); err != nil {
			return err
		}
		if err := tx.AddItem(crystal, 1); err != nil {
			return err
		}
		if err := tx.AddItem(common, 1000); err != nil {
			return err
		}
		return tx.AddResource(514, 100000)
	})
	// it lacks 3: 4 are refused, 3 sold
	if r := buyShopGoods(t, game, commander.ID, 4877, 12001, 4); r.GetResult() == 0 {
		t.Error("goods 12001 sold 4 crystals to a ship lacking 3")
	}
	if r := buyShopGoods(t, game, commander.ID, 4877, 12001, 3); r.GetResult() != 0 {
		t.Fatalf("goods 12001, 3 crystals: result %d", r.GetResult())
	}
	if got := amountItem(t, game, commander.ID, crystal); got != 4 {
		t.Fatalf("crystals %d, wanted 4", got)
	}
	// it lacks none now: 2 copies of 3055 become 20 items 21000
	before := amountItem(t, game, commander.ID, common)
	r := buyShopGoods(t, game, commander.ID, 50007, 3055, 2)
	if r.GetResult() != 0 {
		t.Fatalf("goods 3055: result %d", r.GetResult())
	}
	if got := amountItem(t, game, commander.ID, crystal); got != 4 {
		t.Errorf("crystals %d after the converted copies, wanted 4", got)
	}
	if got := amountItem(t, game, commander.ID, common); got != before+20 {
		t.Errorf("items 21000 %d, wanted %d", got, before+20)
	}
}

// TestEngine_ActivityShop_MetaGoodsNeedTheShip: goods 3055 needs the META
// ship in the dock (its third value 1, as LIMIT_ARGS_META_SHIP_EXISTENCE).
func TestEngine_ActivityShop_MetaGoodsNeedTheShip(t *testing.T) {
	official(t)
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now())
	openTestActivity(t, 50007, activityTypeEventShop)
	inTx(t, game, commander.ID, func(tx *Tx) error { return tx.AddResource(514, 100000) })
	if r := buyShopGoods(t, game, commander.ID, 50007, 3055, 1); r.GetResult() == 0 {
		t.Error("a META's crystal was sold without the META ship")
	}
}

// TestEngine_ActivityShop_ChapterCleared: ["pass", 304, "3-4"] opens the
// goods once 3-4 is cleared (Chapter:isClear).
func TestEngine_ActivityShop_ChapterCleared(t *testing.T) {
	official(t)
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now())
	limits := json.RawMessage(`[["pass", 304, "3-4"]]`)
	check := func() bool {
		var open bool
		inTx(t, game, commander.ID, func(tx *Tx) error {
			var err error
			open, err = tx.goodsUnlocked(limits, time.Now())
			return err
		})
		return open
	}
	if check() {
		t.Error("open without 3-4 cleared")
	}
	if err := game.DB.Queries.SaveChapterProgress(context.Background(), db.SaveChapterProgressParams{CommanderID: commander.ID, ChapterID: 304, Progress: 100}); err != nil {
		t.Fatal(err)
	}
	if !check() {
		t.Error("closed with 3-4 cleared")
	}
}
