package game

// "Help me, Miss Lala!" (tipo 1001).

import (
	"context"
	"math"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// abrirMissLala abre 5691 durante la prueba desde el comienzo del día de
// hace dias días (su día dias + 1 es hoy).
func abrirMissLala(t *testing.T, dias int) activityConfig {
	t.Helper()
	const act = 5691
	viejo, existia := activityConfigs[act]
	if !existia || viejo.Type != activityTypePuzzleConnect {
		t.Fatalf("5691: %+v, el cliente dice tipo 1001", viejo)
	}
	inicio := startOfDay(time.Now()).Add(-time.Duration(dias) * day)
	abierta := viejo
	abierta.Time = gamedata.Window{Start: inicio, End: inicio.Add(20 * day)}
	activityConfigs[act] = abierta
	t.Cleanup(func() { activityConfigs[act] = viejo })
	return abierta
}

// TestOraculo_PuzzleConnect_DiaDelCliente: el día de la actividad es el de
// Activity:getDayIndex, TimeMgr:DiffDay(inicio, ahora) + 1 con el ancla de
// días del servidor.
func TestOraculo_PuzzleConnect_DiaDelCliente(t *testing.T) {
	ancla := float64(mondayReference())
	cliente := func(inicio, ahora int64) int {
		return int(math.Floor((float64(ahora)-ancla)/86400)-math.Floor((float64(inicio)-ancla)/86400)) + 1
	}
	// un inicio a mitad del día: el día cambia a medianoche, no 24 h después
	inicio := startOfDay(time.Now()).Add(-3*day + 5*time.Hour)
	config := activityConfig{Time: gamedata.Window{Start: inicio, End: inicio.Add(20 * day)}}
	for _, dt := range []time.Duration{0, time.Second, 18*time.Hour + 59*time.Minute, 19 * time.Hour, 20 * time.Hour, day, day + 20*time.Hour, 6*day + 5*time.Hour} {
		ahora := inicio.Add(dt)
		if got, want := activityDayIndex(config, ahora), cliente(inicio.Unix(), ahora.Unix()); got != want {
			t.Errorf("%v después del inicio: día %d, el cliente dice %d", dt, got, want)
		}
	}
}

// TestOraculo_PuzzleConnect_Pasos: los tres pasos de un pedido como los
// cuenta el cliente (GetPuzzleActivityState) y su orden (setActivity: el
// pedido n el día n y con el n - 1 completo): entregar cobra los 200
// fragmentos, conectar da la pieza de equipo del pedido.
func TestOraculo_PuzzleConnect_Pasos(t *testing.T) {
	const act = 5691
	abrirMissLala(t, 1) // hoy es el día 2
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	enTx(t, game, c.ID, func(tx *Tx) error { return tx.AddResource(441, 1000) })
	paso := func(cmd, pedido uint32) *protobuf.SC_11203 {
		cliente := clienteFalso(c.ID)
		if err := game.handleActivityOperation(cliente, &protobuf.CS_11202{ActivityId: proto.Uint32(act), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(pedido)}); err != nil {
			t.Fatal(err)
		}
		return primero[*protobuf.SC_11203](t, cliente, 11203)
	}
	if r := paso(2, 1); r.GetResult() == 0 {
		t.Error("armó el pedido 1 sin entregar los fragmentos")
	}
	if r := paso(1, 2); r.GetResult() == 0 {
		t.Error("entregó el pedido 2 sin completar el 1")
	}
	if r := paso(1, 1); r.GetResult() != 0 {
		t.Fatalf("entregar el 1: result %d", r.GetResult())
	}
	if r := paso(1, 1); r.GetResult() == 0 {
		t.Error("entregó el pedido 1 dos veces")
	}
	if r := paso(2, 1); r.GetResult() != 0 {
		t.Fatalf("armar el 1: result %d", r.GetResult())
	}
	conectar := paso(3, 1)
	if conectar.GetResult() != 0 || len(conectar.GetAwardList()) != 1 || conectar.GetAwardList()[0].GetType() != dropTypeEquip || conectar.GetAwardList()[0].GetId() != 150440 {
		t.Fatalf("conectar el 1: result %d premios %v (el equipo 150440)", conectar.GetResult(), conectar.GetAwardList())
	}
	if r := paso(3, 1); r.GetResult() == 0 {
		t.Error("conectó el pedido 1 dos veces")
	}
	if r := paso(1, 2); r.GetResult() != 0 {
		t.Fatalf("entregar el 2 (día 2, el 1 completo): result %d", r.GetResult())
	}
	paso(2, 2)
	paso(3, 2)
	// alcanzan los fragmentos y el 2 está completo: solo falta su día
	if r := paso(1, 3); r.GetResult() == 0 {
		t.Error("entregó el pedido 3 el día 2")
	}

	lista, err := game.activityList(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	for _, info := range lista.GetActivityList() {
		if info.GetId() != act {
			continue
		}
		if !slices.Equal(info.GetData1List(), []uint32{1, 2}) || !slices.Equal(info.GetData2List(), []uint32{1, 2}) || !slices.Equal(info.GetData3List(), []uint32{1, 2}) {
			t.Errorf("SC_11200: data1_list %v data2_list %v data3_list %v (1 y 2 en las tres)", info.GetData1List(), info.GetData2List(), info.GetData3List())
		}
	}
	if fragmentos := recursos(t, game, c.ID)[441]; fragmentos != 600 {
		t.Errorf("fragmentos %d (1000 - 2 × 200)", fragmentos)
	}
}
