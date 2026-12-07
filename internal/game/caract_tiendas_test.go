//go:build !core

package game

// Tiendas cada 10 minutos (shoprefresh.go y sus ganchos
// en shopping.go, shops.go, worldport.go, guildshop.go, monthshops.go y
// admin_life.go): cuándo vence cada tienda, las compras que vencen con el
// período acortado, el petróleo y el refresco manual de la Tienda general.

import (
	"context"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// ahoraTiendas es un instante fijo a mitad de un período de 10 minutos.
var ahoraTiendas = time.Date(2026, 12, 1, 12, 3, 20, 0, gamedata.Zone())

// finDe es el fin del período de minutos que contiene now (los períodos
// empiezan en la medianoche, hora del servidor).
func finDe(now time.Time, minutos int) time.Time {
	local := now.In(gamedata.Zone())
	inicio := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, gamedata.Zone())
	n := int(local.Sub(inicio) / (time.Duration(minutos) * time.Minute))
	return inicio.Add(time.Duration((n+1)*minutos) * time.Minute)
}

func TestCaract_TiendasRefresco_Periodos(t *testing.T) {
	now := ahoraTiendas
	fin10 := finDe(now, 10)
	inicio10 := fin10.Add(-10 * time.Minute)
	t.Run("config_real", func(t *testing.T) {
		// 10 minutos, salvo packs y oil (apagados en la config real)
		if _, ok := shopPeriod(refreshPacks); ok {
			t.Fatal("packs acortado en la config real")
		}
		checks := map[string][2]time.Time{
			"street":          {streetRefreshAt(now), fin10},
			"merit":           {meritRefreshAt(now), fin10},
			"merit_inicio":    {meritPeriodStart(now), inicio10},
			"medal":           {medalShopRefreshAt(now), fin10},
			"minigame":        {miniGameShopRefreshAt(now), fin10},
			"minigame_inicio": {miniGameShopPeriodStart(now), inicio10},
			"guild":           {nextGuildShopRefresh(now), fin10},
			"oil":             {oilResetAt(now), nextDay(now)},
		}
		for nombre, c := range checks {
			if !c[0].Equal(c[1]) {
				t.Errorf("%s: %v, se esperaba %v", nombre, c[0], c[1])
			}
		}
		if got := monthKey(now); got != uint32(inicio10.Unix()) {
			t.Errorf("monthKey %d, se esperaba el inicio del período %d", got, inicio10.Unix())
		}
		if a, b := worldPortRotation(now); !a.Equal(inicio10) || !b.Equal(fin10) {
			t.Errorf("puertos de Sirena %v - %v", a, b)
		}
		for _, g := range []uint32{groupDaily, groupWeekly, groupMonthly} {
			goods := shopGoods{shopConfig: shopConfig{GroupType: g}}
			if g == groupDaily && goods.groupResetAt(now) != nextDay(now).Unix() {
				t.Errorf("grupo diario: %d", goods.groupResetAt(now))
			}
		}
	})
	t.Run("por_tienda", func(t *testing.T) {
		if err := conConfig(t, "shop_refresh.json", texto(`{"enabled": true, "minutes": 10, "shops": {"guild": {"minutes": 60}, "street": {"enabled": false}, "packs": {"minutes": 30}}}`), loadShopRefresh); err != nil {
			t.Fatal(err)
		}
		if got := nextGuildShopRefresh(now); !got.Equal(finDe(now, 60)) {
			t.Errorf("gremio cada 60: %v", got)
		}
		if got := streetRefreshAt(now); !got.Equal(nextExerciseReset(now)) {
			t.Errorf("street apagada: %v", got)
		}
		if got := meritRefreshAt(now); !got.Equal(fin10) {
			t.Errorf("merit: %v", got)
		}
		for _, g := range []uint32{groupDaily, groupWeekly, groupMonthly} {
			goods := shopGoods{shopConfig: shopConfig{GroupType: g}}
			if got := goods.groupResetAt(now); got != finDe(now, 30).Unix() {
				t.Errorf("grupo %d: %d, se esperaba el fin de 30 minutos", g, got)
			}
		}
		if got := (shopGoods{}).groupResetAt(now); got != 0 {
			t.Errorf("sin grupo: %d", got)
		}
	})
	t.Run("apagado", func(t *testing.T) {
		if err := conConfig(t, "shop_refresh.json", conEnabled(t, "shop_refresh.json", false), loadShopRefresh); err != nil {
			t.Fatal(err)
		}
		checks := map[string][2]time.Time{
			"street":          {streetRefreshAt(now), nextExerciseReset(now)},
			"merit":           {meritRefreshAt(now), nextDay(now)},
			"merit_inicio":    {meritPeriodStart(now), startOfDay(now)},
			"medal":           {medalShopRefreshAt(now), nextMonth(now)},
			"minigame":        {miniGameShopRefreshAt(now), nextMonth(now)},
			"minigame_inicio": {miniGameShopPeriodStart(now), startOfMonth(now)},
			"oil":             {oilResetAt(now), nextDay(now)},
		}
		for nombre, c := range checks {
			if !c[0].Equal(c[1]) {
				t.Errorf("%s: %v, se esperaba %v", nombre, c[0], c[1])
			}
		}
		local := now.In(gamedata.Zone())
		if got := monthKey(now); got != uint32(local.Year()*100+int(local.Month())) {
			t.Errorf("monthKey %d", got)
		}
		g := nextGuildShopRefresh(now)
		if !g.Equal(startOfDay(g)) || !g.After(now) || g.Sub(now) > 8*24*time.Hour || !slices.Contains(guildShopRefreshDays, serverWeekday(g)) {
			t.Errorf("gremio: %v", g)
		}
		if a, b := worldPortRotation(now); b.Sub(a) != time.Duration(worldPortRotationDays)*24*time.Hour && !b.Equal(nextMonth(now)) {
			t.Errorf("puertos de Sirena %v - %v", a, b)
		}
		for g, want := range map[uint32]int64{groupDaily: nextDay(now).Unix(), groupWeekly: periodStart(now, week).Add(week).Unix(), groupMonthly: nextMonth(now).Unix()} {
			if got := (shopGoods{shopConfig: shopConfig{GroupType: g}}).groupResetAt(now); got != want {
				t.Errorf("grupo %d: %d, se esperaba %d", g, got, want)
			}
		}
	})
}

// mercaderia es la primera fila de shop_template del género.
func mercaderia(t *testing.T, genre string, ok func(shopGoods) bool) uint32 {
	t.Helper()
	var ids []uint32
	for id, g := range shopTemplate {
		if g.Genre == genre && (ok == nil || ok(g)) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		t.Fatalf("ninguna fila de %s", genre)
	}
	slices.Sort(ids)
	return ids[0]
}

// Una compra que dura más que el período acortado se hizo antes de
// acortarlo: ya no cuenta. Con la función apagada cuenta hasta su vencimiento.
func TestCaract_TiendasRefresco_ComprasQueVencen(t *testing.T) {
	now := ahoraTiendas
	calle := mercaderia(t, genreShoppingStreet, nil)
	cuenta := func(t *testing.T, vence time.Time, cuando time.Time) uint32 {
		t.Helper()
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, now)
		if err := game.DB.AddShopPurchase(context.Background(), db.AddShopPurchaseParams{CommanderID: c.ID, ShopID: calle, ExpiresAt: vence.Unix(), Count: 1}); err != nil {
			t.Fatal(err)
		}
		p, err := shopPurchases(context.Background(), game.DB.Queries, c.ID, cuando)
		if err != nil {
			t.Fatal(err)
		}
		return p[calle]
	}
	oficial := nextExerciseReset(now)
	t.Run("encendido", func(t *testing.T) {
		if n := cuenta(t, oficial, now); n != 0 {
			t.Errorf("la compra del período largo cuenta %d", n)
		}
		if n := cuenta(t, streetRefreshAt(now), now); n != 1 {
			t.Errorf("la compra del período corto cuenta %d", n)
		}
		if n := cuenta(t, streetRefreshAt(now), streetRefreshAt(now).Add(time.Second)); n != 0 {
			t.Errorf("vencida cuenta %d", n)
		}
	})
	t.Run("apagado", func(t *testing.T) {
		if err := conConfig(t, "shop_refresh.json", conEnabled(t, "shop_refresh.json", false), loadShopRefresh); err != nil {
			t.Fatal(err)
		}
		if n := cuenta(t, oficial, now); n != 1 {
			t.Errorf("la compra del período oficial cuenta %d", n)
		}
	})
}

// El refresco manual de la Tienda general (CS_16001 de una fila
// shop_street_upgrade): se cobra y la tienda se reenvía (SC_22102) después
// de la respuesta, con un refresco más.
func TestCaract_TiendasRefresco_RefrescoManual(t *testing.T) {
	id := mercaderia(t, genreStreetUpgrade, func(g shopGoods) bool { return g.countAllows(0) })
	goods := shopTemplate[id]
	caso := func(t *testing.T) {
		t.Helper()
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, ahoraTiendas)
		enTx(t, game, c.ID, func(tx *Tx) error { return tx.AddResource(goods.ResourceType, 100000) })
		client := clienteFalso(c.ID)
		if err := game.handleShopping(client, &protobuf.CS_16001{Id: proto.Uint32(id), Number: proto.Uint32(1)}); err != nil {
			t.Fatal(err)
		}
		if r := primero[*protobuf.SC_16002](t, client, 16002).GetResult(); r != 0 {
			t.Fatalf("result %d", r)
		}
		ids := idsEnviados(t, client)
		if ids[len(ids)-1] != 22102 {
			t.Fatalf("enviados %v: falta SC_22102 al final", ids)
		}
		if n := primero[*protobuf.SC_22102](t, client, 22102).GetStreet().GetFlashCount(); n != 1 {
			t.Fatalf("flash_count %d", n)
		}
	}
	t.Run("encendido", caso)
	// el refresco manual no depende del interruptor
	t.Run("apagado", func(t *testing.T) {
		if err := conConfig(t, "shop_refresh.json", conEnabled(t, "shop_refresh.json", false), loadShopRefresh); err != nil {
			t.Fatal(err)
		}
		caso(t)
	})
}
