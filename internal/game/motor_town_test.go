package game

// La posada de Springtide Inn (tipo 135).

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// abrirPosada abre 50434 durante la prueba, empezada hace tres horas.
func abrirPosada(t *testing.T) activityConfig {
	t.Helper()
	const act = 50434
	viejo, existia := activityConfigs[act]
	if !existia || viejo.Type != activityTypeTown2 {
		t.Fatalf("50434: %+v, el cliente dice tipo 135", viejo)
	}
	inicio := time.Now().Add(-3 * time.Hour)
	abierta := viejo
	abierta.Time = gamedata.Window{Start: inicio, End: inicio.Add(30 * day)}
	activityConfigs[act] = abierta
	t.Cleanup(func() { activityConfigs[act] = viejo })
	return abierta
}

// operarPosada manda un CS_11202 a la posada.
func operarPosada(t *testing.T, game *Game, commanderID uint32, req *protobuf.CS_11202) *protobuf.SC_11203 {
	t.Helper()
	req.ActivityId = proto.Uint32(50434)
	cliente := clienteFalso(commanderID)
	if err := game.handleActivityOperation(cliente, req); err != nil {
		t.Fatal(err)
	}
	return primero[*protobuf.SC_11203](t, cliente, 11203)
}

func posadaDe(t *testing.T, game *Game, commanderID uint32, config activityConfig) townState {
	t.Helper()
	lists, err := activityKeyValues(context.Background(), game.DB.Queries, commanderID)
	if err != nil {
		t.Fatal(err)
	}
	tables, err := townTables()
	if err != nil {
		t.Fatal(err)
	}
	return townStateOf(config, lists[config.ID], tables.places)
}

// TestOraculo_Town_Nivel: el nivel de la posada es TownActivity2:TownLevel
// (copiada paso a paso), con sus bordes: el primer nivel cuya suma de
// level_up_gold no alcanza el oro ganado; pasado el último, uno más;
// justo en el último, 0.
func TestOraculo_Town_Nivel(t *testing.T) {
	tables, err := townTables()
	if err != nil {
		t.Fatal(err)
	}
	town := tables.configs[50434]
	cliente := func(oro uint64) uint32 {
		var lista []uint64
		suma := uint64(0)
		for _, g := range town.LevelUpGold {
			suma += g
			lista = append(lista, suma)
		}
		nivel, i := uint32(0), 0
		for {
			if oro < lista[i] {
				nivel = uint32(i + 1)
				break
			} else if i+1 < len(lista) {
				i++
			} else {
				break
			}
		}
		if oro > lista[len(lista)-1] {
			nivel = uint32(len(lista) + 1)
		}
		return nivel
	}
	total := uint64(0)
	for _, g := range town.LevelUpGold {
		total += g
	}
	for _, oro := range []uint64{0, 7999, 8000, 23999, 24000, 1_000_000, total - 1, total, total + 1, 99_999_999_999} {
		if got, want := town.townLevel(oro), cliente(oro); got != want {
			t.Errorf("oro %d: nivel %d, el cliente dice %d", oro, got, want)
		}
	}
}

// TestOraculo_Town_Produccion: un local produce type_param por segundo
// desde su inicio hasta gold_time_limit (6 h; TownWorkplace2:OnStartTime);
// el oro usable es el guardado hasta el tope del depósito (GetTotalGold).
func TestOraculo_Town_Produccion(t *testing.T) {
	tables, err := townTables()
	if err != nil {
		t.Fatal(err)
	}
	town, rows := tables.configs[50434], tables.places
	ahora := time.Now()
	s := townState{places: map[uint32]uint32{1: 2, 2: 21}, starts: map[uint32]uint32{1: uint32(ahora.Add(-10 * time.Hour).Unix())}, stored: 50000}
	if got := s.produced(1, town, rows, ahora); got != 100*21600 {
		t.Errorf("10 h del restaurante 2: %d (100 × 21.600, el tope de 6 h)", got)
	}
	s.starts[1] = uint32(ahora.Add(-time.Hour).Unix())
	if got := s.produced(1, town, rows, ahora); got != 100*3600 {
		t.Errorf("1 h: %d (360.000)", got)
	}
	if got := s.usable(rows); got != 20000 {
		t.Errorf("usable con 50.000 guardados y el depósito 1: %d (20.000)", got)
	}
}

// TestMotor_Town_Posada: un comandante nuevo tiene cada local en su primer
// nivel; el oro del evento que cae suma a lo guardado y a lo ganado; mejorar
// pide el nivel de la posada y paga el costo de la fila; un local produce
// type_param por segundo hasta 6 h y cobrarlo da su oro en award_list; con el
// depósito lleno no se cobra; el salón abre lugares para naves; las
// burbujas se cuentan por hora. Cuánto oro da cada burbuja no tiene fuente
// oficial: lo dice el punto de extensión, que acá pone la prueba (1000 cada
// una).
func TestMotor_Town_Posada(t *testing.T) {
	oficial(t)
	conVariable(t, &townBubbleCoinsExt, func(_ townConfig, count uint32) uint32 { return 1000 * count })
	posada(t, 3000)
}

// posada es el cuerpo de TestMotor_Town_Posada; oroDeTresBurbujas es lo que
// tienen que dar las tres burbujas del final.
func posada(t *testing.T, oroDeTresBurbujas uint32) {
	t.Helper()
	config := abrirPosada(t)
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	s := posadaDe(t, game, c.ID, config)
	if len(s.places) != 6 || s.places[1] != 1 || s.places[2] != 21 || s.places[3] != 36 {
		t.Fatalf("comandante nuevo: locales %v (6, el primer nivel de cada grupo)", s.places)
	}
	lista, err := game.activityList(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	for _, info := range lista.GetActivityList() {
		if info.GetId() == 50434 && (len(info.GetDate1KeyValueList()) != 5 || len(info.GetDate1KeyValueList()[0].GetValueList()) != 6) {
			t.Errorf("SC_11200: %v (listas 1 a 5, los 6 locales en la 1)", info.GetDate1KeyValueList())
		}
	}
	if r := operarPosada(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(2), Arg1: proto.Uint32(1)}); r.GetResult() == 0 {
		t.Error("mejoró sin oro")
	}
	// con oro para pagar pero la posada en el nivel 1 (5000 ganados): el
	// restaurante 2 pide el nivel 2
	nivel1 := posadaDe(t, game, c.ID, config)
	nivel1.places[1], nivel1.stored, nivel1.earned = 2, 5000, 5000
	enTx(t, game, c.ID, func(tx *Tx) error { return tx.saveTown(config, nivel1) })
	if r := operarPosada(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(2), Arg1: proto.Uint32(2)}); r.GetResult() == 0 {
		t.Error("mejoró con la posada en un nivel menor al de la fila")
	}
	nivel1.places[1], nivel1.stored, nivel1.earned = 1, 0, 0
	enTx(t, game, c.ID, func(tx *Tx) error { return tx.saveTown(config, nivel1) })
	enTx(t, game, c.ID, func(tx *Tx) error { return tx.grantDrops(configDrops([][]uint32{{dropTypeVItem, 66011, 10000}})) })
	if s := posadaDe(t, game, c.ID, config); s.stored != 10000 || s.earned != 10000 {
		t.Fatalf("10000 de oro: guardado %d ganado %d", s.stored, s.earned)
	}
	if r := operarPosada(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(2), Arg1: proto.Uint32(2)}); r.GetResult() == 0 {
		t.Error("mejoró un nivel que no tiene")
	}
	mejora := operarPosada(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(2), Arg1: proto.Uint32(1)})
	if mejora.GetResult() != 0 || len(mejora.GetNumber()) != 1 {
		t.Fatalf("mejorar el restaurante: result %d number %v", mejora.GetResult(), mejora.GetNumber())
	}
	if s := posadaDe(t, game, c.ID, config); s.places[1] != 2 || s.stored != 9000 {
		t.Errorf("tras mejorar: local %d guardado %d (2 y 9000)", s.places[1], s.stored)
	}

	// dos horas de producción: 100 por segundo
	enTx(t, game, c.ID, func(tx *Tx) error {
		return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, 50434, townPlaceStart, 1, uint32(time.Now().Add(-2*time.Hour).Unix()))
	})
	cobro := operarPosada(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(5), Arg1: proto.Uint32(2)})
	if cobro.GetResult() != 0 || len(cobro.GetAwardList()) != 1 || cobro.GetAwardList()[0].GetNumber() < 719_000 || cobro.GetAwardList()[0].GetNumber() > 721_000 || len(cobro.GetNumber()) != 2 {
		t.Fatalf("cobrar: result %d premios %v number %v (unos 720.000)", cobro.GetResult(), cobro.GetAwardList(), cobro.GetNumber())
	}
	// con producción pendiente, el depósito lleno no deja cobrar
	enTx(t, game, c.ID, func(tx *Tx) error {
		return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, 50434, townPlaceStart, 1, uint32(time.Now().Add(-time.Hour).Unix()))
	})
	if r := operarPosada(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(6)}); r.GetResult() == 0 {
		t.Error("cobró con el depósito lleno (tope 20.000)")
	}

	// el salón: sin lugares en el nivel 0, uno en el 1
	var nave *protobuf.SHIPINFO
	enTx(t, game, c.ID, func(tx *Tx) (err error) {
		nave, err = tx.AddShip(101031)
		return err
	})
	lugar := []*protobuf.KVDATA{{Key: proto.Uint32(1), Value: proto.Uint32(nave.GetId())}}
	if r := operarPosada(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(3), Kvargs1: lugar}); r.GetResult() == 0 {
		t.Error("puso una nave sin lugares en el salón")
	}
	if r := operarPosada(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(2), Arg1: proto.Uint32(36)}); r.GetResult() != 0 {
		t.Fatalf("mejorar el salón: result %d", r.GetResult())
	}
	if r := operarPosada(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(3), Kvargs1: lugar}); r.GetResult() != 0 {
		t.Fatalf("poner la nave: result %d", r.GetResult())
	}
	segundo := []*protobuf.KVDATA{{Key: proto.Uint32(2), Value: proto.Uint32(nave.GetId())}}
	if r := operarPosada(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(3), Kvargs1: segundo}); r.GetResult() == 0 {
		t.Error("usó el lugar 2 con uno abierto")
	}
	enTx(t, game, c.ID, func(tx *Tx) error {
		return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, 50434, townSlotStart, 1, uint32(time.Now().Add(-3*time.Hour-time.Minute).Unix()))
	})
	burbujas := operarPosada(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(4), ArgList: []uint32{1}})
	if burbujas.GetResult() != 0 || len(burbujas.GetNumber()) != 1 {
		t.Fatalf("burbujas: result %d number %v", burbujas.GetResult(), burbujas.GetNumber())
	}
	if d := burbujas.GetAwardList(); len(d) != 1 || d[0].GetNumber() != oroDeTresBurbujas {
		t.Errorf("tres burbujas: %v (%d)", d, oroDeTresBurbujas)
	}
}
