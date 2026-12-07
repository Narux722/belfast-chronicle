package game

// Tope mensual de Specialized Core.

import (
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestOraculo_Naves_TopeSpecializedCore: el drop virtual tipo 20 da
// min(tope − lo del mes, cantidad) del ítem del límite (model/vo/drop.lua,
// tipo 20, con gameset urpt_chapter_max [59010, 5000]) y lo cuenta; el juego
// lee la cuenta de SC_15001.limit_list y la pone en 0 al cambiar el mes
// (shopsproxy.lua).
func TestOraculo_Naves_TopeSpecializedCore(t *testing.T) {
	oficial(t)
	topeDeCores(t, nil)
}

// topeDeCores comprueba el tope mensual con un comandante nuevo; después (si
// no es nil) sigue desde ese estado, con las mismas ayudas.
func topeDeCores(t *testing.T, despues func(dar func(uint32) uint32, limite func(time.Time) uint32)) {
	t.Helper()
	if specializedCoreCap != [2]uint32{59010, 5000} || itemSpecializedCore != 59010 {
		t.Fatalf("urpt_chapter_max %v, ítem %d; el cliente 9.3.397 tiene [59010, 5000]", specializedCoreCap, itemSpecializedCore)
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	ctx := t.Context()
	tiene := func() uint32 {
		items, err := game.DB.ListItems(ctx, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range items {
			if it.ItemID == itemSpecializedCore {
				return it.Count
			}
		}
		return 0
	}
	dar := func(n uint32) uint32 {
		antes := tiene()
		enTx(t, game, c.ID, func(tx *Tx) error {
			return tx.grantDrops([]*protobuf.DROPINFO{dropInfo(dropTypeVItem, vitemSpecializedCore, n)})
		})
		return tiene() - antes
	}
	limite := func(now time.Time) uint32 {
		list, err := specializedCoreLimitList(ctx, game.DB.Queries, c.ID, now)
		if err != nil || len(list) != 1 || list[0].GetId() != 59010 {
			t.Fatalf("limit_list %v (%v)", list, err)
		}
		return list[0].GetCount()
	}
	for i, caso := range []struct{ pide, da uint32 }{{4000, 4000}, {2000, 1000}, {500, 0}} {
		if got := dar(caso.pide); got != caso.da {
			t.Errorf("entrega %d (%d): se dieron %d, el cliente da %d", i, caso.pide, got, caso.da)
		}
	}
	if got := limite(time.Now()); got != 5000 {
		t.Errorf("limit_list: %d, se esperaba 5000", got)
	}
	if got := limite(time.Now().AddDate(0, 1, 0)); got != 0 {
		t.Errorf("el mes que viene: %d, el juego empieza de 0", got)
	}
	if despues != nil {
		despues(dar, limite)
	}
}
