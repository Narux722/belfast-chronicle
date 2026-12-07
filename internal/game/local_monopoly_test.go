//go:build !core

package game

// La capa local_monopoly.go.

import (
	"context"
	"slices"
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestLocal_Monopoly_Capa: con monopoly.json la tirada sale pareja de 1 a 6,
// una casilla de oro de r13 tiene uno de sus tres eventos de oro, el drop
// del evento 701 da los 100 de oro de su historia y la primera vuelta de r02
// da el oro de la salida, el mueble Dyna Wing y 150 Arclight Crystal;
// apagada, el tablero no tira y las casillas no tienen eventos.
func TestLocal_Monopoly_Capa(t *testing.T) {
	t.Run("prendida", func(t *testing.T) {
		vistas := map[uint32]bool{}
		for range 600 {
			tirada, ok := localMonopolyRoll()
			if !ok || tirada < 1 || tirada > 6 {
				t.Fatalf("tirada %d %v", tirada, ok)
			}
			vistas[tirada] = true
		}
		if len(vistas) != 6 {
			t.Errorf("en 600 tiradas salieron %v", vistas)
		}
		for range 50 {
			if e := localMonopolyEvent(9, "icon_2"); !slices.Contains([]uint32{701, 702, 703}, e) {
				t.Fatalf("casilla de oro de r13: evento %d", e)
			}
		}
		if e := localMonopolyEvent(9, "icon_0"); e != 0 {
			t.Errorf("la salida de r13 tiene el evento %d", e)
		}
		if d := localMonopolyDrops(910553); len(d) != 1 || d[0].GetType() != dropTypeResource || d[0].GetId() != 1 || d[0].GetNumber() != 100 {
			t.Errorf("drop 910553 (evento 701, 'You received 100 Coins!'): %v", d)
		}
		vuelta := localMonopolyStart(5, 1)
		want := []*protobuf.DROPINFO{dropInfo(1, 1, 100), dropInfo(5, 84180, 1), dropInfo(1, 359, 150)}
		if len(vuelta) != len(want) {
			t.Fatalf("vuelta 1 de r02: %v", vuelta)
		}
		for i := range want {
			if vuelta[i].GetType() != want[i].GetType() || vuelta[i].GetId() != want[i].GetId() || vuelta[i].GetNumber() != want[i].GetNumber() {
				t.Errorf("vuelta 1 de r02: %v, se esperaba %v", vuelta, want)
				break
			}
		}
	})
	t.Run("apagada", func(t *testing.T) {
		if !enProcesoAparte(t, map[string]*string{"monopoly.json": texto(`{"enabled": false, "roll": [1, 6]}`)}) {
			return
		}
		if _, ok := localMonopolyRoll(); ok {
			t.Error("tiró apagada")
		}
		if e := localMonopolyEvent(9, "icon_2"); e != 0 {
			t.Errorf("apagada, la casilla tiene el evento %d", e)
		}
		const act = 51111
		abrirTablero(t, act)
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, diaTienda)
		if r := operarTablero(t, game, c.ID, act, 1, 0); r.GetResult() == 0 {
			t.Error("el tablero tiró con la capa apagada")
		}
	})
}

// TestMotor_Monopoly_Tablero: el tablero de r13 (51111, config 9) de punta
// a punta: el estado de un comandante nuevo (casilla 1, vuelta 1, las
// listas que la página indexa), elegir nave (una sola vez hasta elegir las
// tres), tirar (1 a 6, una tirada menos), caminar y activar el evento de la
// casilla, el premio de la vuelta 3 (2000 de oro, sum_lap_reward_show) y
// sin tiradas.
func TestMotor_Monopoly_Tablero(t *testing.T) {
	const act = 51111
	config := abrirTablero(t, act)
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)

	lista, err := game.activityList(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	var info *protobuf.ACTIVITYINFO
	for _, a := range lista.GetActivityList() {
		if a.GetId() == act {
			info = a
		}
	}
	if info == nil {
		t.Fatal("51111 no está en SC_11200")
	}
	if info.GetData2() != 1 || !slices.Equal(info.GetData1List(), []uint32{0, 0, 1, 0, 0, 0}) || len(info.GetData2List()) != 3 || info.GetData1() != uint32(config.Time.Start.Unix()) {
		t.Errorf("comandante nuevo: data1 %d data2 %d data1_list %v data2_list %v", info.GetData1(), info.GetData2(), info.GetData1List(), info.GetData2List())
	}

	if r := operarTablero(t, game, c.ID, act, 6, 99999); r.GetResult() == 0 {
		t.Error("eligió una nave que no es del tablero")
	}
	if r := operarTablero(t, game, c.ID, act, 6, 10720); r.GetResult() != 0 {
		t.Fatalf("elegir 10720: result %d", r.GetResult())
	}
	if r := operarTablero(t, game, c.ID, act, 6, 10720); r.GetResult() == 0 {
		t.Error("eligió 10720 otra vez sin haber elegido las tres")
	}
	s := tableroDe(t, game, c.ID, config)
	if s.Data1List[monopolyShip] != 10720 || !slices.Equal(s.picked, []uint32{10720}) {
		t.Errorf("tras elegir: data1_list %v data3_list %v", s.Data1List, s.picked)
	}

	if r := operarTablero(t, game, c.ID, act, 2, 0); r.GetResult() == 0 {
		t.Error("caminó sin tirar")
	}
	tirada := operarTablero(t, game, c.ID, act, 1, 0)
	if tirada.GetResult() != 0 || len(tirada.GetNumber()) < 1 || tirada.GetNumber()[0] < 1 || tirada.GetNumber()[0] > 6 {
		t.Fatalf("tirar: result %d number %v", tirada.GetResult(), tirada.GetNumber())
	}
	paso := tirada.GetNumber()[0]
	if r := operarTablero(t, game, c.ID, act, 1, 0); r.GetResult() == 0 {
		t.Error("tiró otra vez con pasos pendientes")
	}
	mover := operarTablero(t, game, c.ID, act, 2, 0)
	number := mover.GetNumber()
	if mover.GetResult() != 0 || len(number) != 2+int(paso) || number[0] != 0 || number[len(number)-1] != 1+paso {
		t.Fatalf("caminar %d: result %d number %v ([0, evento, 2..%d])", paso, mover.GetResult(), number, 1+paso)
	}
	tables, _ := monopolyTables()
	icon := tables.cells[7000+1+paso].Icon
	if evento := number[1]; !slices.Contains(monopolyLayer().Boards["9"].Cells[icon], evento) {
		t.Errorf("la casilla %d (%s) tiene el evento %d, que la capa no le da", 1+paso, icon, evento)
	}
	s = tableroDe(t, game, c.ID, config)
	if s.Data2 != 1+paso || s.Data3 != 0 || s.Data4 != number[1] || s.Data1List[monopolyUsedRolls] != 1 {
		t.Errorf("tras caminar: data2 %d data3 %d data4 %d data1_list %v", s.Data2, s.Data3, s.Data4, s.Data1List)
	}
	evento := tables.events[s.Data4]
	activar := operarTablero(t, game, c.ID, act, 3, 0)
	if activar.GetResult() != 0 {
		t.Fatalf("activar el evento %d: result %d", s.Data4, activar.GetResult())
	}
	if want := localMonopolyDrops(evento.Drop); !proto.Equal(&protobuf.SC_11203{AwardList: want}, &protobuf.SC_11203{AwardList: activar.GetAwardList()}) {
		if name, _ := evento.effect(); name == "" {
			t.Errorf("evento %d (drop %d): premios %v, la capa da %v", s.Data4, evento.Drop, activar.GetAwardList(), want)
		}
	}

	// la vuelta 3 cobrada por la página (gameset MONOPOLY_AWARD_LIST)
	enTx(t, game, c.ID, func(tx *Tx) error {
		s := tableroDe(t, game, c.ID, config)
		s.Data3, s.Data4, s.Data1List[monopolyLaps] = 0, 0, 4
		return tx.saveMonopoly(config, s)
	})
	if r := operarTablero(t, game, c.ID, act, 9, 6); r.GetResult() == 0 {
		t.Error("cobró la vuelta 6 con 3 vueltas")
	}
	vuelta := operarTablero(t, game, c.ID, act, 9, 3)
	if vuelta.GetResult() != 0 || len(vuelta.GetAwardList()) != 1 || vuelta.GetAwardList()[0].GetType() != dropTypeResource || vuelta.GetAwardList()[0].GetNumber() != 2000 {
		t.Errorf("vuelta 3: result %d premios %v (2000 de oro)", vuelta.GetResult(), vuelta.GetAwardList())
	}
	if r := operarTablero(t, game, c.ID, act, 9, 3); r.GetResult() == 0 {
		t.Error("cobró la vuelta 3 dos veces")
	}

	// sin tiradas
	enTx(t, game, c.ID, func(tx *Tx) error {
		s := tableroDe(t, game, c.ID, config)
		s.Data1List[monopolyUsedRolls] = 100
		return tx.saveMonopoly(config, s)
	})
	if r := operarTablero(t, game, c.ID, act, 1, 0); r.GetResult() == 0 {
		t.Error("tiró sin tiradas")
	}
}
