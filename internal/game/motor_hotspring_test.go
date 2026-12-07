package game

// Las aguas termales del evento (tipo 91).

import (
	"context"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// abrirTermas abre 6030 durante la prueba.
func abrirTermas(t *testing.T) activityConfig {
	t.Helper()
	const act = 6030
	viejo, existia := activityConfigs[act]
	if !existia || viejo.Type != activityTypeHotSpring {
		t.Fatalf("6030: %+v, el cliente dice tipo 91", viejo)
	}
	abierta := viejo
	abierta.Time = gamedata.Window{Always: true}
	activityConfigs[act] = abierta
	t.Cleanup(func() { activityConfigs[act] = viejo })
	return abierta
}

// operarTermas manda un CS_11202 a las termas y devuelve el result.
func operarTermas(t *testing.T, game *Game, commanderID, cmd uint32, lugares ...[2]uint32) uint32 {
	t.Helper()
	req := &protobuf.CS_11202{ActivityId: proto.Uint32(6030), Cmd: proto.Uint32(cmd)}
	for _, l := range lugares {
		req.Kvargs1 = append(req.Kvargs1, &protobuf.KVDATA{Key: proto.Uint32(l[0]), Value: proto.Uint32(l[1])})
	}
	cliente := clienteFalso(commanderID)
	if err := game.handleActivityOperation(cliente, req); err != nil {
		t.Fatal(err)
	}
	return primero[*protobuf.SC_11203](t, cliente, 11203).GetResult()
}

func termasDe(t *testing.T, game *Game, commanderID uint32, config activityConfig) db.CommanderActivity {
	t.Helper()
	state, err := activityState(context.Background(), game.DB.Queries, commanderID, config)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

// TestOraculo_Termas_Abrir: abrir un lugar es AddSlotCount
// (springactivity.lua): data1 + 1 y data2 menos el costo
// (config_data[1][2], 1), hasta los 4 de config_data[1][3]; sin monedas, no.
func TestOraculo_Termas_Abrir(t *testing.T) {
	config := abrirTermas(t)
	if r := hotSpringRulesOf(config); r.cost != 1 || r.openable != 4 || r.first != 6 {
		t.Fatalf("config_data de 6030: %+v, el cliente dice costo 1, 4 lugares más, 6 primeros", r)
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	if r := operarTermas(t, game, c.ID, 1); r == 0 {
		t.Error("abrió un lugar sin monedas")
	}
	enTx(t, game, c.ID, func(tx *Tx) error {
		state := termasDe(t, game, c.ID, config)
		state.Data2 = 5
		return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
	})
	for i := range 4 {
		if r := operarTermas(t, game, c.ID, 1); r != 0 {
			t.Fatalf("abrir el lugar %d: result %d", i+1, r)
		}
	}
	if r := operarTermas(t, game, c.ID, 1); r == 0 {
		t.Error("abrió un quinto lugar")
	}
	if s := termasDe(t, game, c.ID, config); s.Data1 != 4 || s.Data2 != 1 {
		t.Errorf("data1 %d data2 %d (4 lugares, 1 moneda)", s.Data1, s.Data2)
	}
}

// TestOraculo_Termas_Monedas: un drop del ítem virtual 24 de la pileta (Hot
// Springs Pass 65749, link_id 6030) suma a su data2 si está abierta
// (drop.lua); cerrada, queda como ítem virtual, como antes.
func TestOraculo_Termas_Monedas(t *testing.T) {
	if hotSpringCoins()[65749] != 6030 {
		t.Fatalf("65749: %d, el cliente dice link_id 6030 (virtual_type 24)", hotSpringCoins()[65749])
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	enTx(t, game, c.ID, func(tx *Tx) error { return tx.grantDrops(configDrops([][]uint32{{dropTypeVItem, 65749, 2}})) })
	config := abrirTermas(t)
	enTx(t, game, c.ID, func(tx *Tx) error { return tx.grantDrops(configDrops([][]uint32{{dropTypeVItem, 65749, 3}})) })
	if s := termasDe(t, game, c.ID, config); s.Data2 != 3 {
		t.Errorf("data2 %d (las 3 que cayeron con la pileta abierta)", s.Data2)
	}
}

// TestMotor_Termas_Naves: poner naves en lugares abiertos (kvargs1), una
// nave en un solo lugar, solo naves propias y no prestadas; sacar (0)
// siempre vale; una nave que ya no está sale de su lugar al entrar.
func TestMotor_Termas_Naves(t *testing.T) {
	config := abrirTermas(t)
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
	if r := operarTermas(t, game, c.ID, 2, [2]uint32{1, a.GetId()}, [2]uint32{2, b.GetId()}); r != 0 {
		t.Fatalf("poner dos naves: result %d", r)
	}
	if r := operarTermas(t, game, c.ID, 2, [2]uint32{3, a.GetId()}); r == 0 {
		t.Error("puso la misma nave en dos lugares")
	}
	if r := operarTermas(t, game, c.ID, 2, [2]uint32{7, b.GetId()}); r == 0 {
		t.Error("usó el lugar 7 con 6 abiertos")
	}
	if r := operarTermas(t, game, c.ID, 2, [2]uint32{3, 999999}); r == 0 {
		t.Error("puso una nave que no es del comandante")
	}
	npcLoans.Store([2]uint32{c.ID, b.GetId()}, uint32(50832))
	defer npcLoans.Delete([2]uint32{c.ID, b.GetId()})
	if r := operarTermas(t, game, c.ID, 2, [2]uint32{2, 0}, [2]uint32{3, b.GetId()}); r == 0 {
		t.Error("puso una nave prestada")
	}
	npcLoans.Delete([2]uint32{c.ID, b.GetId()})
	if r := operarTermas(t, game, c.ID, 2, [2]uint32{2, 0}); r != 0 {
		t.Errorf("sacar: result %d", r)
	}
	if s := termasDe(t, game, c.ID, config); len(s.Data1List) < 2 || s.Data1List[0] != a.GetId() || s.Data1List[1] != 0 {
		t.Errorf("data1_list %v (%d en el 1, el 2 vacío)", s.Data1List, a.GetId())
	}
	enTx(t, game, c.ID, func(tx *Tx) error { return tx.removeShip(a.GetId()) })
	lista, err := game.activityList(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	for _, info := range lista.GetActivityList() {
		if info.GetId() == 6030 && len(info.GetData1List()) > 0 && info.GetData1List()[0] != 0 {
			t.Errorf("la nave retirada sigue en el lugar 1: %v", info.GetData1List())
		}
	}
}
