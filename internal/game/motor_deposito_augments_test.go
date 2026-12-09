package game

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestMotor_DepositoDeAugments: la ampliación del depósito de augments de la
// tienda de gemas (spweapon_bag_size, la 61018 del cliente EN: +10 por 100
// gemas) se cobra y queda: SC_14001 la manda al entrar y el depósito lleno la
// cuenta. Antes el servidor rechazaba la compra y mandaba siempre 150.
func TestMotor_DepositoDeAugments(t *testing.T) {
	var id uint32
	for gid, goods := range shopTemplate {
		if goods.effect == effectSpWeaponBagSize && (id == 0 || gid < id) {
			id = gid
		}
	}
	if id == 0 {
		t.Fatal("ninguna fila de la tienda amplía el depósito de augments")
	}
	goods := shopTemplate[id]
	ctx := context.Background()
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, time.Now())
	enTx(t, game, c.ID, func(tx *Tx) error { return tx.AddResource(goods.ResourceType, 100000) })
	amount, ok := goods.amount(1, c.Level)
	if !ok || amount == 0 {
		t.Fatalf("fila %d: sin cantidad", id)
	}
	comprar := func() uint32 {
		t.Helper()
		client := clienteFalso(c.ID)
		if err := game.handleShopping(client, &protobuf.CS_16001{Id: proto.Uint32(id), Number: proto.Uint32(1)}); err != nil {
			t.Fatal(err)
		}
		return primero[*protobuf.SC_16002](t, client, 16002).GetResult()
	}
	for vez := 1; vez <= 2; vez++ {
		if r := comprar(); r != 0 {
			t.Fatalf("compra %d de la fila %d: result %d", vez, id, r)
		}
	}
	depot, err := equipmentDepot(ctx, game.DB.Queries, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := depot.GetSpweaponBagSize(), spweaponBagSize+2*amount; got != want {
		t.Errorf("SC_14001.spweapon_bag_size = %d, se esperaba %d", got, want)
	}
	tx := newTx(ctx, game.DB.Queries, c.ID)
	if full, err := tx.spweaponFull(); err != nil || full {
		t.Errorf("depósito vacío lleno: %v %v", full, err)
	}
	// al tope del cliente no se vende más
	if err := game.DB.Queries.SetSpWeaponBagExtra(ctx, c.ID, maxSpWeaponBag-spweaponBagSize); err != nil {
		t.Fatal(err)
	}
	if r := comprar(); r == 0 {
		t.Errorf("se vendió por encima de %d", maxSpWeaponBag)
	}
}

// TestMotor_AugmentConfirmarSinRerol: confirmar un rerol (CS_14207) sin uno
// pendiente se rechaza; antes "quedarse con el nuevo" copiaba los
// atributos temporales (0) sobre los del augment.
func TestMotor_AugmentConfirmarSinRerol(t *testing.T) {
	var template uint32
	for id, config := range spweapons {
		if config.Random1 > 0 && (template == 0 || id < template) {
			template = id
		}
	}
	if template == 0 {
		t.Skip("ningún augment con atributos al azar")
	}
	ctx := context.Background()
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, time.Now())
	row, err := game.DB.Queries.CreateSpWeapon(ctx, db.CreateSpWeaponParams{CommanderID: c.ID, TemplateID: template, Attr1: 1, Attr2: 1})
	if err != nil {
		t.Fatal(err)
	}
	client := clienteFalso(c.ID)
	req := &protobuf.CS_14207{SpweaponId: proto.Uint32(row.ID), Cmd: proto.Uint32(spweaponConfirmExchange)}
	if err := game.handleConfirmReforgeSpWeapon(client, req); err != nil {
		t.Fatal(err)
	}
	if r := primero[*protobuf.SC_14208](t, client, 14208).GetResult(); r == 0 {
		t.Error("se aceptó quedarse con un rerol que no había")
	}
	after, err := game.DB.Queries.GetSpWeapon(ctx, db.GetSpWeaponParams{CommanderID: c.ID, ID: row.ID})
	if err != nil {
		t.Fatal(err)
	}
	if after.Attr1 != 1 || after.Attr2 != 1 {
		t.Errorf("los atributos quedaron en %d/%d", after.Attr1, after.Attr2)
	}
}
