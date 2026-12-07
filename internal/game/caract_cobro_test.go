//go:build !core

package game

// handleCharge por cada camino (charge.go, la tienda por
// rotación y los packs gratis). La respuesta nunca es 0; acá se fija
// qué entrega cada camino y qué cuenta.

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// conTienda deja la tienda por rotación en st (nil: apagada) durante la
// prueba, sin otro proceso: shopScheme es una variable.
func conTienda(t *testing.T, st *shopSchemeState) {
	t.Helper()
	antes := shopScheme
	shopScheme = func() *shopSchemeState { return st }
	t.Cleanup(func() { shopScheme = antes })
}

// tiendaEn arma la tienda por rotación de la configuración real para now.
func tiendaEn(t *testing.T, now time.Time) *shopSchemeState {
	t.Helper()
	raw, err := gamedata.ServerFile("shop_scheme.json")
	if err != nil || raw == nil {
		t.Fatalf("shop_scheme.json: %v", err)
	}
	var config shopSchemeConfig
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}
	st, err := buildShopScheme(config, now)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

// cuentasTienda son las compras contadas por la tienda por rotación (todas).
func cuentasTienda(t *testing.T, game *Game, commanderID uint32) map[uint32]uint32 {
	t.Helper()
	m, err := game.DB.ActivityKeyList(context.Background(), commanderID, shopSchemeActivity, payCountAll)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// comprar manda CS_11501 y devuelve el resultado y los SC mandados.
func comprar(t *testing.T, game *Game, commanderID, id uint32) (uint32, []enviado) {
	t.Helper()
	client := clienteFalso(commanderID)
	if err := game.handleCharge(client, &protobuf.CS_11501{ShopId: proto.Uint32(id)}); err != nil {
		t.Fatal(err)
	}
	return primero[*protobuf.SC_11502](t, client, 11502).GetResult(), enviados(t, client)
}

func buscar[M any](lista []enviado, id int) (M, bool) {
	for _, e := range lista {
		if e.ID == id {
			return e.Msg.(M), true
		}
	}
	var cero M
	return cero, false
}


func TestCaract_Cobro_TiendaPackGratis(t *testing.T) {
	st := tiendaEn(t, diaTienda)
	conTienda(t, st)
	var conContenido, sinContenido, limiteUno uint32
	for _, id := range st.pay {
		_, ok := openFreePack(id)
		switch {
		case ok && contenidoFijo(id) && conContenido == 0:
			conContenido = id
		case !ok && sinContenido == 0:
			sinContenido = id
		}
		if r := st.rows[id]; ok && r.LimitType == 2 && r.LimitArg == 1 && limiteUno == 0 {
			limiteUno = id
		}
	}
	t.Logf("tienda del %s: %d packs de pago gratis, %d con gemas, %d canjes por petróleo, %d tarjetas", diaTienda.Format(time.DateOnly), len(st.pay), len(st.gift), len(st.gemOil), len(st.monthCard))
	t.Run("con_contenido", func(t *testing.T) {
		if conContenido == 0 {
			t.Fatal("ningún pack gratis con contenido")
		}
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, diaTienda)
		antes := buzon(t, game, c.ID)
		r, sc := comprar(t, game, c.ID, conContenido)
		if r != 5002 {
			t.Fatalf("result %d", r)
		}
		aviso, ok := buscar[*protobuf.SC_11503](sc, 11503)
		if !ok || aviso.GetShopId() != conContenido || aviso.GetGem() != 0 || aviso.GetGemFree() != 0 {
			t.Fatalf("SC_11503 %v", aviso)
		}
		if _, ok := buscar[*protobuf.SC_11004](sc, 11004); ok {
			t.Fatal("un pack gratis no manda SC_11004")
		}
		if d := buzon(t, game, c.ID) - antes; d != 1 {
			t.Fatalf("%d correos nuevos", d)
		}
		if n := cuentasTienda(t, game, c.ID)[conContenido]; n != 1 {
			t.Fatalf("contado %d veces", n)
		}
	})
	t.Run("sin_contenido", func(t *testing.T) {
		if sinContenido == 0 {
			// ninguno: todos los de pay_data_display tienen contenido. Una
			// fila sin nada que entregar, puesta entre los gratis
			sinContenido = 999999
			copia := *st
			copia.rows = map[uint32]payRow{sinContenido: {Name: "prueba sin contenido"}}
			for k, v := range st.rows {
				copia.rows[k] = v
			}
			copia.pay = append(append([]uint32{}, st.pay...), sinContenido)
			conTienda(t, &copia)
		}
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, diaTienda)
		antes := buzon(t, game, c.ID)
		r, sc := comprar(t, game, c.ID, sinContenido)
		if _, ok := buscar[*protobuf.SC_11503](sc, 11503); r != 5002 || !ok {
			t.Fatalf("result %d, SC %v", r, sc)
		}
		if buzon(t, game, c.ID) != antes {
			t.Fatal("sin contenido no hay correo")
		}
		if n := cuentasTienda(t, game, c.ID)[sinContenido]; n != 1 {
			t.Fatalf("contado %d veces", n)
		}
	})
	t.Run("limite", func(t *testing.T) {
		if limiteUno == 0 {
			t.Fatal("ningún pack gratis con límite 1")
		}
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, diaTienda)
		if r, _ := comprar(t, game, c.ID, limiteUno); r != 5002 {
			t.Fatalf("primera compra: result %d", r)
		}
		antes := buzon(t, game, c.ID)
		r, sc := comprar(t, game, c.ID, limiteUno)
		if r != chargeLimitReached {
			t.Fatalf("segunda compra: result %d, se esperaba %d", r, chargeLimitReached)
		}
		if _, ok := buscar[*protobuf.SC_11503](sc, 11503); ok || buzon(t, game, c.ID) != antes {
			t.Fatal("con el límite no se entrega nada")
		}
		if n := cuentasTienda(t, game, c.ID)[limiteUno]; n != 1 {
			t.Fatalf("contado %d veces", n)
		}
	})
}

func TestCaract_Cobro_GemasPorPetroleo(t *testing.T) {
	st := tiendaEn(t, diaTienda)
	conTienda(t, st)
	var id, precio uint32
	for k, p := range st.gemOil {
		if r := st.rows[k]; r.LimitArg == 0 || r.LimitArg >= 2 {
			if id == 0 || k < id {
				id, precio = k, p
			}
		}
	}
	if id == 0 {
		t.Fatal("ningún canje de gemas por petróleo que se pueda comprar dos veces")
	}
	row := st.rows[id]
	t.Logf("canje %d (%s): %d petróleo, gem %d extra %d first_pay_double %d, límite %d/%d", id, row.Name, precio, row.Gem, row.ExtraGem, row.FirstPayDouble, row.LimitType, row.LimitArg)
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	enTx(t, game, c.ID, func(tx *Tx) error { return tx.AddResource(ResourceOil, 3*precio) })
	gemas := func(primera bool) uint32 {
		if row.FirstPayDouble != 0 && primera {
			return row.Gem * 2
		}
		return row.Gem + row.ExtraGem
	}
	for i, primera := range []bool{true, false} {
		antes := recursos(t, game, c.ID)
		r, sc := comprar(t, game, c.ID, id)
		despues := recursos(t, game, c.ID)
		if r != 5002 {
			t.Fatalf("compra %d: result %d", i+1, r)
		}
		if d := antes[ResourceOil] - despues[ResourceOil]; d != precio {
			t.Errorf("compra %d: gastó %d de petróleo, el precio es %d", i+1, d, precio)
		}
		if d := despues[ResourceGem] - antes[ResourceGem]; d != gemas(primera) {
			t.Errorf("compra %d: %d gemas, se esperaban %d", i+1, d, gemas(primera))
		}
		aviso, ok := buscar[*protobuf.SC_11503](sc, 11503)
		if !ok || aviso.GetGem() != gemas(primera) {
			t.Errorf("compra %d: SC_11503 %v", i+1, aviso)
		}
		if _, ok := buscar[*protobuf.SC_11004](sc, 11004); !ok {
			t.Errorf("compra %d: falta SC_11004", i+1)
		}
	}
	t.Run("sin_petroleo", func(t *testing.T) {
		g := nuevoJuego(t)
		c := nuevoComandante(t, g.DB, diaTienda)
		enTx(t, g, c.ID, func(tx *Tx) error {
			return tx.SpendResource(ResourceOil, recursos(t, g, c.ID)[ResourceOil])
		})
		antes := recursos(t, g, c.ID)
		r, sc := comprar(t, g, c.ID, id)
		if r != chargeNoOil {
			t.Fatalf("result %d, se esperaba %d", r, chargeNoOil)
		}
		if _, ok := buscar[*protobuf.SC_11503](sc, 11503); ok {
			t.Fatal("sin petróleo no hay SC_11503")
		}
		if despues := recursos(t, g, c.ID); despues[ResourceGem] != antes[ResourceGem] {
			t.Fatal("sin petróleo no hay gemas")
		}
		if n := cuentasTienda(t, g, c.ID)[id]; n != 0 {
			t.Fatalf("contado %d veces", n)
		}
	})
}

func TestCaract_Cobro_TarjetaMensual(t *testing.T) {
	st := tiendaEn(t, diaTienda)
	conTienda(t, st)
	if len(st.monthCard) == 0 {
		t.Skip("la configuración real no da tarjetas mensuales")
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	r, sc := comprar(t, game, c.ID, st.monthCard[0])
	if _, ok := buscar[*protobuf.SC_11503](sc, 11503); r != 5002 || !ok {
		t.Fatalf("result %d, SC %v", r, sc)
	}
}

// Sin la tienda por rotación: el pack de pago conocido se manda por correo
// (sin SC_11503); uno desconocido, o con los packs gratis apagados, nada.
func TestCaract_Cobro_SinTienda(t *testing.T) {
	conTienda(t, nil)
	var conocido uint32
	for _, id := range idsDePago(t) {
		if _, ok := openFreePack(id); ok && contenidoFijo(id) && !payPacks[id].CruisePass && payPacks[id].LevelTo == 0 && payPacks[id].Service != payServiceMonthCard { // la Trade License manda además el paquete del día (monthcard.go)
			conocido = id
			break
		}
	}
	if conocido == 0 {
		t.Fatal("ningún pack gratis con contenido")
	}
	caso := func(t *testing.T, id uint32, correos int64) {
		t.Helper()
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, diaTienda)
		antes := buzon(t, game, c.ID)
		r, sc := comprar(t, game, c.ID, id)
		if r != 5002 {
			t.Fatalf("result %d", r)
		}
		if _, ok := buscar[*protobuf.SC_11503](sc, 11503); ok {
			t.Fatal("sin la tienda por rotación no hay SC_11503")
		}
		if d := buzon(t, game, c.ID) - antes; d != correos {
			t.Fatalf("%d correos nuevos, se esperaban %d", d, correos)
		}
		if len(cuentasTienda(t, game, c.ID)) != 0 {
			t.Fatal("sin la tienda por rotación no se cuenta")
		}
	}
	t.Run("pack_conocido", func(t *testing.T) { caso(t, conocido, 1) })
	t.Run("desconocido", func(t *testing.T) { caso(t, 999999, 0) })
	t.Run("packs_gratis_apagados", func(t *testing.T) {
		if err := conConfig(t, "free_packs.json", texto(`{"enabled": false}`), loadFreePacks); err != nil {
			t.Fatal(err)
		}
		caso(t, conocido, 0)
	})
}
