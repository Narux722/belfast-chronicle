package game

// La nave prestada del evento (tipo 15).

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// prestamoDePrueba abre 50832 (Musashi-chan, config_id 305171, del cliente)
// y la deja como estaba al terminar; npcLoans queda vacío.
func prestamoDePrueba(t *testing.T) activityConfig {
	t.Helper()
	const act = 50832
	viejo, existia := activityConfigs[act]
	if !existia || viejo.Type != activityTypeNpcCollection || viejo.ConfigID != 305171 {
		t.Fatalf("50832: %+v, el cliente dice tipo 15 y config_id 305171", viejo)
	}
	activityConfigs[act] = activityConfig{ID: act, Type: activityTypeNpcCollection, ConfigID: 305171, Time: gamedata.Window{Always: true}}
	t.Cleanup(func() {
		activityConfigs[act] = viejo
		npcLoans.Clear()
	})
	return activityConfigs[act]
}

// prestar manda el CS_11202 cmd 1 del juego y devuelve la respuesta y la
// nave nueva (SC_12042).
func prestar(t *testing.T, game *Game, commanderID uint32) (*protobuf.SC_11203, *protobuf.SHIPINFO) {
	t.Helper()
	cliente := clienteFalso(commanderID)
	if err := game.handleActivityOperation(cliente, &protobuf.CS_11202{ActivityId: proto.Uint32(50832), Cmd: proto.Uint32(1)}); err != nil {
		t.Fatal(err)
	}
	reply := primero[*protobuf.SC_11203](t, cliente, 11203)
	var nave *protobuf.SHIPINFO
	for _, e := range enviados(t, cliente) {
		if push, ok := e.Msg.(*protobuf.SC_12042); ok && len(push.GetShipList()) > 0 {
			nave = push.GetShipList()[0]
		}
	}
	return reply, nave
}

// navesDe cuenta las naves del comandante de una plantilla.
func navesDe(t *testing.T, game *Game, commanderID, template uint32) []db.Ship {
	t.Helper()
	ships, err := game.DB.ListShipsByCommander(t.Context(), commanderID)
	if err != nil {
		t.Fatal(err)
	}
	var out []db.Ship
	for _, s := range ships {
		if s.TemplateID == template {
			out = append(out, s)
		}
	}
	return out
}

// TestMotor_NPC_Prestamo: cmd 1 presta 305171 con activity_npc 50832 (en el
// SC_12042 y en todo SHIPINFO después), deja data1 1 y data2 la nave, y no
// presta dos veces [cliente: fetchnpcshipactivitycommand.lua, bayproxy.lua].
func TestMotor_NPC_Prestamo(t *testing.T) {
	config := prestamoDePrueba(t)
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	reply, nave := prestar(t, game, c.ID)
	if reply.GetResult() != 0 || len(reply.GetAwardList()) != 1 || reply.GetAwardList()[0].GetId() != 305171 {
		t.Fatalf("cmd 1: result %d, award_list %v", reply.GetResult(), reply.GetAwardList())
	}
	if nave == nil || nave.GetTemplateId() != 305171 || nave.GetActivityNpc() != 50832 {
		t.Fatalf("SC_12042: %v, se esperaba 305171 con activity_npc 50832", nave)
	}
	state, err := activityState(t.Context(), game.DB.Queries, c.ID, config)
	if err != nil {
		t.Fatal(err)
	}
	if state.Data1 != 1 || state.Data2 != nave.GetId() {
		t.Errorf("data1 %d data2 %d, el juego pone 1 y la nave %d", state.Data1, state.Data2, nave.GetId())
	}
	ships := navesDe(t, game, c.ID, 305171)
	if len(ships) != 1 || shipInfo(ships[0]).GetActivityNpc() != 50832 {
		t.Errorf("SHIPINFO de la prestada sin la marca: %v", ships)
	}
	if again, _ := prestar(t, game, c.ID); again.GetResult() == 0 || len(navesDe(t, game, c.ID, 305171)) != 1 {
		t.Error("prestó dos veces")
	}
}

// TestMotor_NPC_FinDelEvento: al entrar con el evento terminado, la prestada
// se va (y de las flotas); mientras corre, queda marcada.
func TestMotor_NPC_FinDelEvento(t *testing.T) {
	config := prestamoDePrueba(t)
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	_, nave := prestar(t, game, c.ID)
	npcLoans.Clear() // un reinicio del servidor: la marca se carga al entrar
	if err := game.syncNpcLoans(t.Context(), c.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	if npcLoanOf(c.ID, nave.GetId()) != 50832 {
		t.Fatal("al entrar con el evento abierto, la prestada no quedó marcada")
	}
	activityConfigs[config.ID] = activityConfig{ID: config.ID, Type: config.Type, ConfigID: config.ConfigID, Time: gamedata.Window{Start: time.Unix(1, 0), End: time.Unix(2, 0)}}
	if err := game.syncNpcLoans(t.Context(), c.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := navesDe(t, game, c.ID, 305171); len(got) != 0 || npcLoanOf(c.ID, nave.GetId()) != 0 {
		t.Errorf("con el evento terminado quedan %v (marca %d)", got, npcLoanOf(c.ID, nave.GetId()))
	}
}

// TestMotor_NPC_Regalo: el ítem virtual 17 de 50832 (66022) hace propia la
// prestada (sin otra copia); antes de un préstamo da la nave [cliente:
// drop.lua TransCase virtual_type 17].
func TestMotor_NPC_Regalo(t *testing.T) {
	if npcGiftItems()[66022] != 50832 {
		t.Fatalf("66022 -> %d, el cliente lo liga a 50832", npcGiftItems()[66022])
	}
	prestamoDePrueba(t)
	game := nuevoJuego(t)
	regalo := func(commanderID uint32) {
		enTx(t, game, commanderID, func(tx *Tx) error {
			return tx.grantDrops([]*protobuf.DROPINFO{{Type: proto.Uint32(dropTypeVItem), Id: proto.Uint32(66022), Number: proto.Uint32(1)}})
		})
	}
	c := nuevoComandante(t, game.DB, diaTienda)
	_, nave := prestar(t, game, c.ID)
	regalo(c.ID)
	ships := navesDe(t, game, c.ID, 305171)
	if len(ships) != 1 || ships[0].ID != nave.GetId() || shipInfo(ships[0]).GetActivityNpc() != 0 {
		t.Errorf("tras el regalo: %v (marca %d), se esperaba la misma nave, propia", ships, npcLoanOf(c.ID, nave.GetId()))
	}
	otro := nuevoComandante(t, game.DB, diaTienda)
	regalo(otro.ID)
	if ships := navesDe(t, game, otro.ID, 305171); len(ships) != 1 || shipInfo(ships[0]).GetActivityNpc() != 0 {
		t.Errorf("regalo sin préstamo: %v, se esperaba una nave propia", ships)
	}
}
