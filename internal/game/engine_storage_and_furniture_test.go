package game

// The mail storage's own resources and the backyard's furniture purchases.

import (
	"context"
	"maps"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Mail_StorageResourcesCapped: an attachment of the storage's own
// gold (ResStoreGold, 16) shares the storage and its capacity with gold
// mail (Player:OverStore); before it was added whole, past the capacity.
func TestEngine_Mail_StorageResourcesCapped(t *testing.T) {
	official(t)
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now())
	capacity := mailStorerooms[commander.MailStoreroomLv].GoldStore
	if capacity == 0 {
		t.Skip("no mail_storeroom row")
	}
	id := mailWith(t, game, commander.ID, "storage", [3]uint32{dropTypeResource, ResourceStoreGold, capacity + 5000})
	reply := operateMail(t, game, commander.ID, mailCmdAttachment, id)
	if reply.GetResult() != 0 {
		t.Fatalf("claim: result %d", reply.GetResult())
	}
	if got := resources(t, game, commander.ID)[ResourceStoreGold]; got != capacity {
		t.Errorf("storage gold %d, its capacity is %d", got, capacity)
	}
	id = mailWith(t, game, commander.ID, "gold", [3]uint32{dropTypeResource, ResourceGold, 100})
	operateMail(t, game, commander.ID, mailCmdAttachment, id)
	if got := resources(t, game, commander.ID)[ResourceStoreGold]; got != capacity {
		t.Errorf("gold mail went past a full storage: %d", got)
	}
}

// buyFurniture sends a CS_19006 and returns its result.
func buyFurniture(t *testing.T, game *Game, commanderID, currency uint32, ids ...uint32) uint32 {
	t.Helper()
	client := fakeClient(commanderID)
	if err := game.handleBuyFurniture(client, &protobuf.CS_19006{Currency: proto.Uint32(currency), FurnitureId: ids}); err != nil {
		t.Fatal(err)
	}
	return firstOne[*protobuf.SC_19007](t, client, 19007).GetResult()
}

// TestEngine_Dorm_FurnitureLimits: the shop sells a piece up to its
// furniture_data_template count less the copies owned (a repeated id buys
// several), an event piece (not_for_sale 2) only once one is owned, and
// nothing is charged for a refused order (BackYardFurniturePage,
// Furniture:canPurchase).
func TestEngine_Dorm_FurnitureLimits(t *testing.T) {
	official(t)
	const event = 10105 // count 2, not_for_sale 2
	if furnitureShop[event].NotForSale != 2 || furnitures[event].Count != 2 {
		t.Skipf("the furniture changed: %+v %+v", furnitureShop[event], furnitures[event])
	}
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()
	// a piece of count 1 on sale for decor tokens that a new backyard doesn't have
	owned, err := game.DB.Queries.ListFurniture(ctx, commander.ID)
	if err != nil {
		t.Fatal(err)
	}
	has := map[uint32]bool{}
	for _, row := range owned {
		has[row.FurnitureID] = true
	}
	single := uint32(0)
	for _, id := range slices.Sorted(maps.Keys(furnitureShop)) {
		goods := furnitureShop[id]
		if _, ok := goods.price(ResourceDormMoney, time.Now()); ok && goods.NotForSale == 0 && furnitures[id].Count == 1 && !has[id] {
			single = id
			break
		}
	}
	if single == 0 {
		t.Skip("no piece of count 1 on sale")
	}
	inTx(t, game, commander.ID, func(tx *Tx) error { return tx.AddResource(ResourceDormMoney, 10000) })
	money := func() uint32 { return resources(t, game, commander.ID)[ResourceDormMoney] }

	if r := buyFurniture(t, game, commander.ID, ResourceDormMoney, single, single); r == 0 {
		t.Error("two copies of a piece of count 1 were sold")
	}
	before := money()
	if r := buyFurniture(t, game, commander.ID, ResourceDormMoney, single); r != 0 {
		t.Fatalf("one copy: result %d", r)
	}
	if r := buyFurniture(t, game, commander.ID, ResourceDormMoney, single); r == 0 {
		t.Error("a second copy of a piece of count 1 was sold")
	}
	if r := buyFurniture(t, game, commander.ID, ResourceDormMoney, event); r == 0 {
		t.Error("an event piece never owned was sold")
	}
	if spent := before - money(); spent != furnitureShop[single].DormIconPrice {
		t.Errorf("spent %d, the one copy sold costs %d", spent, furnitureShop[single].DormIconPrice)
	}
	if err := game.DB.Queries.AddFurniture(ctx, db.AddFurnitureParams{CommanderID: commander.ID, FurnitureID: event, Count: 1}); err != nil {
		t.Fatal(err)
	}
	if r := buyFurniture(t, game, commander.ID, ResourceDormMoney, event); r != 0 {
		t.Errorf("an event piece owned once: result %d", r)
	}
}
