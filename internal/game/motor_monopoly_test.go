package game

// El tablero de Monopoly (tipo 51).

import (
	"context"
	"math"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// abrirTablero abre la actividad act durante la prueba con su ventana desde
// el comienzo del día de hace dos días (data1 de un comandante nuevo).
func abrirTablero(t *testing.T, act uint32) activityConfig {
	t.Helper()
	viejo, existia := activityConfigs[act]
	if !existia || viejo.Type != activityTypeMonopoly {
		t.Fatalf("%d: %+v, el cliente dice tipo 51", act, viejo)
	}
	inicio := startOfDay(time.Now()).Add(-48 * time.Hour)
	abierta := viejo
	abierta.Time = gamedata.Window{Start: inicio, End: inicio.Add(30 * 24 * time.Hour)}
	activityConfigs[act] = abierta
	t.Cleanup(func() { activityConfigs[act] = viejo })
	return abierta
}

// tableroDe es el estado del tablero de un comandante.
func tableroDe(t *testing.T, game *Game, commanderID uint32, config activityConfig) monopolyState {
	t.Helper()
	row, err := activityState(context.Background(), game.DB.Queries, commanderID, config)
	if err != nil {
		t.Fatal(err)
	}
	lists, err := activityKeyValues(context.Background(), game.DB.Queries, commanderID)
	if err != nil {
		t.Fatal(err)
	}
	return monopolyStateOf(row, config, lists[config.ID])
}

// operarTablero manda un CS_11202 al tablero y devuelve la respuesta.
func operarTablero(t *testing.T, game *Game, commanderID, act, cmd, arg1 uint32) *protobuf.SC_11203 {
	t.Helper()
	cliente := clienteFalso(commanderID)
	if err := game.handleActivityOperation(cliente, &protobuf.CS_11202{ActivityId: proto.Uint32(act), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(arg1)}); err != nil {
		t.Fatal(err)
	}
	return primero[*protobuf.SC_11203](t, cliente, 11203)
}

// TestOraculo_Monopoly_Tiradas: las tiradas que quedan son las de la
// página (monopolyworldgame.lua activityDataUpdata, rapidseasidemonopolypage
// UpdateTurnAwards): ceil((ahora - data1) / 86400) * daily_time +
// data1_list[1] - data1_list[2].
func TestOraculo_Monopoly_Tiradas(t *testing.T) {
	cliente := func(now, data1, daily, extra, used int64) int64 {
		return int64(math.Ceil(float64(now-data1)/86400))*daily + extra - used
	}
	row := monopolyConfig{DailyTime: 3}
	const data1 = 1_780_000_000
	for _, caso := range []struct{ dt, extra, used int64 }{
		{0, 0, 0}, {1, 0, 0}, {86399, 0, 0}, {86400, 0, 0}, {86401, 0, 0},
		{5*86400 + 7, 2, 4}, {3 * 86400, 0, 9}, {-1, 0, 0}, {-86401, 0, 0},
	} {
		s := monopolyState{CommanderActivity: db.CommanderActivity{Data1: data1, Data1List: db.IDList{uint32(caso.extra), uint32(caso.used), 1, 0, 0, 0}}}
		now := time.Unix(data1+caso.dt, 0)
		if got, want := s.rollsLeft(row, now), cliente(data1+caso.dt, data1, 3, caso.extra, caso.used); got != want {
			t.Errorf("dt %d extra %d usadas %d: %d, el cliente cuenta %d", caso.dt, caso.extra, caso.used, got, want)
		}
	}
}

// TestOraculo_Monopoly_Vueltas: caminar por la casilla 1 suma una vuelta y
// pide elegir nave otra vez, como MonopolyOPCommand (table.contains(path,
// 1): data1_list[3] + 1, data1_list[4] = 0); el camino da la vuelta al
// tablero en orden de id.
func TestOraculo_Monopoly_Vueltas(t *testing.T) {
	tables, err := monopolyTables()
	if err != nil {
		t.Fatal(err)
	}
	board := tables.configs[9].board()
	if len(board) != 11 || board[0] != 7001 || tables.cells[board[0]].Type != 1 {
		t.Fatalf("tablero 9: %v, el cliente dice 7001-7011 con la salida primero", board)
	}
	s := monopolyState{CommanderActivity: db.CommanderActivity{Data2: 9, Data1List: db.IDList{0, 4, 2, 10720, 0, 0}}}
	path, lap := s.walk(board, 5)
	if !slices.Equal(path, []uint32{10, 11, 1, 2, 3}) || !lap || s.Data2 != 3 {
		t.Errorf("de 9, 5 pasos: camino %v vuelta %v casilla %d (10 11 1 2 3, vuelta, 3)", path, lap, s.Data2)
	}
	if s.Data1List[monopolyLaps] != 3 || s.Data1List[monopolyShip] != 0 {
		t.Errorf("tras la vuelta: data1_list %v (vueltas 3, nave 0)", s.Data1List)
	}
	path, lap = s.walk(board, 2)
	if !slices.Equal(path, []uint32{4, 5}) || lap || s.Data1List[monopolyLaps] != 3 {
		t.Errorf("de 3, 2 pasos: camino %v vuelta %v data1_list %v", path, lap, s.Data1List)
	}
}

// TestMotor_Monopoly_DialogoYAuto: un diálogo de ship_dialog queda leído
// (data4_list) y un número que no es diálogo se rechaza; el modo automático
// se abre después de 10 tiradas (EnableAuto).
func TestMotor_Monopoly_DialogoYAuto(t *testing.T) {
	const act = 51111
	config := abrirTablero(t, act)
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	if r := operarTablero(t, game, c.ID, act, 8, 134); r.GetResult() != 0 {
		t.Fatalf("diálogo 134: result %d", r.GetResult())
	}
	if r := operarTablero(t, game, c.ID, act, 8, 3); r.GetResult() == 0 {
		t.Error("aceptó 3 (un tipo de diálogo, no un diálogo)")
	}
	if s := tableroDe(t, game, c.ID, config); !slices.Equal(s.dialogues, []uint32{134}) {
		t.Errorf("data4_list %v", s.dialogues)
	}
	if r := operarTablero(t, game, c.ID, act, 7, 1); r.GetResult() == 0 {
		t.Error("automático con 0 tiradas")
	}
	enTx(t, game, c.ID, func(tx *Tx) error {
		s := tableroDe(t, game, c.ID, config)
		s.Data1List[monopolyUsedRolls] = 10
		return tx.saveMonopoly(config, s)
	})
	if r := operarTablero(t, game, c.ID, act, 7, 1); r.GetResult() != 0 {
		t.Errorf("automático con 10 tiradas: result %d", r.GetResult())
	}
	if s := tableroDe(t, game, c.ID, config); s.Data1List[monopolyAuto] != 1 {
		t.Errorf("data1_list %v", s.Data1List)
	}
}
