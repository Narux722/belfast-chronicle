package game

// Ayudas de las pruebas del motor que corren también en el core.

import (
	"context"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// abrirActividad abre una actividad durante la prueba y comprueba su tipo.
func abrirActividad(t *testing.T, id, tipo uint32) activityConfig {
	t.Helper()
	vieja, existia := activityConfigs[id]
	if !existia || vieja.Type != tipo {
		t.Fatalf("%d: %+v, el cliente dice tipo %d", id, vieja.Type, tipo)
	}
	abierta := vieja
	abierta.Time = gamedata.Window{Always: true}
	activityConfigs[id] = abierta
	t.Cleanup(func() { activityConfigs[id] = vieja })
	return abierta
}

// operar manda un CS_11202 y devuelve la respuesta.
func operar(t *testing.T, game *Game, commanderID uint32, req *protobuf.CS_11202) *protobuf.SC_11203 {
	t.Helper()
	cliente := clienteFalso(commanderID)
	if err := game.handleActivityOperation(cliente, req); err != nil {
		t.Fatal(err)
	}
	return primero[*protobuf.SC_11203](t, cliente, 11203)
}

func estadoDe(t *testing.T, game *Game, commanderID uint32, config activityConfig) db.CommanderActivity {
	t.Helper()
	state, err := activityState(context.Background(), game.DB.Queries, commanderID, config)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

// abrirDesde abre una actividad con su inicio hace dias-1 días (el día n del
// evento: Activity:getDayIndex).
func abrirDesde(t *testing.T, id, tipo uint32, dia int) activityConfig {
	t.Helper()
	vieja, existia := activityConfigs[id]
	if !existia || vieja.Type != tipo {
		t.Fatalf("%d: tipo %d, el cliente dice %d", id, vieja.Type, tipo)
	}
	abierta := vieja
	ahora := time.Now()
	abierta.Time = gamedata.Window{Start: ahora.AddDate(0, 0, -(dia - 1)), End: ahora.AddDate(0, 1, 0)}
	activityConfigs[id] = abierta
	t.Cleanup(func() { activityConfigs[id] = vieja })
	return abierta
}

// abrirTareas abre una actividad de tareas (tipo 13) tambien en la lista de
// actividades de tareas, que se arma al cargar los datos.
func abrirTareas(t *testing.T, id uint32) activityConfig {
	t.Helper()
	config := abrirActividad(t, id, activityConfigs[id].Type)
	for i, vieja := range taskActivities {
		if vieja.ID == id {
			taskActivities[i].Time = config.Time
			t.Cleanup(func() { taskActivities[i].Time = vieja.Time })
			return config
		}
	}
	t.Fatalf("%d no es una actividad de tareas", id)
	return config
}

// operacion manda un CS_13103 con un cliente nuevo y da su SC_13104.
func operacion(t *testing.T, game *Game, commanderID uint32, req *protobuf.CS_13103) *protobuf.SC_13104 {
	t.Helper()
	client := clienteFalso(commanderID)
	if err := game.handleChapterOp(client, req); err != nil {
		t.Fatal(err)
	}
	return primero[*protobuf.SC_13104](t, client, 13104)
}

// salidaDePrueba sale a la etapa con una flota de las naves dadas (plantillas)
// y devuelve el juego, el comandante y los id de las naves.
func salidaDePrueba(t *testing.T, etapa uint32, plantillas []uint32, gemas uint32) (*Game, uint32, []uint32) {
	t.Helper()
	// la salida es la de las tablas: nada registrado encima manda la etapa al
	// modo limpieza
	t.Cleanup(extDefaults["oldEventBossLoopExt"]())
	t.Cleanup(extDefaults["oldEventBossForceLoopExt"]())
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, fecha(2026, 12, 2, 12, 0))
	var flota []uint32
	enTx(t, game, c.ID, func(tx *Tx) error {
		for _, plantilla := range plantillas {
			ship, err := tx.AddShip(plantilla)
			if err != nil {
				return err
			}
			flota = append(flota, ship.GetId())
		}
		if err := tx.AddResource(ResourceGem, gemas); err != nil {
			return err
		}
		return tx.AddResource(ResourceOil, 5000)
	})
	client := clienteFalso(c.ID)
	salida := &protobuf.CS_13101{Id: proto.Uint32(etapa), Fleet: &protobuf.FLEET_INFO{
		Id:       proto.Uint32(1),
		MainTeam: []*protobuf.TEAM_INFO{{Id: proto.Uint32(1), ShipList: flota}},
	}}
	if err := game.handleTracking13101(client, salida); err != nil {
		t.Fatal(err)
	}
	if r := primero[*protobuf.SC_13102](t, client, 13102); r.GetResult() != 0 {
		t.Fatalf("salida a %d rechazada: %d", etapa, r.GetResult())
	}
	return game, c.ID, flota
}
