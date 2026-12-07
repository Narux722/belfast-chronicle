package game

// El Mall de Luxury Bay (tipo 140).

import (
	"context"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestOraculo_Mall_Piso: el rango de un piso es MallUtil.GetFloorRank
// (copiada) sobre los atributos con base y tope de floor_target, y su
// ganancia floor_basic_profit × el factor de activity_mall_profit_factor:
// el piso 1 en el nivel 1 (base 100, objetivo del primer atributo 30).
func TestOraculo_Mall_Piso(t *testing.T) {
	tables, err := mallTables()
	if err != nil {
		t.Fatal(err)
	}
	cliente := func(cur, base float64) uint32 {
		v := cur / base
		if v <= 0 {
			return mallRankClose
		}
		if v >= 1.5 {
			return mallRankS
		}
		if v >= 1 && v < 1.5 {
			return mallRankA
		}
		return mallRankB
	}
	piso := tables.floors[1]
	for _, caso := range []struct {
		attrs    [][]uint32
		rango    uint32
		ganancia uint32
	}{
		{nil, mallRankClose, 0},
		{[][]uint32{{20, 50, 50}}, mallRankB, 80},
		{[][]uint32{{31, 0, 0}}, mallRankA, 100},
		{[][]uint32{{30, 0, 0}, {15, 0, 0}}, mallRankS, 120},
	} {
		cur := 0.0
		for _, a := range caso.attrs {
			cur += float64(a[0])
		}
		if got, want := mallFloorRank(piso, 1, caso.attrs), cliente(cur, 30); got != want || got != caso.rango {
			t.Errorf("%v: rango %d, el cliente dice %d (se esperaba %d)", caso.attrs, got, want, caso.rango)
		}
		if got := tables.floorIncome(piso, 1, caso.attrs); got != caso.ganancia {
			t.Errorf("%v: ganancia %d, se esperaba %d", caso.attrs, got, caso.ganancia)
		}
	}
}

// operarMall manda un CS_11202 al Mall.
func operarMall(t *testing.T, game *Game, commanderID uint32, req *protobuf.CS_11202) *protobuf.SC_11203 {
	t.Helper()
	req.ActivityId = proto.Uint32(50602)
	cliente := clienteFalso(commanderID)
	if err := game.handleActivityOperation(cliente, req); err != nil {
		t.Fatal(err)
	}
	return primero[*protobuf.SC_11203](t, cliente, 11203)
}

func mallDe(t *testing.T, game *Game, commanderID uint32, config activityConfig) mallState {
	t.Helper()
	lists, err := activityKeyValues(context.Background(), game.DB.Queries, commanderID)
	if err != nil {
		t.Fatal(err)
	}
	tables, err := mallTables()
	if err != nil {
		t.Fatal(err)
	}
	return mallStateOf(config, lists[config.ID], tables)
}

// TestMotor_Mall: un comandante nuevo tiene los seis Manjuu de
// config_data[3]; sus atributos salen dentro de sus rangos (cmd 8: los
// sortea el punto de extensión, que acá pone la prueba con el mínimo); el
// personal va a los pisos abiertos (cmd 7); una ronda da la ganancia del
// piso en award_list (el oro del Mall) y tres rondas suben al nivel 2; un
// pedido pide su personal y atributos, tarda cost_time y da sus premios,
// con un id propio para cada Manjuu; el oro va a la página de PT (cmd 4);
// las historias, solo de los niveles alcanzados.
func TestMotor_Mall(t *testing.T) {
	oficial(t)
	conVariable(t, &mallStaffAttrsExt, func(ranges [][]uint32) ([]uint32, bool) {
		attrs := make([]uint32, len(ranges))
		for i, r := range ranges {
			if len(r) == 2 {
				attrs[i] = r[0]
			}
		}
		return attrs, true
	})
	const act = 50602
	viejo, existia := activityConfigs[act]
	if !existia || viejo.Type != activityTypeMall {
		t.Fatalf("50602: %+v, el cliente dice tipo 140", viejo)
	}
	config := viejo
	config.Time = gamedata.Window{Start: startOfDay(time.Now()).Add(-day), End: time.Now().Add(30 * day)}
	activityConfigs[act] = config
	defer func() { activityConfigs[act] = viejo }()
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)

	lista, err := game.activityList(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	for _, info := range lista.GetActivityList() {
		if info.GetId() == act {
			m := info.GetMall()
			if m == nil || m.GetLevel() != 1 || len(m.GetEmployeeList()) != 6 || m.GetEmployeeList()[0].GetTid() != 65982 || len(m.GetFloorList()) != 1 {
				t.Fatalf("SC_11200 mall: %v (nivel 1, los 6 Manjuu de config_data[3], el piso 1)", m)
			}
		}
	}

	tables, _ := mallTables()
	datos := operarMall(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(8), Arg1: proto.Uint32(1)})
	if datos.GetResult() != 0 || len(datos.GetNumber()) != 6 {
		t.Fatalf("atributos del Manjuu 1: result %d number %v", datos.GetResult(), datos.GetNumber())
	}
	for i, rango := range tables.staff[65982].Attr {
		if v := datos.GetNumber()[2*i+1]; v < rango[0] || v > rango[1] {
			t.Errorf("atributo %d: %d fuera de %v", i+1, v, rango)
		}
	}
	if r := operarMall(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(8), Arg1: proto.Uint32(99)}); r.GetResult() == 0 {
		t.Error("dio atributos a un Manjuu que no existe")
	}

	// atributos fijos para las cuentas
	s := mallDe(t, game, c.ID, config)
	for id := uint32(1); id <= 4; id++ {
		s.attrs[id] = []uint32{25, 25, 25}
	}
	s.attrs[5], s.attrs[6] = []uint32{50, 0, 0}, []uint32{10, 10, 10}
	enTx(t, game, c.ID, func(tx *Tx) error { return tx.saveMall(config, s) })
	if r := operarMall(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(7), ArgList: []uint32{1, 1, 2}}); r.GetResult() == 0 {
		t.Error("puso el mismo Manjuu dos veces")
	}
	if r := operarMall(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(7), ArgList: []uint32{1, 2}}); r.GetResult() == 0 {
		t.Error("aceptó una lista que no llena el piso 1")
	}
	if r := operarMall(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(7), ArgList: []uint32{1, 2, 0}}); r.GetResult() != 0 {
		t.Fatalf("personal del piso 1: result %d", r.GetResult())
	}
	// 50 contra 30: S, 120 por ronda
	for ronda := 1; ronda <= 3; ronda++ {
		r := operarMall(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(3)})
		if r.GetResult() != 0 || len(r.GetNumber()) != 5 || r.GetNumber()[1] != 120 || len(r.GetAwardList()) != 1 || r.GetAwardList()[0].GetId() != 65890 {
			t.Fatalf("ronda %d: result %d number %v premios %v", ronda, r.GetResult(), r.GetNumber(), r.GetAwardList())
		}
		if want := uint32(1 + ronda/3); r.GetNumber()[0] != want {
			t.Errorf("ronda %d: nivel %d, se esperaba %d", ronda, r.GetNumber()[0], want)
		}
	}
	if s := mallDe(t, game, c.ID, config); s.fields[mallFieldGold] != 360 || s.fields[mallFieldRound] != 3 || s.level() != 2 {
		t.Errorf("tras 3 rondas: oro %d ronda %d nivel %d (360, 3, 2)", s.fields[mallFieldGold], s.fields[mallFieldRound], s.level())
	}

	// el pedido 1: dos Manjuu con 40 del primer atributo (25 + 25)
	if r := operarMall(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(1), Arg1: proto.Uint32(1), ArgList: []uint32{1, 3}}); r.GetResult() == 0 {
		t.Error("empezó un pedido con un Manjuu que está en un piso")
	}
	// 5 solo alcanza los 40 del atributo, pero el pedido pide dos
	if r := operarMall(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(1), Arg1: proto.Uint32(1), ArgList: []uint32{5}}); r.GetResult() == 0 {
		t.Error("empezó un pedido con menos personal")
	}
	// dos libres, pero 10 + 25 no llegan a 40
	if r := operarMall(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(1), Arg1: proto.Uint32(1), ArgList: []uint32{6, 4}}); r.GetResult() == 0 {
		t.Error("empezó un pedido sin los atributos")
	}
	if r := operarMall(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(1), Arg1: proto.Uint32(1), ArgList: []uint32{3, 4}}); r.GetResult() != 0 {
		t.Fatalf("empezar el pedido 1: result %d", r.GetResult())
	}
	if r := operarMall(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(2), Arg1: proto.Uint32(1)}); r.GetResult() == 0 {
		t.Error("terminó el pedido antes de cost_time")
	}
	enTx(t, game, c.ID, func(tx *Tx) error {
		return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, act, mallFields, mallFieldOrderStart, uint32(time.Now().Add(-time.Minute).Unix()))
	})
	fin := operarMall(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(2), Arg1: proto.Uint32(1)})
	if fin.GetResult() != 0 || len(fin.GetAwardList()) != 3 || fin.GetAwardList()[1].GetNumber() != 7 || fin.GetAwardList()[2].GetNumber() != 8 {
		t.Fatalf("terminar el pedido 1: result %d premios %v (oro y dos Manjuu con los ids 7 y 8)", fin.GetResult(), fin.GetAwardList())
	}
	if s := mallDe(t, game, c.ID, config); s.staff[7] != 65891 || s.staff[8] != 65892 || !slices.Equal(s.done, []uint32{1}) || s.fields[mallFieldGold] != 660 {
		t.Errorf("tras el pedido: Manjuu 7 %d 8 %d hechos %v oro %d (65891, 65892, [1], 660)", s.staff[7], s.staff[8], s.done, s.fields[mallFieldGold])
	}

	invertir := operarMall(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(4), Arg1: proto.Uint32(100)})
	if invertir.GetResult() != 0 || len(invertir.GetAwardList()) != 1 || invertir.GetAwardList()[0].GetId() != 680 || invertir.GetAwardList()[0].GetNumber() != 100 {
		t.Errorf("invertir 100: result %d premios %v (100 del recurso 680)", invertir.GetResult(), invertir.GetAwardList())
	}
	if r := operarMall(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(4), Arg1: proto.Uint32(100000)}); r.GetResult() == 0 {
		t.Error("invirtió más oro del que hay")
	}

	if r := operarMall(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(6), Arg1: proto.Uint32(201)}); r.GetResult() != 0 {
		t.Errorf("historia 201 (nivel 1): result %d", r.GetResult())
	}
	if r := operarMall(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(6), Arg1: proto.Uint32(201)}); r.GetResult() == 0 {
		t.Error("tocó la historia 201 dos veces")
	}
	if r := operarMall(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(6), Arg1: proto.Uint32(301)}); r.GetResult() == 0 {
		t.Error("tocó la historia 301 (nivel 3) en el nivel 2")
	}

	// la página de PT (50604) abierta hoy: su objetivo 7 se abre el día 2;
	// con 3000 (el objetivo 6) al alcance del oro, no hay más rondas
	ptViejo := activityConfigs[50604]
	pt := ptViejo
	pt.Time = gamedata.Window{Start: startOfDay(time.Now()), End: time.Now().Add(30 * day)}
	activityConfigs[50604] = pt
	defer func() { activityConfigs[50604] = ptViejo }()
	enTx(t, game, c.ID, func(tx *Tx) error {
		return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, act, mallFields, mallFieldGold, 5000)
	})
	if r := operarMall(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(3)}); r.GetResult() == 0 {
		t.Error("corrió una ronda con el último objetivo abierto al alcance")
	}
}

// TestMotor_Mall_ManjuuRepetido: un Manjuu que llega con un número ya
// usado (una misión que lo paga con count 1) toma uno nuevo y no pisa al
// Manjuu 1 de config_data[3].
func TestMotor_Mall_ManjuuRepetido(t *testing.T) {
	const act = 50602
	viejo := activityConfigs[act]
	config := viejo
	config.Time = gamedata.Window{Always: true}
	activityConfigs[act] = config
	defer func() { activityConfigs[act] = viejo }()
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	enTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops(configDrops([][]uint32{{dropTypeVItem, 65891, 1}}))
	})
	if s := mallDe(t, game, c.ID, config); s.staff[1] != 65982 || s.staff[7] != 65891 {
		t.Errorf("Manjuu 1 %d y 7 %d (65982 y 65891)", s.staff[1], s.staff[7])
	}
}
