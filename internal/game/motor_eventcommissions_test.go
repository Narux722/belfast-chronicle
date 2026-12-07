package game

// Las comisiones del evento (tipo 76).

import (
	"context"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// abrirComisiones abre 50801 desde el comienzo de ayer: hoy es su día 2
// (la comisión 50005, cuatro naves, 360 de EXP).
func abrirComisiones(t *testing.T) activityConfig {
	t.Helper()
	const act = 50801
	viejo, existia := activityConfigs[act]
	if !existia || viejo.Type != activityTypeCollectionEvent {
		t.Fatalf("50801: %+v, el cliente dice tipo 76", viejo)
	}
	abierta := viejo
	abierta.Time = gamedata.Window{Start: startOfDay(time.Now()).Add(-day), End: time.Now().Add(20 * day)}
	activityConfigs[act] = abierta
	t.Cleanup(func() { activityConfigs[act] = viejo })
	return abierta
}

func operarComision(t *testing.T, game *Game, commanderID, cmd, id uint32, naves []uint32) *protobuf.SC_11203 {
	t.Helper()
	cliente := clienteFalso(commanderID)
	if err := game.handleActivityOperation(cliente, &protobuf.CS_11202{ActivityId: proto.Uint32(50801), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(id), ArgList: naves}); err != nil {
		t.Fatal(err)
	}
	return primero[*protobuf.SC_11203](t, cliente, 11203)
}

func navesNuevas(t *testing.T, game *Game, commanderID uint32, n int) []uint32 {
	t.Helper()
	var ids []uint32
	enTx(t, game, commanderID, func(tx *Tx) error {
		for range n {
			ship, err := tx.AddShip(101031)
			if err != nil {
				return err
			}
			ids = append(ids, ship.GetId())
		}
		return nil
	})
	return ids
}

// TestOraculo_ComisionesEvento: la página ofrece la comisión de su día
// (getDayIndex desde data1, que es el comienzo de la actividad) y una sola a
// la vez; pide las naves de la comisión (CanJoinEvent); entregarla con el
// tiempo cumplido da su EXP (number[1]), el gran éxito (number[2]) y sus
// premios, y la suma a data1_list: ese día no vuelve; abandonar libera.
func TestOraculo_ComisionesEvento(t *testing.T) {
	config := abrirComisiones(t)
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	lista, err := game.activityList(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	for _, info := range lista.GetActivityList() {
		if info.GetId() == 50801 && info.GetData1() != uint32(config.Time.Start.Unix()) {
			t.Errorf("data1 %d, tiene que ser el comienzo %d (getDayIndex)", info.GetData1(), config.Time.Start.Unix())
		}
	}
	naves := navesNuevas(t, game, c.ID, 4)
	if r := operarComision(t, game, c.ID, 1, 50001, naves); r.GetResult() == 0 {
		t.Error("se unió a la comisión del día 1 en el día 2")
	}
	if r := operarComision(t, game, c.ID, 1, 50005, naves[:3]); r.GetResult() == 0 {
		t.Error("se unió con tres naves (pide cuatro)")
	}
	if r := operarComision(t, game, c.ID, 1, 50005, naves); r.GetResult() != 0 {
		t.Fatalf("unirse a 50005: result %d", r.GetResult())
	}
	if r := operarComision(t, game, c.ID, 1, 50005, naves); r.GetResult() == 0 {
		t.Error("se unió con una en curso")
	}
	lista, _ = game.activityList(context.Background(), c)
	for _, info := range lista.GetActivityList() {
		if info.GetId() == 50801 && (len(info.GetCollectionList()) != 1 || !slices.Equal(info.GetCollectionList()[0].GetShipIdList(), naves)) {
			t.Errorf("SC_11200 collection_list %v (la de 50005 con sus naves)", info.GetCollectionList())
		}
	}
	enTx(t, game, c.ID, func(tx *Tx) error {
		return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, 50801, eventCommissionRun, 2, uint32(time.Now().Add(time.Hour).Unix()))
	})
	if r := operarComision(t, game, c.ID, 2, 50005, nil); r.GetResult() == 0 {
		t.Error("entregó antes de tiempo")
	}
	enTx(t, game, c.ID, func(tx *Tx) error {
		return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, 50801, eventCommissionRun, 2, uint32(time.Now().Add(-time.Second).Unix()))
	})
	fin := operarComision(t, game, c.ID, 2, 50005, nil)
	if fin.GetResult() != 0 || len(fin.GetNumber()) != 2 || fin.GetNumber()[0] != 360 || len(fin.GetAwardList()) == 0 {
		t.Fatalf("entregar: result %d number %v premios %v (360 de EXP y premios)", fin.GetResult(), fin.GetNumber(), fin.GetAwardList())
	}
	state, err := activityState(context.Background(), game.DB.Queries, c.ID, config)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(state.Data1List, []uint32{50005}) {
		t.Errorf("data1_list %v ([50005])", state.Data1List)
	}
	if r := operarComision(t, game, c.ID, 1, 50005, naves); r.GetResult() == 0 {
		t.Error("se unió otra vez a la del día terminada")
	}

	otro := nuevoComandante(t, game.DB, diaTienda)
	suyas := navesNuevas(t, game, otro.ID, 4)
	if r := operarComision(t, game, otro.ID, 1, 50005, suyas); r.GetResult() != 0 {
		t.Fatalf("unirse (otro comandante): result %d", r.GetResult())
	}
	// terminada, no se abandona: se entrega
	enTx(t, game, otro.ID, func(tx *Tx) error {
		return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, 50801, eventCommissionRun, 2, uint32(time.Now().Add(-time.Second).Unix()))
	})
	if r := operarComision(t, game, otro.ID, 3, 50005, nil); r.GetResult() == 0 {
		t.Error("abandonó una comisión terminada")
	}
	enTx(t, game, otro.ID, func(tx *Tx) error {
		return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, 50801, eventCommissionRun, 2, uint32(time.Now().Add(time.Hour).Unix()))
	})
	if r := operarComision(t, game, otro.ID, 3, 50005, nil); r.GetResult() != 0 {
		t.Fatalf("abandonar: result %d", r.GetResult())
	}
	if r := operarComision(t, game, otro.ID, 3, 50005, nil); r.GetResult() == 0 {
		t.Error("abandonó una que ya no estaba en curso")
	}
}
