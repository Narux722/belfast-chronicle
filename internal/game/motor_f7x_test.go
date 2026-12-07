package game

// Los tipos de actividad de las rotaciones que el servidor no
// atendía.

import (
	"context"
	"maps"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestMotor_Termas2_Naves: las segundas aguas termales (tipo 100) ponen naves
// en sus lugares con cmd 1 (Spring2Activity.OPERATION_SETSHIP): todos los
// lugares de config_data[2] están desde el inicio; una nave en un solo lugar y
// solo naves propias.
func TestMotor_Termas2_Naves(t *testing.T) {
	config := abrirActividad(t, 5787, activityTypeHotspring2)
	lugares := hotSpring2Places(config)
	if lugares == 0 {
		t.Fatalf("5787 sin lugares en config_data[2]: %s", config.ConfigData)
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	var a, b *protobuf.SHIPINFO
	enTx(t, game, c.ID, func(tx *Tx) (err error) {
		if a, err = tx.AddShip(101031); err != nil {
			return err
		}
		b, err = tx.AddShip(101041)
		return err
	})
	poner := func(pares ...[2]uint32) uint32 {
		req := &protobuf.CS_11202{ActivityId: proto.Uint32(5787), Cmd: proto.Uint32(1)}
		for _, p := range pares {
			req.Kvargs1 = append(req.Kvargs1, &protobuf.KVDATA{Key: proto.Uint32(p[0]), Value: proto.Uint32(p[1])})
		}
		return operar(t, game, c.ID, req).GetResult()
	}
	if r := poner([2]uint32{1, a.GetId()}, [2]uint32{lugares, b.GetId()}); r != 0 {
		t.Fatalf("poner dos naves (lugares 1 y %d): result %d", lugares, r)
	}
	if s := estadoDe(t, game, c.ID, config); len(s.Data1List) != int(lugares) || s.Data1List[0] != a.GetId() || s.Data1List[lugares-1] != b.GetId() {
		t.Errorf("data1_list %v", s.Data1List)
	}
	if r := poner([2]uint32{2, a.GetId()}); r == 0 {
		t.Error("puso la misma nave en dos lugares")
	}
	if r := poner([2]uint32{lugares + 1, b.GetId()}); r == 0 {
		t.Error("usó un lugar que la pileta no tiene")
	}
	if r := poner([2]uint32{2, 999999}); r == 0 {
		t.Error("puso una nave que no es del comandante")
	}
	if r := poner([2]uint32{1, 0}); r != 0 {
		t.Errorf("sacar una nave: result %d", r)
	}
	if r := operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5787), Cmd: proto.Uint32(2)}).GetResult(); r == 0 {
		t.Error("aceptó un cmd que el cliente no manda")
	}
}

// TestMotor_SobresRojos: los sobres rojos (tipo 64). Un ítem virtual tipo 11
// suma sobres a data1; abrir uno (cmd 1) da, en los 15 especiales, gemas (8 a
// 48, 300 en total) y oro (888 en total) [wiki EN]; a los 15 abiertos, la skin
// del año (2000 de oro si ya la tiene); después, sobres comunes con un objeto.
func TestMotor_SobresRojos(t *testing.T) {
	config := abrirActividad(t, 5779, activityTypeRedPackets)
	if redPacketItems()[60026] != 5779 {
		t.Fatalf("60026: link %d, el cliente dice 5779 (virtual_type 11)", redPacketItems()[60026])
	}
	var gemas, oro uint32
	for i := range redPacketGems {
		gemas += redPacketGems[i]
		oro += redPacketCoins[i]
		if redPacketGems[i] < 8 || redPacketGems[i] > 48 {
			t.Errorf("sobre especial %d: %d gemas, la wiki dice de 8 a 48", i+1, redPacketGems[i])
		}
	}
	if gemas != 300 || oro != 888 {
		t.Fatalf("los 15 especiales suman %d gemas y %d de oro; la wiki dice 300 y 888", gemas, oro)
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	abrir := func() *protobuf.SC_11203 {
		return operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5779), Cmd: proto.Uint32(1)})
	}
	if r := abrir().GetResult(); r == 0 {
		t.Error("abrió un sobre sin tener ninguno")
	}
	enTx(t, game, c.ID, func(tx *Tx) error { return tx.grantDrops(configDrops([][]uint32{{dropTypeVItem, 60026, 17}})) })
	if s := estadoDe(t, game, c.ID, config); s.Data1 != 17 || s.Data2 != 15 || s.Data3 != 15 || len(s.Data1List) != 2 || s.Data1List[0] != 25 {
		t.Fatalf("tras recibir 17 sobres: data1 %d data2 %d data3 %d data1_list %v", s.Data1, s.Data2, s.Data3, s.Data1List)
	}
	cantidad := func(reply *protobuf.SC_11203, tipo, id uint32) uint32 {
		for _, d := range reply.GetAwardList() {
			if d.GetType() == tipo && d.GetId() == id {
				return d.GetNumber()
			}
		}
		return 0
	}
	primero := abrir()
	if primero.GetResult() != 0 || cantidad(primero, dropTypeResource, ResourceFreeGem) != redPacketGems[0] || cantidad(primero, dropTypeResource, ResourceGold) != redPacketCoins[0] {
		t.Fatalf("primer sobre especial: result %d, premios %v", primero.GetResult(), primero.GetAwardList())
	}
	var ultimo *protobuf.SC_11203
	for i := 2; i <= 15; i++ {
		if ultimo = abrir(); ultimo.GetResult() != 0 {
			t.Fatalf("sobre %d: result %d", i, ultimo.GetResult())
		}
	}
	if cantidad(ultimo, dropTypeSkin, 501021) != 1 {
		t.Errorf("a los 15 abiertos no vino la skin 501021: %v", ultimo.GetAwardList())
	}
	if s := estadoDe(t, game, c.ID, config); s.Data1 != 2 || s.Data2 != 0 || s.Data1List[1] != 15 {
		t.Errorf("tras 15: data1 %d data2 %d abiertos %d", s.Data1, s.Data2, s.Data1List[1])
	}
	comun := abrir()
	if comun.GetResult() != 0 || cantidad(comun, dropTypeResource, ResourceFreeGem) != 0 {
		t.Errorf("sobre común: result %d, premios %v", comun.GetResult(), comun.GetAwardList())
	}
	objeto := false
	for _, d := range comun.GetAwardList() {
		objeto = objeto || d.GetType() == dropTypeItem
	}
	if !objeto {
		t.Errorf("el sobre común no trajo un objeto: %v", comun.GetAwardList())
	}
}

// TestMotor_EventosDeUnaBatalla: los eventos de un mapa (tipo 112, 5265). Los
// principales van en cadena (pre_event) y quedan en data1_list; los pedidos
// del día se piden con cmd 2 (number) y al hacer uno sale de los pendientes.
func TestMotor_EventosDeUnaBatalla(t *testing.T) {
	config := abrirActividad(t, 5265, activityTypeSingleEvent)
	principales, diarios := singleEventIDs(config, singleEventMain), singleEventIDs(config, singleEventDaily)
	if len(principales) != 26 || len(diarios) != 14 {
		t.Fatalf("5265: %d principales y %d pedidos; el cliente dice 26 y 14", len(principales), len(diarios))
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	hacer := func(evento uint32) uint32 {
		return operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5265), Cmd: proto.Uint32(1), Arg1: proto.Uint32(evento)}).GetResult()
	}
	if r := hacer(1002); r == 0 {
		t.Error("hizo 1002 sin haber hecho 1001 (su pre_event)")
	}
	if r := hacer(1001); r != 0 {
		t.Fatalf("1001: result %d", r)
	}
	if r := hacer(1001); r == 0 {
		t.Error("hizo 1001 dos veces")
	}
	if r := hacer(1002); r != 0 {
		t.Fatalf("1002 después de 1001: result %d", r)
	}
	if s := estadoDe(t, game, c.ID, config); len(s.Data1List) != 2 {
		t.Errorf("principales hechos: %v", s.Data1List)
	}
	if r := hacer(diarios[0]); r == 0 {
		t.Error("hizo un pedido sin haber pedido los del día")
	}
	dia := operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5265), Cmd: proto.Uint32(2)})
	if dia.GetResult() != 0 || len(dia.GetNumber()) == 0 {
		t.Fatalf("pedidos del día: result %d, %v", dia.GetResult(), dia.GetNumber())
	}
	otra := operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5265), Cmd: proto.Uint32(2)})
	if len(otra.GetNumber()) != len(dia.GetNumber()) {
		t.Errorf("volver a pedir cambió los pedidos del día: %v y %v", dia.GetNumber(), otra.GetNumber())
	}
	pedido := dia.GetNumber()[0]
	if r := hacer(pedido); r != 0 {
		t.Fatalf("pedido %d: result %d", pedido, r)
	}
	if r := hacer(pedido); r == 0 {
		t.Error("hizo dos veces el mismo pedido del día")
	}
	// las misiones 418 ("Finish 9 daily requests", la historia entera) cuentan
	// cada evento hecho: 1001, 1002 y el pedido
	contadores, err := listTaskCounters(context.Background(), game.DB.Queries, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if n := contadores[taskCounterKey{taskSubSingleEvent, 0}]; n != 3 {
		t.Errorf("eventos hechos contados para la 418: %d, quería 3", n)
	}
	if n := contadores[taskCounterKey{taskSubSingleEvent, pedido}]; n != 1 {
		t.Errorf("el pedido %d contado %d veces", pedido, n)
	}
}

// TestMotor_Loteria: los pools de premios (tipo 22, 5264). Sacar (cmd 1, arg1
// cuántos, arg2 el pool) cobra el costo del pool, da premios que quedan (sin
// pasarse de las unidades de item_list), los anota por pool y los devuelve en
// number; cmd 2 guarda el pool elegido y cmd 3 la lista de la terminal.
func TestMotor_Loteria(t *testing.T) {
	config := abrirActividad(t, 5264, activityTypeLottery)
	pools := lotteryPoolIDs(config)
	if len(pools) != 3 {
		t.Fatalf("5264: pools %v", pools)
	}
	pool := lotteryPools()[pools[0]]
	total := uint32(0)
	for _, e := range pool.ItemList {
		total += e[1]
	}
	if total == 0 || pool.ResourceNum == 0 {
		t.Fatalf("pool %d: %+v", pools[0], pool)
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	sacar := func(n uint32) *protobuf.SC_11203 {
		return operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5264), Cmd: proto.Uint32(1), Arg1: proto.Uint32(n), Arg2: proto.Uint32(pools[0])})
	}
	if r := sacar(1).GetResult(); r == 0 {
		t.Error("sacó sin la moneda del pool")
	}
	enTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops(configDrops([][]uint32{{pool.ResourceCategory, pool.ResourceType, pool.ResourceNum * (total + 5)}}))
	})
	diez := sacar(10)
	if diez.GetResult() != 0 || len(diez.GetNumber()) != 10 || len(diez.GetAwardList()) == 0 {
		t.Fatalf("sacar 10: result %d, %d premios, %d drops", diez.GetResult(), len(diez.GetNumber()), len(diez.GetAwardList()))
	}
	if r := sacar(total).GetResult(); r == 0 {
		t.Error("sacó más premios de los que quedaban")
	}
	if r := sacar(total - 10).GetResult(); r != 0 {
		t.Fatalf("vaciar el pool: result %d", r)
	}
	if r := sacar(1).GetResult(); r == 0 {
		t.Error("sacó de un pool vacío")
	}
	listas, err := activityKeyValues(context.Background(), game.DB.Queries, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	sacados := uint32(0)
	for _, e := range listas[5264][pools[0]] {
		sacados += e.GetValue()
	}
	if sacados != total {
		t.Errorf("anotados %d premios, el pool tiene %d", sacados, total)
	}
	if r := operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5264), Cmd: proto.Uint32(2), Arg1: proto.Uint32(pools[1])}).GetResult(); r != 0 {
		t.Errorf("elegir pool: result %d", r)
	}
	if s := estadoDe(t, game, c.ID, config); s.Data1 != pools[1] {
		t.Errorf("data1 %d, se esperaba %d", s.Data1, pools[1])
	}
}

// TestMotor_Crucero: el crucero (tipo 114, 5335) de punta a punta. Cada paso
// se cumple con lo que el juego manda (cmd 1: la sala de la historia, salas a
// explorar, las pistas de cada sala en orden) y data1 avanza hasta pasar el
// ultimo; los premios de los grupos (cmd 2, 3 y 4) salen con el grupo completo
// y una sola vez.
func TestMotor_Crucero(t *testing.T) {
	config := abrirActividad(t, 5335, activityTypeLiner)
	plan := linerPlanOf(config)
	if len(plan.steps) == 0 || len(plan.timeGroups) == 0 || len(plan.roomGroups) == 0 || len(plan.eventGroups) == 0 {
		t.Fatalf("5335: plan %+v", plan)
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	op := func(cmd, a1, a2 uint32) *protobuf.SC_11203 {
		return operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5335), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(a1), Arg2: proto.Uint32(a2)})
	}
	if r := op(2, 1, 0).GetResult(); r == 0 {
		t.Error("dio el premio del primer dia sin hacer sus pasos")
	}
	var salas []uint32
	for _, grupo := range plan.roomGroups {
		salas = append(salas, linerRoomGroups()[grupo].IDs...)
	}
	exploradas := 0
	for i, paso := range plan.steps {
		if s := estadoDe(t, game, c.ID, config); max(s.Data1, 1) != uint32(i+1) {
			t.Fatalf("paso %d (tiempo %d, tipo %d): data1 %d", i+1, paso.ID, paso.Type, s.Data1)
		}
		switch paso.Type {
		case linerStepTarget, linerStepStory:
			if r := op(1, paso.room()+1000, 0).GetResult(); r == 0 {
				t.Fatalf("paso %d: acepto otra sala", i+1)
			}
			if r := op(1, paso.room(), 0).GetResult(); r != 0 {
				t.Fatalf("paso %d (sala %d): result %d", i+1, paso.room(), r)
			}
		case linerStepExplore:
			for n := 0; n < paso.explores(); n++ {
				if exploradas >= len(salas) {
					t.Fatalf("paso %d: pide mas salas de las que hay (%d)", i+1, len(salas))
				}
				if r := op(1, salas[exploradas], 0).GetResult(); r != 0 {
					t.Fatalf("paso %d: explorar la sala %d: result %d", i+1, salas[exploradas], r)
				}
				exploradas++
			}
		case linerStepEvent:
			for _, sala := range paso.rooms() {
				if !sala.clue {
					if r := op(1, sala.room, 0).GetResult(); r != 0 {
						t.Fatalf("paso %d: historia de la sala %d: result %d", i+1, sala.room, r)
					}
					continue
				}
				for _, pista := range sala.clues {
					if r := op(1, sala.room, pista).GetResult(); r != 0 {
						t.Fatalf("paso %d: pista %d de la sala %d: result %d", i+1, pista, sala.room, r)
					}
				}
			}
		default:
			t.Fatalf("paso %d: tipo %d que el cliente no tiene", i+1, paso.Type)
		}
	}
	if s := estadoDe(t, game, c.ID, config); int(s.Data1) != len(plan.steps)+1 {
		t.Fatalf("al terminar: data1 %d, pasos %d", s.Data1, len(plan.steps))
	}
	if r := op(1, plan.steps[0].room(), 0).GetResult(); r == 0 {
		t.Error("siguio despues del ultimo paso")
	}
	for lugar := range plan.timeGroups {
		premio := op(2, uint32(lugar+1), 0)
		if premio.GetResult() != 0 || len(premio.GetAwardList()) != 1 {
			t.Errorf("premio del dia %d: result %d, %v", lugar+1, premio.GetResult(), premio.GetAwardList())
		}
		if r := op(2, uint32(lugar+1), 0).GetResult(); r == 0 {
			t.Errorf("premio del dia %d dos veces", lugar+1)
		}
	}
	for lugar, grupo := range plan.roomGroups {
		completo := true
		for _, sala := range linerRoomGroups()[grupo].IDs {
			completo = completo && slices.Contains(salas[:exploradas], sala)
		}
		if r := op(3, uint32(lugar+1), 0).GetResult(); (r == 0) != completo {
			t.Errorf("premio de las salas %d: result %d con el grupo completo=%v", lugar+1, r, completo)
		}
	}
	for lugar := range plan.eventGroups {
		if r := op(4, uint32(lugar+1), 2).GetResult(); r != 0 {
			t.Errorf("premio del caso %d: result %d", lugar+1, r)
		}
	}
	// lo que el juego vuelve a leer al entrar
	listas, err := activityKeyValues(context.Background(), game.DB.Queries, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	info := &protobuf.ACTIVITYINFO{Data1: proto.Uint32(estadoDe(t, game, c.ID, config).Data1)}
	linerInfo(config, info, listas[5335])
	if len(info.GetData1List()) != len(plan.timeGroups) || slices.Contains(info.GetData1List(), 0) {
		t.Errorf("data1_list %v", info.GetData1List())
	}
	if len(info.GetData3List()) != len(plan.eventGroups) || info.GetData3List()[0] != 2 {
		t.Errorf("data3_list %v (la conclusion elegida)", info.GetData3List())
	}
	if len(info.GetData4List()) != exploradas || len(info.GetDate1KeyValueList()) != 0 {
		t.Errorf("data4_list %d salas (exploradas %d), eventos del paso %d", len(info.GetData4List()), exploradas, len(info.GetDate1KeyValueList()))
	}
	t.Logf("crucero: %d pasos, %d salas exploradas de %d, %d grupos de dias, %d de salas, %d casos", len(plan.steps), exploradas, len(salas), len(plan.timeGroups), len(plan.roomGroups), len(plan.eventGroups))
}

// TestMotor_Villa: la villa de vacaciones (tipo 125, 5951) con sus tareas
// (5952) y su tienda (5967). La bolsa empieza con los materiales del primer
// arreglo; reconstruir un area (tarea 1007) los consume y avisa la bolsa; las
// flotas del muelle cuestan Logistics, dan sus materiales y se repiten; los
// sitios anotados cuentan para las tareas de registros; al final los
// materiales que sobran se canjean por monedas y la tienda cobra en monedas.
func TestMotor_Villa(t *testing.T) {
	const villa, tareas, tienda = 5951, 5952, 5967
	config := abrirActividad(t, villa, activityTypeHolidayVilla)
	abrirTareas(t, tareas)
	abrirActividad(t, tienda, activityTypeEventShop)
	reglas := villaRulesOf(config)
	if reglas.lastTask != 23725 || len(reglas.materials) != 4 || reglas.coin != 66005 || len(reglas.first) != 4 {
		t.Fatalf("reglas de la villa: %+v", reglas)
	}
	for _, item := range append(slices.Clone(reglas.materials), reglas.coin, 66006) {
		if villaItems()[item] != villa {
			t.Errorf("el item %d no es de la villa", item)
		}
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	bolsa := func() map[uint32]uint32 {
		listas, err := activityKeyValues(context.Background(), game.DB.Queries, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		out := map[uint32]uint32{}
		for _, e := range listas[villa][virtualBagList] {
			out[e.GetKey()] = e.GetValue()
		}
		return out
	}
	op := func(cmd, a1 uint32) *protobuf.SC_11203 {
		return operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(villa), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(a1)})
	}
	cobrar := func(tarea uint32) (*protobuf.SC_20206, []enviado) {
		cliente := clienteFalso(c.ID)
		if err := game.handleSubmitActivityTasks(cliente, &protobuf.CS_20205{ActId: proto.Uint32(tareas), TaskIds: []uint32{tarea}}); err != nil {
			t.Fatal(err)
		}
		return primero[*protobuf.SC_20206](t, cliente, 20206), enviados(t, cliente)
	}
	// la primera vez: los materiales del primer arreglo
	if r := op(2, 1).GetResult(); r != 0 {
		t.Fatalf("anotar el sitio 1: result %d", r)
	}
	if b := bolsa(); b[66001] != 100 || b[66002] != 100 || b[66003] != 0 {
		t.Fatalf("bolsa al empezar: %v", b)
	}
	// el cliente lo manda dos veces por área: la segunda se contesta 0 sin
	// anotarlo de nuevo (auditoría estática A, M1)
	if r := op(2, 1).GetResult(); r != 0 {
		t.Errorf("la segunda vez del sitio 1: result %d", r)
	}
	if s := estadoDe(t, game, c.ID, activityConfigs[villa]); len(slices.DeleteFunc(slices.Clone(s.Data1List), func(x uint32) bool { return x != 1 })) != 1 {
		t.Errorf("el sitio 1 quedó anotado dos veces: %v", s.Data1List)
	}
	// reconstruir: 23721 pide 100 de madera y 100 de piedra; 23722, 200 y 200
	if r, _ := cobrar(23722); r.GetResult() == 0 {
		t.Error("reconstruyo sin materiales")
	}
	r, avisos := cobrar(23721)
	if r.GetResult() != 0 {
		t.Fatalf("reconstruir la primera area: result %d", r.GetResult())
	}
	if b := bolsa(); b[66001] != 0 || b[66002] != 0 {
		t.Errorf("bolsa despues de reconstruir: %v", b)
	}
	conBolsa := false
	for _, m := range avisos {
		if push, ok := m.Msg.(*protobuf.SC_11201); ok && push.GetActivityInfo().GetId() == villa {
			conBolsa = true
		}
	}
	if !conBolsa {
		t.Error("no aviso la bolsa despues de reconstruir (SC_11201)")
	}
	if r, _ := cobrar(23721); r.GetResult() == 0 {
		t.Error("reconstruyo dos veces la misma area")
	}
	// el muelle: la flota chica cuesta 1 Logistics y da 200 de madera y 200 de piedra, las veces que se pida
	enTx(t, game, c.ID, func(tx *Tx) error { return tx.grantDrops(configDrops([][]uint32{{dropTypeVItem, 66006, 3}})) })
	if b := bolsa(); b[66006] != 3 {
		t.Fatalf("Logistics en la bolsa: %v", b)
	}
	for vez := 1; vez <= 2; vez++ {
		r, avisos := cobrar(23727)
		if r.GetResult() != 0 || len(r.GetAwardList()) != 2 {
			t.Fatalf("flota chica, vez %d: result %d, %v", vez, r.GetResult(), r.GetAwardList())
		}
		otraVez := false
		for _, m := range avisos {
			if push, ok := m.Msg.(*protobuf.SC_20203); ok && len(push.GetInfo()) == 1 && push.GetInfo()[0].GetTasks()[0].GetId() == 23727 {
				otraVez = true
			}
		}
		if !otraVez {
			t.Errorf("vez %d: la tarea de la flota no volvio (SC_20203)", vez)
		}
	}
	if b := bolsa(); b[66006] != 1 || b[66001] != 400 || b[66002] != 400 {
		t.Errorf("bolsa despues de dos flotas: %v", b)
	}
	// los registros del libro: 23768 pide los sitios 41, 42 y 43
	for _, sitio := range []uint32{41, 42, 43} {
		if r := op(2, sitio).GetResult(); r != 0 {
			t.Fatalf("anotar el sitio %d: result %d", sitio, r)
		}
	}
	listas, err := game.activityTaskLists(context.Background(), game.DB.Queries, c.ID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	registros := uint32(0)
	for _, a := range listas {
		for _, tarea := range a.tasks {
			if a.id == tareas && tarea.taskID == 23768 {
				registros = tarea.progress
			}
		}
	}
	if registros != 3 {
		t.Errorf("registros de 23768: %d de 3", registros)
	}
	// el canje del final: solo con la ultima area reconstruida, una vez
	if r := op(1, 0).GetResult(); r == 0 {
		t.Error("canjeo antes de reconstruir la ultima area")
	}
	enTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops(configDrops([][]uint32{{1005, 66001, 1000}, {1005, 66003, 1600}, {1005, 66004, 2500}}))
	})
	if r, _ := cobrar(reglas.lastTask); r.GetResult() != 0 {
		t.Fatalf("reconstruir la ultima area: result %d (bolsa %v)", r.GetResult(), bolsa())
	}
	antes := bolsa()
	sobran := antes[66001] + antes[66002] + antes[66003] + antes[66004]
	canje := op(1, 0)
	if canje.GetResult() != 0 || len(canje.GetNumber()) != 1 || canje.GetNumber()[0] != sobran*reglas.rate {
		t.Fatalf("canje: result %d, number %v, sobraban %d", canje.GetResult(), canje.GetNumber(), sobran)
	}
	if b := bolsa(); b[66001]+b[66002]+b[66003]+b[66004] != 0 || b[66005] != antes[66005]+sobran*reglas.rate {
		t.Errorf("bolsa despues del canje: %v", b)
	}
	if s := estadoDe(t, game, c.ID, config); s.Data1 != 1 || len(s.Data1List) != 4 {
		t.Errorf("data1 %d, sitios %v", s.Data1, s.Data1List)
	}
	if r := op(1, 0).GetResult(); r == 0 {
		t.Error("canjeo dos veces")
	}
	// la tienda cobra en monedas de la villa (3053: 15 monedas)
	monedas := bolsa()[66005]
	compra := operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(tienda), Cmd: proto.Uint32(1), Arg1: proto.Uint32(3053), Arg2: proto.Uint32(2)})
	if compra.GetResult() != 0 || bolsa()[66005] != monedas-30 {
		t.Errorf("compra en la tienda: result %d, monedas %d -> %d", compra.GetResult(), monedas, bolsa()[66005])
	}
}

// TestMotor_DelegacionCartas: la delegacion de San Valentin de 2026 (tipo
// 133, 50400). cmd 1 elige el personaje (data1, hasta config_data[3] veces);
// el item con limite (config_data[1]) da experiencia a su medalla hasta
// config_data[2] por dia desde el comienzo, los otros sin ese limite, y nunca
// mas que el tope de la medalla.
func TestMotor_DelegacionCartas(t *testing.T) {
	const pagina = 50400
	config := abrirDesde(t, pagina, activityTypeLoveLetterUp, 2)
	reglas := loveLetterUpRulesOf(config)
	if reglas.limited != 120001 || reglas.perDay == 0 || reglas.changes == 0 {
		t.Fatalf("reglas %+v", reglas)
	}
	var libre uint32
	for item, act := range loveLetterExpItems() {
		if act == pagina && item != reglas.limited {
			libre = item
		}
	}
	if loveLetterExpItems()[reglas.limited] != pagina || libre == 0 {
		t.Fatalf("items de experiencia: %v", loveLetterExpItems())
	}
	var grupos []uint32
	for grupo, personaje := range loverCharacters {
		if personaje.ExpUp > 0 && personaje.ExpUpperLimit > 3*reglas.perDay {
			grupos = append(grupos, grupo)
		}
	}
	slices.Sort(grupos)
	if len(grupos) < 2 {
		t.Fatalf("personajes con medalla: %d", len(grupos))
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	elegir := func(grupo uint32) uint32 {
		return operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(pagina), Cmd: proto.Uint32(1), Arg1: proto.Uint32(grupo)}).GetResult()
	}
	dar := func(item, n uint32) {
		enTx(t, game, c.ID, func(tx *Tx) error { return tx.grantDrops(configDrops([][]uint32{{dropTypeVItem, item, n}})) })
	}
	exp := func(grupo uint32) uint32 {
		medallas, err := game.DB.ListLoveLetterMedals(context.Background(), c.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range medallas {
			if m.GroupID == grupo {
				return m.Exp
			}
		}
		return 0
	}
	if r := elegir(999999999); r == 0 {
		t.Error("eligio un personaje sin medalla")
	}
	if r := elegir(grupos[0]); r != 0 {
		t.Fatalf("elegir: result %d", r)
	}
	if r := elegir(grupos[0]); r == 0 {
		t.Error("eligio el mismo personaje otra vez")
	}
	// el item con limite: en el segundo dia cuentan hasta 2 x perDay
	dar(reglas.limited, 3*reglas.perDay)
	if e := exp(grupos[0]); e != 2*reglas.perDay {
		t.Errorf("experiencia con el item limitado: %d, se esperaba %d", e, 2*reglas.perDay)
	}
	if s := estadoDe(t, game, c.ID, config); s.Data1 != grupos[0] || s.Data2 != 2*reglas.perDay || s.Data3 != 1 {
		t.Errorf("estado %+v", s)
	}
	dar(reglas.limited, 10)
	if e := exp(grupos[0]); e != 2*reglas.perDay {
		t.Errorf("el item limitado siguio contando: %d", e)
	}
	// el otro item no tiene ese limite, pero si el tope de la medalla
	dar(libre, 50)
	if e := exp(grupos[0]); e != 2*reglas.perDay+50 {
		t.Errorf("experiencia con el item sin limite: %d", e)
	}
	dar(libre, loverCharacters[grupos[0]].ExpUpperLimit)
	if e := exp(grupos[0]); e != loverCharacters[grupos[0]].ExpUpperLimit {
		t.Errorf("paso el tope de la medalla: %d de %d", e, loverCharacters[grupos[0]].ExpUpperLimit)
	}
	// al cambiar de personaje la experiencia va al nuevo
	if r := elegir(grupos[1]); r != 0 {
		t.Fatalf("cambiar de personaje: result %d", r)
	}
	dar(libre, 7)
	if e := exp(grupos[1]); e != 7 {
		t.Errorf("experiencia del segundo personaje: %d", e)
	}
	// los cambios tienen tope
	enTx(t, game, c.ID, func(tx *Tx) error {
		estado, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		estado.Data3 = reglas.changes
		return tx.SaveActivity(tx.ctx, db.SaveActivityParams(estado))
	})
	if r := elegir(grupos[0]); r == 0 {
		t.Error("cambio de personaje mas veces que el tope")
	}
}

// TestMotor_RompecabezasDeCartas: la pagina del rompecabezas de cartas (tipo
// 102, 4887). cmd 1 anota una etapa ganada (el combate es del cliente); cmd 2
// da el premio con todas las etapas, una vez: el equipo que nombra la pagina.
func TestMotor_RompecabezasDeCartas(t *testing.T) {
	config := abrirActividad(t, 4887, activityTypeCardPuzzle)
	reglas := cardPuzzleRulesOf(config)
	if len(reglas.stages) != 5 || len(reglas.prizes) != 1 || len(cardPuzzleDrops[reglas.prizes[0][1]]) != 1 {
		t.Fatalf("reglas %+v", reglas)
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	op := func(cmd, a1 uint32) *protobuf.SC_11203 {
		return operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(4887), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(a1)})
	}
	if r := op(1, 999).GetResult(); r == 0 {
		t.Error("anoto una etapa que no es de la pagina")
	}
	todas := reglas.prizes[0][0]
	if r := op(2, todas).GetResult(); r == 0 {
		t.Error("dio el premio sin etapas")
	}
	for _, etapa := range reglas.stages {
		if r := op(1, etapa).GetResult(); r != 0 {
			t.Fatalf("etapa %d: result %d", etapa, r)
		}
	}
	if r := op(1, reglas.stages[0]).GetResult(); r != 0 {
		t.Errorf("repetir una etapa ganada: result %d", r)
	}
	listas, err := activityKeyValues(context.Background(), game.DB.Queries, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	info := &protobuf.ACTIVITYINFO{}
	cardPuzzleInfo(info, listas[4887])
	if !slices.Equal(info.GetData2List(), reglas.stages) {
		t.Errorf("data2_list %v, etapas %v", info.GetData2List(), reglas.stages)
	}
	premio := op(2, todas)
	if premio.GetResult() != 0 || len(premio.GetAwardList()) != 1 || premio.GetAwardList()[0].GetType() != dropTypeEquip || premio.GetAwardList()[0].GetId() != 3980 {
		t.Fatalf("premio: result %d, %v", premio.GetResult(), premio.GetAwardList())
	}
	if s := estadoDe(t, game, c.ID, config); !slices.Equal([]uint32(s.Data1List), []uint32{todas}) {
		t.Errorf("data1_list %v", s.Data1List)
	}
	if r := op(2, todas).GetResult(); r == 0 {
		t.Error("dio el premio dos veces")
	}
	equipos, err := gamedata.Table[struct {
		Name string `json:"name"`
	}]("equip_data_statistics")
	if err != nil || equipos[3980].Name != "Anti-EM Commands" {
		t.Errorf("equipo 3980: %q (%v)", equipos[3980].Name, err)
	}
}

// TestMotor_FirmaConManual: la firma que el jugador hace a mano (tipo 109,
// 5082). cmd 1 firma el dia (una vez por dia); cmd 2 da, en orden, el premio
// de cada dia firmado que falta cobrar (activity_event_sign).
func TestMotor_FirmaConManual(t *testing.T) {
	config := abrirDesde(t, 5082, activityTypeManualSign, 1)
	dias := manualSignDrops()[5082]
	if len(dias) != 3 || dias[0] == nil {
		t.Fatalf("premios de 5082: %v", dias)
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	op := func(cmd uint32) *protobuf.SC_11203 {
		return operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5082), Cmd: proto.Uint32(cmd)})
	}
	if r := op(2).GetResult(); r == 0 {
		t.Error("dio un premio sin firmar")
	}
	if r := op(1).GetResult(); r != 0 {
		t.Fatalf("firmar: result %d", r)
	}
	if r := op(1).GetResult(); r == 0 {
		t.Error("firmo dos veces el mismo dia")
	}
	premio := op(2)
	if premio.GetResult() != 0 || len(premio.GetAwardList()) != 1 || premio.GetAwardList()[0].GetId() != dias[0][1] || premio.GetAwardList()[0].GetNumber() != dias[0][2] {
		t.Fatalf("premio del primer dia: result %d, %v", premio.GetResult(), premio.GetAwardList())
	}
	if r := op(2).GetResult(); r == 0 {
		t.Error("dio dos veces el premio del primer dia")
	}
	// dos dias mas firmados (el tercero y el quinto desde el comienzo): los premios 2 y 3
	enTx(t, game, c.ID, func(tx *Tx) error {
		estado, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		estado.Data1, estado.Data1List = 3, append(estado.Data1List, 3, 5)
		return tx.SaveActivity(tx.ctx, db.SaveActivityParams(estado))
	})
	premio = op(2)
	if premio.GetResult() != 0 || len(premio.GetAwardList()) != 2 {
		t.Fatalf("premios de los dias 2 y 3: result %d, %v", premio.GetResult(), premio.GetAwardList())
	}
	listas, err := activityKeyValues(context.Background(), game.DB.Queries, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	info := &protobuf.ACTIVITYINFO{}
	manualSignInfo(info, listas[5082])
	if s := estadoDe(t, game, c.ID, config); s.Data2 != 3 || !slices.Equal(info.GetData2List(), []uint32{1, 2, 3}) {
		t.Errorf("data2 %d, data2_list %v", s.Data2, info.GetData2List())
	}
	if r := op(2).GetResult(); r == 0 {
		t.Error("dio mas premios que dias tiene la firma")
	}
}

// TestMotor_BonoDeEtapaDiaria: con la pagina de bono abierta (tipo 126,
// 50030), ganar la etapa diaria que nombra suma su drop a los premios; sin
// ella, o en otra etapa, no.
func TestMotor_BonoDeEtapaDiaria(t *testing.T) {
	ahora := time.Now()
	if d := dailyStageBonus(201, nil, ahora); len(d) != 0 {
		t.Fatalf("bono con la pagina cerrada: %v", d)
	}
	abrirActividad(t, 50030, activityTypeDailyStageBonus)
	d := dailyStageBonus(201, nil, ahora)
	if len(d) != 1 || d[0].GetType() != dropTypeItem || d[0].GetId() != 54016 || d[0].GetNumber() != 5 {
		t.Fatalf("bono de la etapa 201: %v", d)
	}
	if d := dailyStageBonus(501, nil, ahora); len(d) != 0 {
		t.Errorf("bono en una etapa que la pagina no nombra: %v", d)
	}
	otros := dailyStageBonus(601, configDrops([][]uint32{{dropTypeItem, 15008, 10}}), ahora)
	if len(otros) != 1 || otros[0].GetNumber() != 60 {
		t.Errorf("el bono no se sumo al mismo item: %v", otros)
	}
}

// TestMotor_Zuma: las rondas del Zuma del Youkai Resort (tipo 105, 4990).
// Historia: la siguiente, una por dia desde el comienzo; exclusivas: con su
// item en la bolsa; sin fin: con la historia hecha y un record nuevo, da los
// escalones que pasa; la invitacion, con la historia hecha y una vez. Lo que
// da cada ronda lo dice el punto de extension: aca lo pone la prueba.
func TestMotor_Zuma(t *testing.T) {
	oficial(t)
	conVariable(t, &zumaDropsExt, func(id uint32) [][]uint32 { return [][]uint32{{dropTypeResource, 369, 10 + id%7}} })
	config := abrirDesde(t, 4990, activityTypeZuma, 3)
	reglas := zumaRulesOf(config)
	if len(reglas.story) != 7 || len(reglas.exclusiveItems) != 3 || len(reglas.scores) != 8 || reglas.invitation == 0 {
		t.Fatalf("reglas %+v", reglas)
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	ronda := func(tipo, n uint32) *protobuf.SC_11203 {
		return operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(4990), Cmd: proto.Uint32(1), Arg1: proto.Uint32(tipo), Arg2: proto.Uint32(n)})
	}
	pt := func(r *protobuf.SC_11203) uint32 {
		for _, d := range r.GetAwardList() {
			if d.GetType() == dropTypeResource && d.GetId() == 369 {
				return d.GetNumber()
			}
		}
		return 0
	}
	if r := ronda(zumaRoundStory, 2).GetResult(); r == 0 {
		t.Error("jugo la segunda ronda antes que la primera")
	}
	for n := uint32(1); n <= 3; n++ {
		r := ronda(zumaRoundStory, n)
		if r.GetResult() != 0 || pt(r) == 0 {
			t.Fatalf("ronda de historia %d: result %d, %v", n, r.GetResult(), r.GetAwardList())
		}
	}
	if r := ronda(zumaRoundStory, 4).GetResult(); r == 0 {
		t.Error("jugo la cuarta ronda el tercer dia")
	}
	if r := ronda(zumaRoundEndless, 5000).GetResult(); r == 0 {
		t.Error("anoto un record sin terminar la historia")
	}
	if r := operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(4990), Cmd: proto.Uint32(2)}).GetResult(); r == 0 {
		t.Error("dio la invitacion sin terminar la historia")
	}
	// exclusivas: con su item
	if r := ronda(zumaRoundExclusive, 1).GetResult(); r == 0 {
		t.Error("jugo una ronda exclusiva sin su item")
	}
	enTx(t, game, c.ID, func(tx *Tx) error { return tx.AddItem(reglas.exclusiveItems[0], 1) })
	if r := ronda(zumaRoundExclusive, 1); r.GetResult() != 0 || pt(r) == 0 {
		t.Fatalf("ronda exclusiva: result %d, %v", r.GetResult(), r.GetAwardList())
	}
	if r := ronda(zumaRoundExclusive, 1); r.GetResult() != 0 || len(r.GetAwardList()) != 0 {
		t.Errorf("repetir la exclusiva: result %d, premios %v", r.GetResult(), r.GetAwardList())
	}
	// la historia completa (los dias que faltan)
	enTx(t, game, c.ID, func(tx *Tx) error {
		estado, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		estado.Data1 = 7
		return tx.SaveActivity(tx.ctx, db.SaveActivityParams(estado))
	})
	uno := pt(ronda(zumaRoundEndless, reglas.scores[0][0]+200))
	if uno == 0 {
		t.Fatal("el primer escalon de puntaje no dio nada")
	}
	if r := ronda(zumaRoundEndless, reglas.scores[0][0]+100).GetResult(); r == 0 {
		t.Error("acepto un puntaje menor que el record")
	}
	// de 1200 a 3500 pasa tres escalones (1500, 2000, 3000)
	tres := ronda(zumaRoundEndless, 3500)
	esperado := uint32(0)
	for _, e := range reglas.scores[1:4] {
		for _, d := range zumaDropsExt(e[1]) {
			if d[0] == dropTypeResource && d[1] == 369 {
				esperado += d[2]
			}
		}
	}
	if tres.GetResult() != 0 || pt(tres) != esperado {
		t.Errorf("tres escalones: result %d, PT %d, se esperaba %d", tres.GetResult(), pt(tres), esperado)
	}
	inv := operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(4990), Cmd: proto.Uint32(2)})
	if inv.GetResult() != 0 || len(inv.GetAwardList()) == 0 {
		t.Fatalf("invitacion: result %d, %v", inv.GetResult(), inv.GetAwardList())
	}
	if s := estadoDe(t, game, c.ID, config); s.Data1 != 7 || s.Data2 != 3500 || s.Data3 != 1 || !slices.Equal([]uint32(s.Data1List), []uint32{1}) {
		t.Errorf("estado %+v", s)
	}
	if r := operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(4990), Cmd: proto.Uint32(2)}).GetResult(); r == 0 {
		t.Error("dio la invitacion dos veces")
	}
}

// TestMotor_Dreamland: el parque (tipo 118, 5560). cmd 3 anota una cosa
// explorada; cmd 1 da el premio de apertura de un mapa y cmd 2 el de
// exploracion con una cosa anotada de cada grupo del mapa; una vez cada uno.
func TestMotor_Dreamland(t *testing.T) {
	config := abrirActividad(t, 5560, activityTypeDreamland)
	mapa := dreamlandMaps()[1]
	if len(dreamlandMaps()) != 6 || len(mapa.Explore) == 0 || len(mapa.UnlockDropDisplay) != 1 || len(mapa.ExploreDropDisplay) != 1 {
		t.Fatalf("mapas del parque: %d, el 1: %+v", len(dreamlandMaps()), mapa)
	}
	deGrupo := map[uint32]uint32{}
	for cosa, grupo := range dreamlandGroups() {
		if deGrupo[grupo] == 0 || cosa < deGrupo[grupo] {
			deGrupo[grupo] = cosa
		}
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	op := func(cmd, a1 uint32) *protobuf.SC_11203 {
		return operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5560), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(a1)})
	}
	abrir := op(dreamlandMapAward, 1)
	if abrir.GetResult() != 0 || len(abrir.GetAwardList()) != 1 || abrir.GetAwardList()[0].GetId() != mapa.UnlockDropDisplay[0][1] {
		t.Fatalf("premio de apertura: result %d, %v", abrir.GetResult(), abrir.GetAwardList())
	}
	if r := op(dreamlandMapAward, 1).GetResult(); r == 0 {
		t.Error("dio dos veces el premio de apertura")
	}
	if r := op(dreamlandMapAward, 99).GetResult(); r == 0 {
		t.Error("dio el premio de un mapa que no existe")
	}
	if r := op(dreamlandExploreAward, 1).GetResult(); r == 0 {
		t.Error("dio el premio de exploracion sin explorar")
	}
	if r := op(dreamlandRecord, 9999).GetResult(); r == 0 {
		t.Error("anoto una cosa que no existe")
	}
	for i, grupo := range mapa.Explore {
		if r := op(dreamlandRecord, deGrupo[grupo]).GetResult(); r != 0 {
			t.Fatalf("anotar la cosa %d: result %d", deGrupo[grupo], r)
		}
		if i < len(mapa.Explore)-1 {
			if r := op(dreamlandExploreAward, 1).GetResult(); r == 0 {
				t.Error("dio el premio de exploracion con grupos sin explorar")
			}
		}
	}
	explorar := op(dreamlandExploreAward, 1)
	if explorar.GetResult() != 0 || len(explorar.GetAwardList()) != 1 || explorar.GetAwardList()[0].GetNumber() != mapa.ExploreDropDisplay[0][2] {
		t.Fatalf("premio de exploracion: result %d, %v", explorar.GetResult(), explorar.GetAwardList())
	}
	if r := op(dreamlandExploreAward, 1).GetResult(); r == 0 {
		t.Error("dio dos veces el premio de exploracion")
	}
	listas, err := activityKeyValues(context.Background(), game.DB.Queries, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	info := &protobuf.ACTIVITYINFO{}
	dreamlandInfo(info, listas[5560])
	if s := estadoDe(t, game, c.ID, config); !slices.Equal([]uint32(s.Data1List), []uint32{1}) || !slices.Equal(info.GetData2List(), []uint32{1}) || len(info.GetData3List()) != len(mapa.Explore) {
		t.Errorf("data1_list %v, data2_list %v, data3_list %v", s.Data1List, info.GetData2List(), info.GetData3List())
	}
}

// TestMotor_Castillo: la investigacion del castillo (tipo 106, 5055). La
// primera historia da un dado; el dado tambien llega como item comodin de la
// pagina de enemigos hundidos. Cada tirada (d100): 50 o menos abre el capitulo
// entero y gasta el dado; mas, solo hasta su "game over" y el dado queda. Con
// ocho exitos el castillo esta todo abierto.
func TestMotor_Castillo(t *testing.T) {
	config := abrirActividad(t, 5055, activityTypeCastle)
	reglas := castleRulesOf(config)
	if reglas.first != 4561 || len(reglas.stories) != 24 || reglas.stories[0] != 4564 || reglas.stories[1] != 4565 || reglas.stories[2] != 4566 {
		t.Fatalf("reglas %+v", reglas)
	}
	if castleDice()[59496] != 5055 {
		t.Fatalf("dados: %v", castleDice())
	}
	if tipo, id := placeholderDrop(dropTypeItem, 59496); tipo != dropTypeVItem || id != 59496 {
		t.Errorf("el dado pagado como item: (%d, %d)", tipo, id)
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	op := func(cmd, a1 uint32) *protobuf.SC_11203 {
		return operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5055), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(a1)})
	}
	if r := op(1, 0).GetResult(); r == 0 {
		t.Error("tiro sin dados")
	}
	if r := op(3, 4564).GetResult(); r == 0 {
		t.Error("dio el primer dado por otra historia")
	}
	if r := op(3, reglas.first).GetResult(); r != 0 {
		t.Fatalf("primera historia: result %d", r)
	}
	if s := estadoDe(t, game, c.ID, config); s.Data2 != 1 {
		t.Fatalf("dados despues de la primera historia: %d", s.Data2)
	}
	// pedido otra vez (el juego se cerró en la intro): 0, sin otro dado
	if r := op(3, reglas.first).GetResult(); r != 0 {
		t.Errorf("la primera historia otra vez: result %d", r)
	}
	if s := estadoDe(t, game, c.ID, config); s.Data2 != 1 {
		t.Errorf("dio dos veces el primer dado: %d dados", s.Data2)
	}
	// los dados de la pagina de enemigos hundidos llegan como item [2, 59496, n]
	enTx(t, game, c.ID, func(tx *Tx) error { return tx.grantDrops(configDrops([][]uint32{{dropTypeItem, 59496, 20}})) })
	if s := estadoDe(t, game, c.ID, config); s.Data2 != 21 {
		t.Fatalf("dados despues del premio: %d", s.Data2)
	}
	// la sala de la primera historia está abierta desde el comienzo
	// (CastleMainScene:InitData), la segunda recién con una tirada
	if r := op(2, reglas.stories[0]).GetResult(); r != 0 {
		t.Errorf("la primera historia antes de tirar: result %d", r)
	}
	if r := op(2, reglas.stories[1]).GetResult(); r == 0 {
		t.Error("abrio la segunda historia antes de la primera tirada")
	}
	exitos, tiradas := 0, 0
	for capitulo := 1; capitulo <= 8; {
		antes := estadoDe(t, game, c.ID, config)
		r := op(1, 0)
		tiradas++
		if r.GetResult() != 0 || len(r.GetNumber()) != 2 || r.GetNumber()[0] < 1 || r.GetNumber()[0] > 100 {
			t.Fatalf("tirada %d: result %d, number %v", tiradas, r.GetResult(), r.GetNumber())
		}
		ahora := estadoDe(t, game, c.ID, config)
		if r.GetNumber()[1] != ahora.Data1 {
			t.Fatalf("tirada %d: number[2] %d, data1 %d", tiradas, r.GetNumber()[1], ahora.Data1)
		}
		if r.GetNumber()[0] <= castleRollSuccess {
			if ahora.Data1 != reglas.stories[capitulo*3-1] || ahora.Data2 != antes.Data2-1 {
				t.Fatalf("exito en el capitulo %d: data1 %d (se esperaba %d), dados %d -> %d", capitulo, ahora.Data1, reglas.stories[capitulo*3-1], antes.Data2, ahora.Data2)
			}
			exitos++
			capitulo++
		} else if ahora.Data1 != reglas.stories[capitulo*3-2] || ahora.Data2 != antes.Data2 {
			t.Fatalf("fallo en el capitulo %d: data1 %d (se esperaba %d), dados %d -> %d", capitulo, ahora.Data1, reglas.stories[capitulo*3-2], antes.Data2, ahora.Data2)
		}
		if tiradas > 400 {
			t.Fatal("400 tiradas sin abrir el castillo")
		}
	}
	final := estadoDe(t, game, c.ID, config)
	if exitos != 8 || final.Data1 != reglas.stories[23] || final.Data2 != 13 {
		t.Errorf("al terminar: %d exitos, data1 %d, dados %d", exitos, final.Data1, final.Data2)
	}
	if r := op(1, 0).GetResult(); r == 0 {
		t.Error("tiro con el castillo todo abierto")
	}
	if r := op(2, reglas.stories[10]); r.GetResult() != 0 || len(r.GetNumber()) != 1 || r.GetNumber()[0] != final.Data1 {
		t.Errorf("abrir una historia: result %d, number %v", r.GetResult(), r.GetNumber())
	}
	if r := op(2, 1).GetResult(); r == 0 {
		t.Error("abrio una historia que no es del castillo")
	}
	t.Logf("castillo abierto en %d tiradas (%d exitos)", tiradas, exitos)
}

// TestMotor_NavidadUS: la pagina de Navidad de 2024 del servidor EN (tipo 121,
// 30890) con su contador de fichas (tipo 122, 30891). Sus tareas por dia
// llegan con las demas de actividades (SC_20201) y se cobran con CS_20205;
// cada una da una Gacha Token (86409, virtual_type 101), que suma al data1 de
// la 30891, lo que la pagina muestra en awardNum.
func TestMotor_NavidadUS(t *testing.T) {
	const pagina, contador, ficha = 30890, 30891, 86409
	abrirTareas(t, pagina)
	cuenta := abrirActividad(t, contador, 122)
	if islandDraw.tickets[ficha] != contador {
		t.Fatalf("la ficha %d suma a %d, el cliente dice %d", ficha, islandDraw.tickets[ficha], contador)
	}
	var tareas []uint32
	for _, a := range openTaskActivities(time.Now()) {
		if a.id == pagina {
			for _, tarea := range a.tasks {
				tareas = append(tareas, tarea.taskID)
			}
		}
	}
	if len(tareas) != 16 || !slices.Contains(tareas, 20995) || !slices.Contains(tareas, 21061) {
		t.Fatalf("tareas de la pagina: %v", tareas)
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	cobrar := func(tarea uint32) *protobuf.SC_20206 {
		cliente := clienteFalso(c.ID)
		if err := game.handleSubmitActivityTasks(cliente, &protobuf.CS_20205{ActId: proto.Uint32(pagina), TaskIds: []uint32{tarea}}); err != nil {
			t.Fatal(err)
		}
		return primero[*protobuf.SC_20206](t, cliente, 20206)
	}
	// "Log in to the game" esta hecha al entrar; "Build 3 ships" no
	if r := cobrar(20996); r.GetResult() == 0 {
		t.Error("cobro 'Build 3 ships' sin construir")
	}
	r := cobrar(20995)
	if r.GetResult() != 0 || len(r.GetAwardList()) != 1 || r.GetAwardList()[0].GetType() != dropTypeVItem || r.GetAwardList()[0].GetId() != ficha {
		t.Fatalf("cobrar 'Log in to the game': result %d, %v", r.GetResult(), r.GetAwardList())
	}
	if s := estadoDe(t, game, c.ID, cuenta); s.Data1 != 1 {
		t.Errorf("fichas despues de una tarea: %d", s.Data1)
	}
	if r := cobrar(20995); r.GetResult() == 0 {
		t.Error("cobro dos veces la misma tarea")
	}
	enTx(t, game, c.ID, func(tx *Tx) error {
		tx.event(TaskEvent{SubType: TaskSubBuild, Count: 3})
		return nil
	})
	if r := cobrar(20996); r.GetResult() != 0 {
		t.Fatalf("cobrar 'Build 3 ships' con 3 construidas: result %d", r.GetResult())
	}
	if s := estadoDe(t, game, c.ID, cuenta); s.Data1 != 2 {
		t.Errorf("fichas despues de dos tareas: %d", s.Data1)
	}
}

// TestMotor_PuebloDelOeste: el pueblo del oeste (tipo 116, 5523) con sus
// tareas (5534 y 5536). El oro se acumula con el tiempo; mejorar un sitio lo
// cobra, da Prosperity y cuenta para "Reach Ranch Lv. N"; subir el pueblo pide
// Prosperity y oro; las pioneras dan burbujas y mas afecto; "Submit
// 1,000,000 ingots" gasta el oro y vuelve a abrirse; las de petroleo, no.
// Cuanto dan las burbujas lo dice el punto de extension: aca lo pone la
// prueba (1425 cada una).
func TestMotor_PuebloDelOeste(t *testing.T) {
	oficial(t)
	conVariable(t, &frontierBubbleIngotsExt, func(count uint32) uint32 { return 1425 * count })
	const pueblo, tareas, tareasOil, prosperidad, lingotes = 5523, 5534, 5536, 65010, 65011
	config := abrirActividad(t, pueblo, activityTypeFrontierTown)
	abrirTareas(t, tareas)
	abrirTareas(t, tareasOil)
	tablas, err := frontierTables()
	if err != nil {
		t.Fatal(err)
	}
	if len(tablas.levels) != 15 || len(tablas.places) != 53 || tablas.interval != 5400 || tablas.bubbles != 3 || tablas.favor != 1 || tablas.exp[prosperidad] != pueblo || tablas.gold[lingotes] != pueblo {
		t.Fatalf("tablas del pueblo: %d niveles, %d sitios, burbuja %d s x%d, afecto %d, items %v %v", len(tablas.levels), len(tablas.places), tablas.interval, tablas.bubbles, tablas.favor, tablas.exp, tablas.gold)
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	ctx := context.Background()
	estado := func() frontierState {
		state := estadoDe(t, game, c.ID, config)
		listas, err := activityKeyValues(ctx, game.DB.Queries, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		return frontierStateOf(config, state, listas[pueblo], tablas)
	}
	op := func(cuando time.Time, cmd, a1 uint32, lista []uint32, kv []*protobuf.KVDATA) ([]uint32, []*protobuf.DROPINFO, error) {
		var numero []uint32
		var drops []*protobuf.DROPINFO
		var opErr error
		enTx(t, game, c.ID, func(tx *Tx) error {
			numero, drops, opErr = tx.operateFrontier(config, &protobuf.CS_11202{ActivityId: proto.Uint32(pueblo), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(a1), ArgList: lista, Kvargs1: kv}, cuando)
			if opErr != nil {
				return nil
			}
			return tx.grantDrops(drops)
		})
		return numero, drops, opErr
	}
	cobrar := func(act, tarea uint32) (*protobuf.SC_20206, []enviado) {
		cliente := clienteFalso(c.ID)
		if err := game.handleSubmitActivityTasks(cliente, &protobuf.CS_20205{ActId: proto.Uint32(act), TaskIds: []uint32{tarea}}); err != nil {
			t.Fatal(err)
		}
		return primero[*protobuf.SC_20206](t, cliente, 20206), enviados(t, cliente)
	}
	// al empezar: nivel 1, el rancho en nivel 0, sin oro
	if s := estado(); s.level != 1 || s.places[1] != 1 || s.gold != 0 || s.exp != 0 {
		t.Fatalf("pueblo nuevo: %+v", s)
	}
	t0 := time.Now().Add(-2 * time.Hour)
	// el rancho a nivel 1: gratis, da 10 de Prosperity y cuenta para su tarea
	numero, drops, opErr := op(t0, 2, 1, nil, nil)
	if opErr != nil || len(numero) != 1 || numero[0] != uint32(t0.Unix()) || len(drops) != 1 || drops[0].GetId() != prosperidad || drops[0].GetNumber() != 10 {
		t.Fatalf("mejorar el rancho: %v, number %v, drops %v", opErr, numero, drops)
	}
	if s := estado(); s.places[1] != 2 || s.exp != 10 {
		t.Fatalf("despues de mejorar el rancho: %+v", s)
	}
	if _, _, opErr := op(t0, 2, 1, nil, nil); opErr == nil {
		t.Error("mejoro un sitio con la fila vieja")
	}
	r, avisos := cobrar(tareas, 20442) // "Reach Ranch Lv. 1": 100 Ingots
	if r.GetResult() != 0 {
		t.Fatalf("cobrar 'Reach Ranch Lv. 1': result %d", r.GetResult())
	}
	conPueblo := false
	for _, m := range avisos {
		if push, ok := m.Msg.(*protobuf.SC_11201); ok && push.GetActivityInfo().GetId() == pueblo {
			conPueblo = true
		}
	}
	if s := estado(); s.gold != 100*frontierIngot || !conPueblo {
		t.Fatalf("100 Ingots de la tarea: oro %d, aviso del pueblo %v", s.gold, conPueblo)
	}
	if r, _ := cobrar(tareas, 20443); r.GetResult() == 0 {
		t.Error("cobro 'Reach Ranch Lv. 2' con el rancho en nivel 1")
	}
	// 100 s despues el rancho hizo 1000 por segundo: 100.000 mas
	t1 := t0.Add(100 * time.Second)
	if s := estado(); s.usable(tablas, uint32(t1.Unix())) != 200000 {
		t.Fatalf("oro a los 100 s: %d", s.usable(tablas, uint32(t1.Unix())))
	}
	if _, _, opErr := op(t1, 1, 0, nil, nil); opErr == nil {
		t.Error("subio el pueblo sin la Prosperity")
	}
	if _, _, opErr := op(t1, 2, 2, nil, nil); opErr != nil { // cuesta 50.000
		t.Fatal(opErr)
	}
	if _, _, opErr := op(t1, 2, 3, nil, nil); opErr != nil { // cuesta 100.000
		t.Fatal(opErr)
	}
	if s := estado(); s.gold != 50000 || s.exp != 30 || s.places[1] != 4 {
		t.Fatalf("despues de dos mejoras: %+v", s)
	}
	if _, _, opErr := op(t1, 2, 4, nil, nil); opErr == nil {
		t.Error("mejoro el rancho a nivel 4 con el pueblo en nivel 1")
	}
	// el pueblo a nivel 2: 30 de Prosperity y 50.000 de oro
	if numero, _, opErr := op(t1, 1, 0, nil, nil); opErr != nil || len(numero) != 1 {
		t.Fatalf("subir el pueblo: %v %v", opErr, numero)
	}
	if s := estado(); s.level != 2 || s.gold != 0 || s.exp != 30 {
		t.Fatalf("pueblo en nivel 2: %+v", s)
	}
	if r, _ := cobrar(tareas, 20446); r.GetResult() != 0 { // "Reach Town Level 2"
		t.Errorf("cobrar 'Reach Town Level 2': result %d", r.GetResult())
	}
	if _, _, opErr := op(t1, 2, 4, nil, nil); opErr == nil {
		t.Error("mejoro sin oro")
	}
	t2 := t1.Add(250 * time.Second) // 1200 por segundo: 300.000
	if _, _, opErr := op(t2, 2, 4, nil, nil); opErr != nil {
		t.Fatal(opErr)
	}
	if s := estado(); s.gold != 0 || s.places[1] != 5 {
		t.Fatalf("rancho en nivel 4: %+v", s)
	}
	// pioneras: tres lugares en el nivel 2; una burbuja cada 5400 s, hasta 3
	naves, err := game.DB.Queries.ListShipsByCommander(ctx, c.ID)
	if err != nil || len(naves) == 0 {
		t.Fatalf("naves del comandante: %v %d", err, len(naves))
	}
	nave := naves[0].ID
	kv := func(lugar, id uint32) []*protobuf.KVDATA {
		return []*protobuf.KVDATA{{Key: proto.Uint32(lugar), Value: proto.Uint32(id)}}
	}
	if _, _, opErr := op(t2, 3, 0, nil, kv(4, nave)); opErr == nil {
		t.Error("puso una pionera en un lugar que el nivel no abre")
	}
	if _, _, opErr := op(t2, 3, 0, nil, kv(1, nave)); opErr != nil {
		t.Fatal(opErr)
	}
	if _, _, opErr := op(t2, 3, 0, nil, kv(2, nave)); opErr == nil {
		t.Error("puso la misma nave en dos lugares")
	}
	t3 := t2.Add(2*5400*time.Second + 10*time.Second)
	antes := estado().gold
	numero, drops, opErr = op(t3, 4, 0, []uint32{1}, nil)
	// el drop va en unidades del pueblo (el cliente muestra number / 1000)
	if opErr != nil || len(numero) != 1 || len(drops) != 1 || drops[0].GetId() != lingotes || drops[0].GetNumber() != (1500+1350)*frontierIngot {
		t.Fatalf("dos burbujas: %v, number %v, drops %v", opErr, numero, drops)
	}
	if s := estado(); s.gold != antes+2850*frontierIngot || s.clocks[1] != uint32(t3.Unix()) {
		t.Fatalf("oro despues de las burbujas: %d (antes %d)", s.gold, antes)
	}
	// afecto de mas para la pionera en una victoria
	exps := battleShips{exps: []*protobuf.SHIP_EXP{{ShipId: proto.Uint32(nave), Intimacy: proto.Uint32(maxIntimacy + 4)}}, updated: []db.Ship{{ID: nave, Intimacy: 5000}}}
	if err := game.frontierPioneerAffinity(ctx, c.ID, &exps, true, time.Now()); err != nil || exps.exps[0].GetIntimacy() != maxIntimacy+5 || exps.updated[0].Intimacy != 5001 {
		t.Errorf("afecto de la pionera: %v, %d, %d", err, exps.exps[0].GetIntimacy(), exps.updated[0].Intimacy)
	}
	// asentar el oro: number[2] es la hora
	t4 := t3.Add(10 * time.Second)
	if numero, _, opErr := op(t4, 5, 0, nil, nil); opErr != nil || len(numero) != 2 || numero[1] != uint32(t4.Unix()) {
		t.Fatalf("asentar: %v %v", opErr, numero)
	}
	// lo que el juego lee: nivel, sitios, lugares y el oro partido
	info := &protobuf.ACTIVITYINFO{}
	listas, _ := activityKeyValues(ctx, game.DB.Queries, c.ID)
	frontierInfo(config, estadoDe(t, game, c.ID, config), info, listas[pueblo])
	s := estado()
	if info.GetData2() != 2 || info.GetData1() != s.exp || len(info.GetDate1KeyValueList()) != 3 || info.GetDate1KeyValueList()[0].GetValueList()[0].GetKey() != 5 || info.GetDate1KeyValueList()[1].GetValueList()[0].GetKey() != nave {
		t.Fatalf("info del pueblo: %v", info)
	}
	partes := info.GetDate1KeyValueList()[2].GetValueList()
	if uint64(partes[0].GetValue())+uint64(partes[1].GetValue())*townMillion+uint64(partes[2].GetValue())*townBillion != s.gold {
		t.Errorf("oro partido %v, oro %d", partes, s.gold)
	}
	// "Submit 1,000,000 ingots": con el tope del nivel 2 no alcanza
	if r, _ := cobrar(tareas, 20460); r.GetResult() == 0 {
		t.Error("entrego 1.000.000 de lingotes sin tenerlos")
	}
	enTx(t, game, c.ID, func(tx *Tx) error {
		_, state, s, err := tx.loadFrontier(config)
		if err != nil {
			return err
		}
		s.level, s.gold = 10, 2*townBillion
		return tx.saveFrontier(config, state, s)
	})
	r, avisos = cobrar(tareas, 20460)
	if r.GetResult() != 0 {
		t.Fatalf("entregar 1.000.000 de lingotes: result %d", r.GetResult())
	}
	otraVez, conPueblo := false, false
	for _, m := range avisos {
		if push, ok := m.Msg.(*protobuf.SC_20203); ok && len(push.GetInfo()) == 1 && push.GetInfo()[0].GetTasks()[0].GetId() == 20460 {
			otraVez = true
		}
		if push, ok := m.Msg.(*protobuf.SC_11201); ok && push.GetActivityInfo().GetId() == pueblo {
			conPueblo = true
		}
	}
	if s := estado(); s.gold < townBillion || s.gold > townBillion+100_000_000 || !otraVez || !conPueblo {
		t.Errorf("despues de entregar: oro %d, abierta otra vez %v, aviso del pueblo %v", s.gold, otraVez, conPueblo)
	}
	// las de petroleo gastado dan lingotes una sola vez
	enTx(t, game, c.ID, func(tx *Tx) error {
		tx.event(TaskEvent{SubType: TaskSubSpendOil, Count: 250})
		return nil
	})
	antes = estado().gold
	r, avisos = cobrar(tareasOil, 20486)
	if r.GetResult() != 0 {
		t.Fatalf("cobrar 'Spent a total of 250 Oil': result %d", r.GetResult())
	}
	for _, m := range avisos {
		if _, ok := m.Msg.(*protobuf.SC_20203); ok {
			t.Error("la tarea de petroleo quedo abierta otra vez")
		}
	}
	if s := estado(); s.gold != antes+100000*frontierIngot {
		t.Errorf("100.000 Ingots de la tarea de petroleo: oro %d (antes %d)", s.gold, antes)
	}
	if r, _ := cobrar(tareasOil, 20486); r.GetResult() == 0 {
		t.Error("cobro dos veces la tarea de petroleo")
	}
}

// TestMotor_DosEventosJuntos: lo que el juego pide para una sola actividad de
// un tipo cuando una rotacion abre dos. Misiones al azar (110):
// el pedido de una sortea las de todas. Catch-up de investigacion (69): los
// planos van a la de id mas bajo que no este completa.
func TestMotor_DosEventosJuntos(t *testing.T) {
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	// dos eventos con misiones al azar
	var azar []activityConfig
	for _, id := range slices.Sorted(maps.Keys(randomDailyPools())) {
		if len(randomDailyPools()[id]) > 0 && activityConfigs[id].Type == activityTypeRandomDailyTask && len(azar) < 2 {
			azar = append(azar, abrirActividad(t, id, activityTypeRandomDailyTask))
		}
	}
	if len(azar) < 2 {
		t.Fatalf("hacen falta dos actividades de misiones al azar con lista: %d", len(azar))
	}
	var avisos []proto.Message
	tx, _ := enTx(t, game, c.ID, func(tx *Tx) error {
		_, err := tx.drawRandomDailies(azar[0], 1, time.Now())
		avisos = tx.pushesAfterReply
		return err
	})
	_ = tx
	for _, config := range azar {
		if s := estadoDe(t, game, c.ID, config); s.Data1 == 0 {
			t.Errorf("las misiones al azar de %d no se sortearon", config.ID)
		}
	}
	otra := false
	for _, m := range avisos {
		if push, ok := m.(*protobuf.SC_11201); ok && push.GetActivityInfo().GetId() == azar[1].ID {
			otra = true
		}
	}
	if !otra {
		t.Errorf("no aviso la otra actividad de misiones al azar (%d)", azar[1].ID)
	}
	// dos catch-up de investigacion
	actos := blueprintCatchupActs()
	var ids []uint32
	for _, id := range slices.Sorted(maps.Keys(actos)) {
		if len(ids) < 2 {
			abrirActividad(t, id, activityTypeBlueprintCatchup)
			ids = append(ids, id)
		}
	}
	if len(ids) < 2 {
		t.Fatalf("hacen falta dos catch-up: %v", ids)
	}
	dar := func(n uint32) []*protobuf.DROPINFO {
		var drops []*protobuf.DROPINFO
		enTx(t, game, c.ID, func(tx *Tx) (err error) {
			drops, err = tx.researchActivityCatchupDrop(n, time.Now())
			return err
		})
		return drops
	}
	primero, segundo := actos[ids[0]], actos[ids[1]]
	if d := dar(primero.max); len(d) != 1 || d[0].GetId() != primero.item || d[0].GetNumber() != primero.max {
		t.Fatalf("planos del primer catch-up: %v", d)
	}
	if d := dar(2); len(d) != 1 || d[0].GetId() != segundo.item || d[0].GetNumber() != 2 {
		t.Fatalf("con el primero completo, los planos van al segundo: %v", d)
	}
	if s := estadoDe(t, game, c.ID, activityConfigs[ids[1]]); s.Data1 != 2 {
		t.Errorf("data1 del segundo catch-up: %d", s.Data1)
	}
}

// TestMotor_RuletaNinja: la ruleta de misiones de The Ninja Scrolls (tipo 61,
// 5096, activity_event_turning 2: 7 misivas de 2 misiones). Abrir una misiva
// (cmd 1, arg1 = casilla) sortea una no abierta, la contesta en number[1] y
// entrega sus misiones; una por dia (data3 < dia); cmd 2 la cierra cuando sus
// misiones estan cobradas; con las 7 hechas, cmd 1 sin casilla da el mueble
// 305118 una sola vez (wiki EN).
func TestMotor_RuletaNinja(t *testing.T) {
	config := abrirDesde(t, 5096, activityTypeTurntable, 2)
	fila := turningRows()[config.ConfigID]
	if fila.TotalNum != 7 || len(fila.TaskTable) != 7 {
		t.Fatalf("activity_event_turning %d: %+v", config.ConfigID, fila)
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, time.Now())
	ctx := context.Background()
	op := func(cmd, casilla uint32) *protobuf.SC_11203 {
		return operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5096), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(casilla)})
	}
	cobrar := func(indice uint32) {
		for _, id := range fila.TaskTable[indice-1] {
			if _, err := game.DB.SubmitTask(ctx, db.SubmitTaskParams{SubmitTime: uint32(time.Now().Unix()), CommanderID: c.ID, TaskID: id}); err != nil {
				t.Fatal(err)
			}
		}
	}
	abrir := func(casilla uint32) uint32 {
		t.Helper()
		r := op(1, casilla)
		if r.GetResult() != 0 || len(r.GetNumber()) != 1 || r.GetNumber()[0] < 1 || r.GetNumber()[0] > 7 {
			t.Fatalf("abrir la casilla %d: result %d, number %v", casilla, r.GetResult(), r.GetNumber())
		}
		indice := r.GetNumber()[0]
		for _, id := range fila.TaskTable[indice-1] {
			if _, err := game.DB.GetTask(ctx, db.GetTaskParams{CommanderID: c.ID, TaskID: id}); err != nil {
				t.Fatalf("la mision %d de la misiva %d no se entrego: %v", id, indice, err)
			}
		}
		return indice
	}
	primera := abrir(1)
	if r := op(1, 2).GetResult(); r == 0 {
		t.Error("abrio otra misiva con una en curso")
	}
	if r := op(2, 0).GetResult(); r == 0 {
		t.Error("cerro la misiva sin cobrar sus misiones")
	}
	cobrar(primera)
	// al volver a entrar el juego tiene que seguir viendo las misiones cobradas
	// de la misiva (si no, Activity.readyToAchieve da un error de Lua)
	lista, err := taskList(ctx, game.DB.Queries, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range fila.TaskTable[primera-1] {
		if !slices.ContainsFunc(lista.GetInfo(), func(i *protobuf.TASKINFO) bool { return i.GetId() == id && i.GetSubmitTime() != 0 }) {
			t.Errorf("la mision cobrada %d no esta en SC_20001", id)
		}
	}
	if r := op(2, 0).GetResult(); r != 0 {
		t.Fatalf("cerrar la misiva: result %d", r)
	}
	if r := op(1, 1).GetResult(); r == 0 {
		t.Error("abrio dos veces la misma casilla")
	}
	segunda := abrir(2)
	if segunda == primera {
		t.Errorf("salio dos veces la misiva %d", primera)
	}
	cobrar(segunda)
	if r := op(2, 0).GetResult(); r != 0 {
		t.Fatalf("cerrar la segunda: result %d", r)
	}
	if r := op(1, 3).GetResult(); r == 0 {
		t.Error("abrio una tercera misiva el segundo dia")
	}
	if r := op(1, 0).GetResult(); r == 0 {
		t.Error("dio el premio final con 2 misivas")
	}
	// las 7 hechas: el premio final, una vez
	enTx(t, game, c.ID, func(tx *Tx) error {
		estado, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		estado.Data3, estado.Data4, estado.Data1List = 7, 0, []uint32{primera, segunda, 1, 1, 1, 1, 1}
		return tx.SaveActivity(tx.ctx, db.SaveActivityParams(estado))
	})
	premio := op(1, 0)
	if premio.GetResult() != 0 || len(premio.GetAwardList()) != 1 || premio.GetAwardList()[0].GetType() != dropTypeFurniture || premio.GetAwardList()[0].GetId() != 305118 {
		t.Fatalf("premio final: result %d, %v", premio.GetResult(), premio.GetAwardList())
	}
	if s := estadoDe(t, game, c.ID, config); s.Data2 != 1 || s.Data3 != 8 {
		t.Errorf("despues del premio: data2 %d, data3 %d", s.Data2, s.Data3)
	}
	if r := op(1, 0).GetResult(); r == 0 {
		t.Error("dio dos veces el premio final")
	}
	// la pagina recibe su dia de inicio y una casilla por lugar
	info := &protobuf.ACTIVITYINFO{}
	turntableInfo(config, db.CommanderActivity{}, info)
	if info.GetData1() == 0 || len(info.GetData1List()) != 7 {
		t.Errorf("ACTIVITYINFO de la pagina: data1 %d, data1_list %v", info.GetData1(), info.GetData1List())
	}
}
