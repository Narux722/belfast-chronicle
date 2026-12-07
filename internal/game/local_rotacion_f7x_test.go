//go:build !core

package game

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestMotor_FuegosArtificiales: los fuegos (tipo 92). config_data 4672 =
// [2 por día, [recurso 301, 350], 14 fuegos]; hacer uno (cmd 1) cuesta 350 del
// recurso, entra a data1_list y suma uno al data1 de la página de PT de los
// fuegos (link_id del ítem, 4671); el día 1 se pueden hacer 2.
func TestMotor_FuegosArtificiales(t *testing.T) {
	config := abrirDesde(t, 4672, activityTypeFirework, 1)
	pt := abrirDesde(t, 4671, activityTypePTBuff, 1)
	reglas := fireworkRulesOf(config)
	if reglas.perDay != 2 || reglas.resource != 301 || reglas.cost != 350 || len(reglas.fireworks) != 14 {
		t.Fatalf("config_data de 4672: %+v", reglas)
	}
	if fireworkItems()[reglas.fireworks[0]] != 4671 {
		t.Fatalf("el fuego %d enlaza %d, el cliente dice 4671", reglas.fireworks[0], fireworkItems()[reglas.fireworks[0]])
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	hacer := func(fuego uint32) uint32 {
		return operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(4672), Cmd: proto.Uint32(1), Arg1: proto.Uint32(fuego)}).GetResult()
	}
	if r := hacer(reglas.fireworks[0]); r == 0 {
		t.Error("hizo un fuego sin Festive Shooting Stars")
	}
	enTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops(configDrops([][]uint32{{dropTypeResource, 301, 2000}}))
	})
	if r := hacer(999); r == 0 {
		t.Error("hizo un fuego que no es de la actividad")
	}
	if r := hacer(reglas.fireworks[0]); r != 0 {
		t.Fatalf("primer fuego: result %d", r)
	}
	if r := hacer(reglas.fireworks[0]); r == 0 {
		t.Error("hizo dos veces el mismo fuego")
	}
	if r := hacer(reglas.fireworks[1]); r != 0 {
		t.Fatalf("segundo fuego: result %d", r)
	}
	if r := hacer(reglas.fireworks[2]); r == 0 {
		t.Error("hizo un tercer fuego el día 1 (son 2 por día)")
	}
	if s := estadoDe(t, game, c.ID, config); len(s.Data1List) != 2 {
		t.Errorf("fuegos hechos: %v", s.Data1List)
	}
	if s := estadoDe(t, game, c.ID, pt); s.Data1 != 2 {
		t.Errorf("la página de PT de los fuegos cuenta %d, se esperaban 2", s.Data1)
	}
	if left := fireworksLeft(config, 2, time.Now()); left != 0 {
		t.Errorf("quedan %d por hacer hoy, se esperaba 0", left)
	}
}

// TestMotor_SobresDeLaPlaya: el tablero de diez sobres (tipo 90, 4616). Uno
// por día (min(10, día) - data1); abrir un lugar (cmd 1, arg1) da un premio de
// config_client que no salió todavía: number[1] el premio, award_list lo que
// trae; el lugar va a data2_list y el premio a data1_list.
func TestMotor_SobresDeLaPlaya(t *testing.T) {
	config := abrirDesde(t, 4616, activityTypePacketLottery, 3)
	premios := packetPrizesOf(config, activityClientConfigs()[4616])
	if len(premios.drops) != 10 || len(premios.groups) != 4 {
		t.Fatalf("4616: %d premios en %d grupos; el cliente dice 10 en 4", len(premios.drops), len(premios.groups))
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	abrir := func(lugar uint32) *protobuf.SC_11203 {
		return operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(4616), Cmd: proto.Uint32(1), Arg1: proto.Uint32(lugar)})
	}
	ganados := map[uint32]bool{}
	for _, lugar := range []uint32{4, 9, 1} {
		reply := abrir(lugar)
		if reply.GetResult() != 0 || len(reply.GetNumber()) != 1 || len(reply.GetAwardList()) != 1 {
			t.Fatalf("lugar %d: result %d number %v premios %v", lugar, reply.GetResult(), reply.GetNumber(), reply.GetAwardList())
		}
		premio := reply.GetNumber()[0]
		if ganados[premio] {
			t.Errorf("el premio %d salió dos veces", premio)
		}
		ganados[premio] = true
		if d := premios.drops[premio]; reply.GetAwardList()[0].GetId() != d[1] {
			t.Errorf("premio %d: trajo %v, config_client dice %v", premio, reply.GetAwardList()[0], d)
		}
	}
	if r := abrir(4).GetResult(); r == 0 {
		t.Error("abrió dos veces el mismo lugar")
	}
	if r := abrir(2).GetResult(); r == 0 {
		t.Error("abrió un cuarto sobre el día 3")
	}
	if r := abrir(11).GetResult(); r == 0 {
		t.Error("abrió un lugar que el tablero no tiene")
	}
	if s := estadoDe(t, game, c.ID, config); s.Data1 != 3 || len(s.Data1List) != 3 {
		t.Errorf("data1 %d, premios %v", s.Data1, s.Data1List)
	}
}

// TestMotor_Santuario: la página del santuario de Año Nuevo (tipo 63, 5142).
// El deseo se pide en el minijuego (CMD_SPECIAL_GAME op 2 de las cartas de las
// naves) y cuenta en data2 de la página; cmd 1 da la invitación del año con el
// último día llegado y siete deseos, una sola vez.
func TestMotor_Santuario(t *testing.T) {
	const pagina, juegoNaves, juegoCapitan = 5142, 61, 62
	hub := miniGames[juegoNaves].HubID
	if miniGames[juegoNaves].Type != miniGameTypeShrineShips || miniGames[juegoCapitan].HubID != hub {
		t.Fatalf("juegos %d y %d: %+v", juegoNaves, juegoCapitan, miniGames[juegoNaves])
	}
	if !shrineGameCounts(miniGames[juegoNaves]) || shrineGameCounts(miniGames[juegoCapitan]) {
		t.Error("en un santuario con cartas cuenta el deseo de las cartas, no el del capitán")
	}
	if !shrineGameCounts(miniGames[20]) {
		t.Error("en un santuario sin cartas (juego 20) cuenta el deseo del capitán")
	}
	abrirActividad(t, miniGameHub[hub].ActID, activityConfigs[miniGameHub[hub].ActID].Type)
	config := abrirDesde(t, pagina, activityTypeShrine, 7)
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	cobrar := func() *protobuf.SC_11203 {
		return operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(pagina), Cmd: proto.Uint32(1)})
	}
	if r := cobrar().GetResult(); r == 0 {
		t.Error("dio el premio sin deseos")
	}
	cliente := clienteFalso(c.ID)
	if err := game.handleMiniGameOperation(cliente, &protobuf.CS_26103{Hubid: proto.Uint32(hub), Cmd: proto.Uint32(miniGameSpecial), Args1: []uint32{juegoNaves, miniGameRequestSave, 0, 1, 74}}); err != nil {
		t.Fatal(err)
	}
	if r := primero[*protobuf.SC_26104](t, cliente, 26104).GetResult(); r != 0 {
		t.Fatalf("deseo en el minijuego: result %d", r)
	}
	if s := estadoDe(t, game, c.ID, config); s.Data2 != 1 {
		t.Fatalf("data2 %d después de un deseo", s.Data2)
	}
	enTx(t, game, c.ID, func(tx *Tx) error {
		// los deseos de los otros seis días (el minijuego da uno por día)
		for i := 0; i < 5; i++ {
			if err := tx.shrineWish(miniGames[juegoNaves], miniGameRequestSave, time.Now()); err != nil {
				return err
			}
		}
		return tx.shrineWish(miniGames[juegoCapitan], miniGameRequestSave, time.Now())
	})
	if r := cobrar().GetResult(); r == 0 {
		t.Error("dio el premio con seis deseos (el del capitán no cuenta)")
	}
	enTx(t, game, c.ID, func(tx *Tx) error { return tx.shrineWish(miniGames[juegoNaves], miniGameRequestSave, time.Now()) })
	premio := cobrar()
	if premio.GetResult() != 0 || len(premio.GetAwardList()) != 1 || premio.GetAwardList()[0].GetId() != shrinePrizes[pagina] {
		t.Fatalf("premio: result %d, %v", premio.GetResult(), premio.GetAwardList())
	}
	if s := estadoDe(t, game, c.ID, config); s.Data1 != 1 {
		t.Errorf("data1 %d después del premio", s.Data1)
	}
	if r := cobrar().GetResult(); r == 0 {
		t.Error("dio el premio dos veces")
	}
	// con siete deseos y el tercer día, todavía no
	temprano := abrirDesde(t, 4603, activityTypeShrine, 3)
	enTx(t, game, c.ID, func(tx *Tx) error {
		estado, err := activityState(tx.ctx, tx.Queries, tx.commanderID, temprano)
		if err != nil {
			return err
		}
		estado.Data2 = 7
		return tx.SaveActivity(tx.ctx, db.SaveActivityParams(estado))
	})
	if r := operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(4603), Cmd: proto.Uint32(1)}).GetResult(); r == 0 {
		t.Error("dio el premio el tercer día")
	}
	// los cinco premios son invitaciones que el cliente tiene
	items, err := gamedata.Table[struct {
		Usage string `json:"usage"`
	}]("item_data_statistics")
	if err != nil {
		t.Fatal(err)
	}
	for pagina, premio := range shrinePrizes {
		if activityConfigs[pagina].Type != activityTypeShrine || items[premio].Usage != "usage_invitation" {
			t.Errorf("página %d (tipo %d): el premio %d es %q", pagina, activityConfigs[pagina].Type, premio, items[premio].Usage)
		}
	}
}

// TestMotor_TiendaDelParque: la tienda del parque de diversiones (tipo 77,
// 4606) compra como la tienda de evento: cmd 1, el articulo y la cantidad,
// con su tope y su precio; data1_list y data2_list lo comprado.
func TestMotor_TiendaDelParque(t *testing.T) {
	config := abrirActividad(t, 4606, activityTypeShopProgress)
	articulos := gamedata.IDs(config.ConfigData)
	if len(articulos) != 9 {
		t.Fatalf("articulos de 4606: %v", articulos)
	}
	articulo := eventPages().goods[articulos[0]]
	if articulo.Activity != 4606 || articulo.ResourceCategory != dropTypeResource || articulo.NumLimit != 1 {
		t.Fatalf("articulo %d: %+v", articulos[0], articulo)
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	comprar := func(id uint32) *protobuf.SC_11203 {
		return operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(4606), Cmd: proto.Uint32(1), Arg1: proto.Uint32(id), Arg2: proto.Uint32(1)})
	}
	if r := comprar(articulos[0]).GetResult(); r == 0 {
		t.Error("compro sin el recurso de la tienda")
	}
	enTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops(configDrops([][]uint32{{dropTypeResource, articulo.ResourceType, 5}}))
	})
	compra := comprar(articulos[0])
	if compra.GetResult() != 0 || len(compra.GetAwardList()) != 1 || compra.GetAwardList()[0].GetId() != articulo.CommodityID {
		t.Fatalf("compra: result %d, %v", compra.GetResult(), compra.GetAwardList())
	}
	if r := comprar(articulos[0]).GetResult(); r == 0 {
		t.Error("compro mas que el tope del articulo")
	}
	if r := operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(4606), Cmd: proto.Uint32(2), Arg1: proto.Uint32(3)}).GetResult(); r == 0 {
		t.Error("acepto el premio por progreso, que el cliente 9.3.397 no tiene")
	}
	listas, err := activityKeyValues(context.Background(), game.DB.Queries, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	info := &protobuf.ACTIVITYINFO{}
	if err := eventPageInfo(context.Background(), game.DB.Queries, c.ID, config, estadoDe(t, game, c.ID, config), info, listas); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(info.GetData1List(), []uint32{articulos[0]}) || !slices.Equal(info.GetData2List(), []uint32{1}) {
		t.Errorf("data1_list %v, data2_list %v", info.GetData1List(), info.GetData2List())
	}
}

// TestMotor_MundoEnLaPintura: World Within the Painting (tipo 79, 4667). Los
// puntos llegan como drops de los items del tablero; cmd 1 descubre una
// casilla (la primera donde sea, las demas al lado de una descubierta) y los
// cofres dan un sobre rojo; cmd 2 pone un hito sobre casillas descubiertas.
// Todas las casillas dan a Hai Chi y todos los hitos a Hai Tien.
func TestMotor_MundoEnLaPintura(t *testing.T) {
	config := abrirActividad(t, 4667, activityTypeWorldInPicture)
	sobres := abrirActividad(t, 4665, activityTypeRedPackets)
	id, tablero := worldPictureGridOf(config)
	if id != 2 || len(tablero.Map) != 2 || tablero.Map[0]*tablero.Map[1] != 35 || len(tablero.Box) != 9 || len(tablero.Zone) != 7 {
		t.Fatalf("tablero %d: %+v", id, tablero)
	}
	if p := worldPictureItems()[tablero.TicketItem]; p.activity != 4667 || p.landmark {
		t.Fatalf("item de exploracion: %+v", p)
	}
	filas, columnas := tablero.Map[0], tablero.Map[1]
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	op := func(cmd, a1, a2 uint32) *protobuf.SC_11203 {
		return operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(4667), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(a1), Arg2: proto.Uint32(a2)})
	}
	if r := op(worldPictureTurn, 3, 4).GetResult(); r == 0 {
		t.Error("descubrio una casilla sin puntos")
	}
	enTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops(configDrops([][]uint32{{dropTypeVItem, tablero.TicketItem, 35}, {dropTypeVItem, tablero.ExploreItem, 7}}))
	})
	if s := estadoDe(t, game, c.ID, config); s.Data2 != 35 || s.Data3 != 7 {
		t.Fatalf("puntos: exploracion %d, hitos %d", s.Data2, s.Data3)
	}
	// la primera casilla, un cofre: un sobre rojo
	primera := op(worldPictureTurn, 3, 4)
	if primera.GetResult() != 0 || len(primera.GetAwardList()) != 1 || primera.GetAwardList()[0].GetType() != dropTypeVItem || redPacketItems()[primera.GetAwardList()[0].GetId()] != 4665 {
		t.Fatalf("primera casilla (cofre): result %d, %v", primera.GetResult(), primera.GetAwardList())
	}
	if r := op(worldPictureTurn, 1, 1).GetResult(); r == 0 {
		t.Error("descubrio una casilla que no toca ninguna descubierta")
	}
	if r := op(worldPictureTurn, 3, 4).GetResult(); r == 0 {
		t.Error("descubrio dos veces la misma casilla")
	}
	if r := op(worldPictureDraw, 1, 0).GetResult(); r == 0 {
		t.Error("puso un hito sobre una casilla sin descubrir")
	}
	descubiertas := map[[2]uint32]bool{{3, 4}: true}
	var ultima *protobuf.SC_11203
	for len(descubiertas) < 35 {
		avance := false
		for f := uint32(1); f <= filas; f++ {
			for col := uint32(1); col <= columnas; col++ {
				if descubiertas[[2]uint32{f, col}] || !(descubiertas[[2]uint32{f + 1, col}] || descubiertas[[2]uint32{f - 1, col}] || descubiertas[[2]uint32{f, col + 1}] || descubiertas[[2]uint32{f, col - 1}]) {
					continue
				}
				ultima = op(worldPictureTurn, f, col)
				if ultima.GetResult() != 0 {
					t.Fatalf("casilla (%d, %d): result %d", f, col, ultima.GetResult())
				}
				descubiertas[[2]uint32{f, col}] = true
				avance = true
			}
		}
		if !avance {
			t.Fatal("el tablero no se puede recorrer")
		}
	}
	conNave := false
	for _, d := range ultima.GetAwardList() {
		conNave = conNave || d.GetType() == dropTypeShip && d.GetId() == worldPictureShips[2][0]
	}
	if !conNave {
		t.Errorf("la ultima casilla no dio la nave: %v", ultima.GetAwardList())
	}
	if s := estadoDe(t, game, c.ID, sobres); s.Data1 != 9 {
		t.Errorf("sobres rojos de los nueve cofres: %d", s.Data1)
	}
	for hito := uint32(1); hito <= 7; hito++ {
		r := op(worldPictureDraw, hito, 0)
		if r.GetResult() != 0 {
			t.Fatalf("hito %d: result %d", hito, r.GetResult())
		}
		if hito == 7 && (len(r.GetAwardList()) != 1 || r.GetAwardList()[0].GetId() != worldPictureShips[2][1]) {
			t.Errorf("el ultimo hito no dio la nave: %v", r.GetAwardList())
		}
	}
	if r := op(worldPictureDraw, 1, 0).GetResult(); r == 0 {
		t.Error("puso dos veces el mismo hito")
	}
	listas, err := activityKeyValues(context.Background(), game.DB.Queries, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	info := &protobuf.ACTIVITYINFO{}
	worldPictureInfo(config, info, listas[4667])
	if s := estadoDe(t, game, c.ID, config); info.GetData1() != 2 || len(info.GetData2List()) != 7 || len(s.Data1List) != 35 || s.Data2 != 0 || s.Data3 != 0 {
		t.Errorf("data1 %d, hitos %v, casillas %d, puntos %d y %d", info.GetData1(), info.GetData2List(), len(s.Data1List), s.Data2, s.Data3)
	}
}

// TestMotor_CampamentoDeLaIsla: el campamento de la isla de Uncharted Summer:
// edificios (tipo 97, 4850) con el reparto diario del escuadron, banco de
// trabajo (tipo 96, 4862) y regalos (tipo 99, 4851), sobre la bolsa de
// materiales (tipo 41, 4852, tipo de drop 1002).
func TestMotor_CampamentoDeLaIsla(t *testing.T) {
	const bolsa, campamento, banco, regalos, tipoDrop = 4852, 4850, 4862, 4851, 1002
	abrirActividad(t, bolsa, activityTypeVirtualBag)
	config := abrirActividad(t, campamento, activityTypeBuildingBuff2)
	abrirActividad(t, banco, activityTypeWorkbench)
	abrirActividad(t, regalos, activityTypeSculpture)
	if edificios, diario := campRulesOf(config); len(edificios) != 4 || edificios[0] != 23 || len(diario) != 2 || diario[0][2] != 100 || config.ConfigID != 27 {
		t.Fatalf("reglas del campamento: %v %v, config_id %d", edificios, diario, config.ConfigID)
	}
	if len(workbenchRecipes()) != 31 || len(sculptureGifts()) != 8 || benefitEffects()[127] != 10 {
		t.Fatalf("tablas: %d recetas, %d regalos, efecto del buff 127 %d", len(workbenchRecipes()), len(sculptureGifts()), benefitEffects()[127])
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	ctx := context.Background()
	listas := func(act, lista uint32) map[uint32]uint32 {
		todas, err := activityKeyValues(ctx, game.DB.Queries, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		out := map[uint32]uint32{}
		for _, e := range todas[act][lista] {
			out[e.GetKey()] = e.GetValue()
		}
		return out
	}
	op := func(act, cmd, a1, a2 uint32) *protobuf.SC_11203 {
		return operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(act), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(a1), Arg2: proto.Uint32(a2)})
	}
	// el reparto del dia: 100 de madera y 10 de mineral, una vez por dia
	r := op(campamento, 2, 0, 0)
	if r.GetResult() != 0 || len(r.GetAwardList()) != 2 || r.GetAwardList()[0].GetNumber() != 100 || r.GetAwardList()[1].GetNumber() != 10 {
		t.Fatalf("reparto del dia: result %d, %v", r.GetResult(), r.GetAwardList())
	}
	if b := listas(bolsa, virtualBagList); b[1] != 100 || b[3] != 10 {
		t.Fatalf("bolsa despues del reparto: %v", b)
	}
	if r := op(campamento, 2, 0, 0); r.GetResult() != 0 || len(r.GetAwardList()) != 0 {
		t.Errorf("segundo reparto del dia: result %d, %v", r.GetResult(), r.GetAwardList())
	}
	// la receta 1 pide el banco (24) en nivel 2
	if r := op(banco, 1, 1, 1); r.GetResult() == 0 {
		t.Error("hizo una receta bloqueada")
	}
	// los edificios parejos: 20 de madera cada uno
	if r := op(campamento, 1, 23, 0); r.GetResult() != 0 {
		t.Fatalf("subir el edificio 23: result %d", r.GetResult())
	}
	if r := op(campamento, 1, 23, 0); r.GetResult() == 0 {
		t.Error("subio un edificio por encima del nivel del campamento")
	}
	if r := op(campamento, 1, 1, 0); r.GetResult() == 0 {
		t.Error("subio un edificio de otra pagina")
	}
	for _, e := range []uint32{24, 25, 26} {
		if r := op(campamento, 1, e, 0); r.GetResult() != 0 {
			t.Fatalf("subir el edificio %d: result %d", e, r.GetResult())
		}
	}
	if n := listas(campamento, buildingLevelList); n[23] != 2 || n[26] != 2 || n[27] != 2 {
		t.Fatalf("niveles: %v", n)
	}
	if b := listas(bolsa, virtualBagList); b[1] != 20 {
		t.Fatalf("madera despues de cuatro mejoras: %v", b)
	}
	if r := op(campamento, 1, 23, 0); r.GetResult() == 0 {
		t.Error("subio un edificio sin la madera de calidad")
	}
	// lo que el juego lee: niveles de los cuatro y el del campamento (27)
	info := &protobuf.ACTIVITYINFO{}
	todas, _ := activityKeyValues(ctx, game.DB.Queries, c.ID)
	campInfo(config, info, todas[campamento])
	if l := info.GetDate1KeyValueList(); len(l) != 2 || len(l[1].GetValueList()) != 5 || l[1].GetValueList()[4].GetKey() != 27 || l[1].GetValueList()[4].GetValue() != 2 {
		t.Fatalf("info del campamento: %v", info)
	}
	// el banco: 4 de madera por cada madera de calidad
	r = op(banco, 1, 1, 5)
	if r.GetResult() != 0 || len(r.GetAwardList()) != 1 || r.GetAwardList()[0].GetType() != tipoDrop || r.GetAwardList()[0].GetId() != 2 || r.GetAwardList()[0].GetNumber() != 5 {
		t.Fatalf("hacer 5 de madera de calidad: result %d, %v", r.GetResult(), r.GetAwardList())
	}
	if b, hechas := listas(bolsa, virtualBagList), listas(banco, workbenchUseList); b[1] != 0 || b[2] != 5 || hechas[1] != 5 {
		t.Fatalf("bolsa %v, hechas %v", b, hechas)
	}
	if r := op(banco, 1, 1, 1); r.GetResult() == 0 {
		t.Error("hizo una receta sin materiales")
	}
	if r := op(banco, 1, 7, 1); r.GetResult() == 0 {
		t.Error("hizo una receta que pide el banco en nivel 3")
	}
	// un regalo: 10 gemas rojas, cuatro pasos, el premio al final
	if r := op(regalos, 1, 1, 1); r.GetResult() == 0 {
		t.Error("empezo un regalo sin gemas")
	}
	enTx(t, game, c.ID, func(tx *Tx) error { return tx.grantDrops(configDrops([][]uint32{{tipoDrop, 6, 10}})) })
	if r := op(regalos, 1, 1, 2); r.GetResult() == 0 {
		t.Error("salteo un paso del regalo")
	}
	for paso := uint32(1); paso <= 4; paso++ {
		r := op(regalos, 1, 1, paso)
		if r.GetResult() != 0 || (paso == 4) != (len(r.GetAwardList()) == 3) {
			t.Fatalf("regalo, paso %d: result %d, %v", paso, r.GetResult(), r.GetAwardList())
		}
	}
	if b, e := listas(bolsa, virtualBagList), listas(regalos, sculptureStateList); b[6] != 0 || e[1] != 4 {
		t.Fatalf("gemas %v, estado %v", b, e)
	}
	if r := op(regalos, 1, 1, 5); r.GetResult() == 0 {
		t.Error("paso de mas en un regalo terminado")
	}
	// al otro dia, con los cuatro edificios en nivel 2: 40 % mas
	enTx(t, game, c.ID, func(tx *Tx) error {
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		state.Data1 = uint32(time.Now().Add(-48 * time.Hour).Unix())
		return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
	})
	r = op(campamento, 2, 0, 0)
	if r.GetResult() != 0 || len(r.GetAwardList()) != 2 || r.GetAwardList()[0].GetNumber() != 140 || r.GetAwardList()[1].GetNumber() != 14 {
		t.Fatalf("reparto con los edificios en nivel 2: result %d, %v", r.GetResult(), r.GetAwardList())
	}
}

// TestMotor_Entrega1006: una misión que entrega un ítem de la bolsa de una
// actividad (sub_type 1006, tipos 6 y 16) cuenta lo que hay en la bolsa hasta
// target_num y lo descuenta al cobrar: las aguas termales de la isla (18800)
// y los materiales del Atelier de Ryza (24185) no avanzaban nunca.
func TestMotor_Entrega1006(t *testing.T) {
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, time.Now())
	ctx := context.Background()
	for _, id := range []uint32{18800, 24185} {
		config, ok := taskConfigs[id]
		if !ok {
			t.Fatalf("sin la tarea %d", id)
		}
		ryza, actividad, item, cuenta, ok := vitemTask(config)
		if !ok || cuenta == 0 {
			t.Fatalf("%d: no se lee como entrega 1006", id)
		}
		dar := func(n uint32) {
			enTx(t, game, c.ID, func(tx *Tx) error {
				if ryza {
					return tx.addAtelierItem(item, n)
				}
				return tx.addActivityItem(actividad, item, n)
			})
		}
		dar(cuenta - 1)
		if p, ok, err := clientTaskProgress(ctx, game.DB.Queries, c.ID, config, time.Now()); err != nil || !ok || p != cuenta-1 {
			t.Fatalf("%d con %d de %d: progreso %d (calculado %v, %v)", id, cuenta-1, cuenta, p, ok, err)
		}
		dar(5)
		if p, _, _ := clientTaskProgress(ctx, game.DB.Queries, c.ID, config, time.Now()); p != cuenta {
			t.Fatalf("%d con de sobra: progreso %d, quería %d", id, p, cuenta)
		}
		enTx(t, game, c.ID, func(tx *Tx) error {
			_, err := tx.spendVitemTask(config)
			return err
		})
		if p, _, _ := clientTaskProgress(ctx, game.DB.Queries, c.ID, config, time.Now()); p != 4 {
			t.Errorf("%d despues de cobrar: quedan %d, querian 4", id, p)
		}
	}
}
