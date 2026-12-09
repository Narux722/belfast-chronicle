package game

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_AugmentStorage: the augment storage expansion of the gem shop
// (spweapon_bag_size, the EN client's 61018: +10 for 100 gems) is charged
// and stays: SC_14001 sends it on login and the full storage counts it.
// Before, the server refused the purchase and always sent 150.
func TestEngine_AugmentStorage(t *testing.T) {
	var id uint32
	for gid, goods := range shopTemplate {
		if goods.effect == effectSpWeaponBagSize && (id == 0 || gid < id) {
			id = gid
		}
	}
	if id == 0 {
		t.Fatal("no shop row expands the augment storage")
	}
	goods := shopTemplate[id]
	ctx := context.Background()
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddResource(goods.ResourceType, 100000) })
	amount, ok := goods.amount(1, c.Level)
	if !ok || amount == 0 {
		t.Fatalf("row %d: without an amount", id)
	}
	buy := func() uint32 {
		t.Helper()
		client := fakeClient(c.ID)
		if err := game.handleShopping(client, &protobuf.CS_16001{Id: proto.Uint32(id), Number: proto.Uint32(1)}); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_16002](t, client, 16002).GetResult()
	}
	for attempt := 1; attempt <= 2; attempt++ {
		if r := buy(); r != 0 {
			t.Fatalf("purchase %d of row %d: result %d", attempt, id, r)
		}
	}
	depot, err := equipmentDepot(ctx, game.DB.Queries, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := depot.GetSpweaponBagSize(), spweaponBagSize+2*amount; got != want {
		t.Errorf("SC_14001.spweapon_bag_size = %d, expected %d", got, want)
	}
	tx := newTx(ctx, game.DB.Queries, c.ID)
	if full, err := tx.spweaponFull(); err != nil || full {
		t.Errorf("empty storage full: %v %v", full, err)
	}
	// at the client's cap no more is sold
	if err := game.DB.Queries.SetSpWeaponBagExtra(ctx, c.ID, maxSpWeaponBag-spweaponBagSize); err != nil {
		t.Fatal(err)
	}
	if r := buy(); r == 0 {
		t.Errorf("sold above %d", maxSpWeaponBag)
	}
}

// TestEngine_AugmentConfirmWithoutReroll: confirming a reroll (CS_14207)
// without a pending one is refused; before, "keep the new one" copied the
// temporary attributes (0) over the augment's.
func TestEngine_AugmentConfirmWithoutReroll(t *testing.T) {
	var template uint32
	for id, config := range spweapons {
		if config.Random1 > 0 && (template == 0 || id < template) {
			template = id
		}
	}
	if template == 0 {
		t.Skip("no augment with random attributes")
	}
	ctx := context.Background()
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	row, err := game.DB.Queries.CreateSpWeapon(ctx, db.CreateSpWeaponParams{CommanderID: c.ID, TemplateID: template, Attr1: 1, Attr2: 1})
	if err != nil {
		t.Fatal(err)
	}
	client := fakeClient(c.ID)
	req := &protobuf.CS_14207{SpweaponId: proto.Uint32(row.ID), Cmd: proto.Uint32(spweaponConfirmExchange)}
	if err := game.handleConfirmReforgeSpWeapon(client, req); err != nil {
		t.Fatal(err)
	}
	if r := firstOne[*protobuf.SC_14208](t, client, 14208).GetResult(); r == 0 {
		t.Error("keeping a reroll that did not exist was accepted")
	}
	after, err := game.DB.Queries.GetSpWeapon(ctx, db.GetSpWeaponParams{CommanderID: c.ID, ID: row.ID})
	if err != nil {
		t.Fatal(err)
	}
	if after.Attr1 != 1 || after.Attr2 != 1 {
		t.Errorf("the attributes were left at %d/%d", after.Attr1, after.Attr2)
	}
}
