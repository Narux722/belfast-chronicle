package game

// La nave prestada del evento (tipo 15).

import (
	"maps"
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

// grupoArchivado es la entrada del Archivo de un grupo, si está.
func grupoArchivado(t *testing.T, game *Game, commanderID, grupo uint32) (db.CommanderShipGroup, bool) {
	t.Helper()
	groups, err := game.DB.ListShipGroups(t.Context(), commanderID)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range groups {
		if g.GroupID == grupo {
			return g, true
		}
	}
	return db.CommanderShipGroup{}, false
}

// TestMotor_NPC_FueraDelArchivo: una nave prestada no entra al Archivo ni
// cuenta en lo que sale de él (la medalla de entradas, los puntos de Fleet
// Technology): ni al prestarla, ni al subir de nivel, ni al levantar el
// Archivo desde todas las naves después de un reinicio del servidor, que es
// lo primero que hace una entrada. Cuando pasa a ser propia entra con lo que
// alcanzó prestada y avisa la medalla de entradas [cliente: bayproxy.lua
// addShip y updateShip, sin flushCollection con isActivityNpc; drop.lua
// AddItemCase DROP_TYPE_OPERATION, con flushCollection después de
// unlockActivityNpc(0)].
func TestMotor_NPC_FueraDelArchivo(t *testing.T) {
	prestamoDePrueba(t)
	const grupo = 30517
	if shipGroup(305171) != grupo || !archiveGroups[grupo] {
		t.Fatalf("305171: grupo %d (en el Archivo: %v), se esperaba %d en el Archivo", shipGroup(305171), archiveGroups[shipGroup(305171)], grupo)
	}
	ctx := t.Context()
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	entradas := func() int64 {
		n, err := game.DB.CountShipGroups(ctx, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	antes := entradas()
	puntosAntes, err := techPoints(ctx, game.DB.Queries, c.ID)
	if err != nil {
		t.Fatal(err)
	}

	_, nave := prestar(t, game, c.ID)
	if nave == nil || nave.GetActivityNpc() != 50832 {
		t.Fatalf("la prestada sin su marca: %v", nave)
	}
	if _, esta := grupoArchivado(t, game, c.ID, grupo); esta || entradas() != antes {
		t.Fatalf("al prestarla el grupo %d entró al Archivo (%d entradas, había %d)", grupo, entradas(), antes)
	}

	// sube de nivel y de afinidad prestada, como la deja una batalla
	ship := navesDe(t, game, c.ID, 305171)[0]
	ship.Level, ship.Intimacy = 30, 6000
	enTx(t, game, c.ID, func(tx *Tx) error { return saveShipBattleState(ctx, tx.Queries, ship) })
	if _, esta := grupoArchivado(t, game, c.ID, grupo); esta {
		t.Fatal("una batalla metió a la prestada en el Archivo")
	}
	// un reinicio del servidor: lo que se guarda alcanza para dejarla afuera
	npcLoans.Clear()
	if err := raiseShipGroups(ctx, game.DB.Queries, c.ID); err != nil {
		t.Fatal(err)
	}
	if _, esta := grupoArchivado(t, game, c.ID, grupo); esta {
		t.Fatal("después de un reinicio, levantar el Archivo desde las naves metió a la prestada")
	}
	if npcLoanOf(c.ID, ship.ID) != 50832 {
		t.Error("levantar el Archivo no dejó marcada a la prestada")
	}
	puntos, err := techPoints(ctx, game.DB.Queries, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(puntos, puntosAntes) {
		t.Errorf("los puntos de Fleet Technology cambiaron con una nave prestada: %v, antes %v", puntos, puntosAntes)
	}
	// una edición del panel tampoco, aunque el comandante no haya entrado
	npcLoans.Clear()
	if _, err := game.AdminWrite(ctx, c.ID, func(tx *Tx) error {
		_, err := raiseShipGroup(ctx, tx.Queries, ship)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, esta := grupoArchivado(t, game, c.ID, grupo); esta {
		t.Fatal("una edición metió a la prestada en el Archivo")
	}

	// el regalo la hace propia: entra con el nivel que tiene
	tx, _ := enTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops([]*protobuf.DROPINFO{{Type: proto.Uint32(dropTypeVItem), Id: proto.Uint32(66022), Number: proto.Uint32(1)}})
	})
	entrada, esta := grupoArchivado(t, game, c.ID, grupo)
	if !esta || entrada.LvMax != 30 || entradas() != antes+1 {
		t.Fatalf("propia: entrada %+v (está: %v), %d entradas; se esperaba nivel 30 y una entrada más que %d", entrada, esta, entradas(), antes)
	}
	avisada := false
	for _, push := range tx.pushes {
		if medallas, ok := push.(*protobuf.SC_17002); ok {
			for _, info := range medallas.GetProgressList() {
				if info.GetProgress() == uint32(antes+1) {
					avisada = true
				}
			}
		}
	}
	if !avisada {
		t.Errorf("la entrada nueva no avisó la medalla de entradas del Archivo: %v", tx.pushes)
	}
}
