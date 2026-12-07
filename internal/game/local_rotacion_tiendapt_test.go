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

// TestMotor_TiendaConPTVirtual: la tienda del Remaster de r06 (1000002) cobra
// con su PT, un ítem virtual (activity_shop_template resource_category 8,
// 221001). El cliente muestra el saldo de la página de PT y deja comprar; el
// servidor solo cobraba recursos e ítems y rechazaba todas las compras
// (auditoría estática de las rotaciones, A3). Ahora el ítem baja y lo gastado
// pasa al data1 guardado de la página de PT tipo 174, así el total de hitos no baja.
func TestMotor_TiendaConPTVirtual(t *testing.T) {
	const tienda = 1000002
	rot := rotacionCon(t, tienda)
	if rot == "" {
		t.Skip("ninguna rotación abre la tienda 1000002")
	}
	if !conRotacionActiva(t, rot) {
		return
	}
	var goodsID uint32
	var goods selectableGoods
	for id, g := range eventPages().goods {
		if g.Activity == tienda && g.ResourceCategory == dropTypeVItem && len(gamedata.IDs(g.CommodityIDList)) == 0 && len(gamedata.IDs(g.LimitArgs)) == 0 && (goodsID == 0 || id < goodsID) {
			goodsID, goods = id, g
		}
	}
	if goodsID == 0 {
		t.Fatal("la tienda 1000002 no tiene artículos pagados con PT virtual")
	}
	var pagina activityConfig
	for _, config := range openActivities(time.Now()) {
		if row, ok := eventPages().pts[config.ConfigID]; ok && (config.Type == activityTypePTBuff || config.Type == activityTypePTBuffMark2) && ptIsItem(row) && row.Pt == goods.ResourceType {
			pagina = config
		}
	}
	if pagina.ID == 0 {
		t.Fatalf("ninguna página de PT abierta cuenta el ítem %d", goods.ResourceType)
	}
	ctx := context.Background()
	store := nuevaBase(t)
	c := nuevoComandante(t, store, time.Now())
	saldo := goods.ResourceNum + 500
	if err := store.Queries.AddVirtualItem(ctx, db.AddVirtualItemParams{CommanderID: c.ID, ItemID: goods.ResourceType, Amount: saldo}); err != nil {
		t.Fatal(err)
	}
	tx := newTx(ctx, store.Queries, c.ID)
	drops, err := tx.buySelectableGoods(activityConfigs[tienda], &protobuf.CS_11202{
		ActivityId: proto.Uint32(tienda), Cmd: proto.Uint32(1), Arg1: proto.Uint32(goodsID), Arg2: proto.Uint32(1),
	}, time.Now())
	if err != nil {
		t.Fatalf("la compra del artículo %d (%d del ítem %d) se rechazó: %v", goodsID, goods.ResourceNum, goods.ResourceType, err)
	}
	if len(drops) == 0 {
		t.Fatal("la compra no dio nada")
	}
	queda, err := store.Queries.GetVirtualItem(ctx, db.GetVirtualItemParams{CommanderID: c.ID, ItemID: goods.ResourceType})
	if err != nil {
		t.Fatal(err)
	}
	if queda != saldo-goods.ResourceNum {
		t.Errorf("quedan %d del ítem, se esperaban %d", queda, saldo-goods.ResourceNum)
	}
	state, err := activityState(ctx, store.Queries, c.ID, pagina)
	if err != nil {
		t.Fatal(err)
	}
	if state.Data1 != goods.ResourceNum {
		t.Errorf("la página de PT %d guardó data1 %d, se esperaba lo gastado (%d)", pagina.ID, state.Data1, goods.ResourceNum)
	}
	// sin saldo: se rechaza
	if _, err := tx.buySelectableGoods(activityConfigs[tienda], &protobuf.CS_11202{
		ActivityId: proto.Uint32(tienda), Cmd: proto.Uint32(1), Arg1: proto.Uint32(goodsID), Arg2: proto.Uint32(1),
	}, time.Now()); err == nil && queda < goods.ResourceNum {
		t.Error("sin saldo la compra pasó")
	}
}
