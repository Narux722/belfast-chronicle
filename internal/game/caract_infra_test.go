//go:build !core

package game

// Pruebas de humo de la infraestructura.

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// La carga de datos se hace una vez y tarda poco (acepta: menos de un minuto).
func TestCaract_Infra_CargaDatos(t *testing.T) {
	t.Logf("loadGameData: %v", cargaDatos)
	if cargaDatos > time.Minute {
		t.Fatalf("loadGameData tardó %v", cargaDatos)
	}
}

// Un comandante nuevo recibe un recurso por grantDrops y se lee de la base.
func TestCaract_Infra_ComandanteYRecurso(t *testing.T) {
	game := nuevoJuego(t)
	commander := nuevoComandante(t, game.DB, fecha(2026, 12, 1, 12, 0))
	leer := func() map[uint32]uint32 {
		rows, err := game.DB.ListResources(context.Background(), commander.ID)
		if err != nil {
			t.Fatal(err)
		}
		m := map[uint32]uint32{}
		for _, r := range rows {
			m[r.ResourceID] = r.Amount
		}
		return m
	}
	antes := leer()
	// el comandante nuevo trae lo de new_commander.json (petróleo 500)
	if antes[ResourceOil] != 500 {
		t.Errorf("petróleo inicial %d, se esperaba 500 (new_commander.json)", antes[ResourceOil])
	}
	enTx(t, game, commander.ID, func(tx *Tx) error {
		return tx.grantDrops([]*protobuf.DROPINFO{{Type: proto.Uint32(dropTypeResource), Id: proto.Uint32(ResourceOil), Number: proto.Uint32(123)}})
	})
	if d := leer()[ResourceOil] - antes[ResourceOil]; d != 123 {
		t.Fatalf("grantDrops sumó %d de petróleo, se esperaba 123", d)
	}
}

// El cliente falso captura la respuesta de un handler (CS_11501 -> SC_11502).
func TestCaract_Infra_ClienteFalso(t *testing.T) {
	game := nuevoJuego(t)
	commander := nuevoComandante(t, game.DB, fecha(2026, 12, 1, 12, 0))
	client := clienteFalso(commander.ID)
	if err := game.handleCharge(client, &protobuf.CS_11501{ShopId: proto.Uint32(1)}); err != nil {
		t.Fatal(err)
	}
	reply := primero[*protobuf.SC_11502](t, client, 11502)
	if reply.GetResult() != 5002 {
		t.Fatalf("SC_11502 result %d", reply.GetResult())
	}
}

// Una tabla del cliente se lee directo y coincide con la del motor
// (ship_level, que se sabe igual).
func TestCaract_Infra_TablaCliente(t *testing.T) {
	cliente := tablaCliente(t, "ship_level")
	motor := tablaMotor(t, "ship_level")
	if len(cliente) == 0 || len(cliente) != len(motor) {
		t.Fatalf("filas: cliente %d, motor %d", len(cliente), len(motor))
	}
	if d := diferenciasFilas(motor, cliente, 10); len(d) > 0 {
		t.Fatalf("ship_level distinta del cliente:\n%v", d)
	}
}

// conConfig cambia un JSON de server\ en la copia y lo devuelve al terminar.
func TestCaract_Infra_ConConfig(t *testing.T) {
	antes := len(fastTimers.rules)
	if antes == 0 {
		t.Fatal("fast_timers.json real sin reglas: la prueba no sirve")
	}
	t.Run("apagado", func(t *testing.T) {
		if err := conConfig(t, "fast_timers.json", texto(`{"enabled": false}`), loadFastTimers); err != nil {
			t.Fatal(err)
		}
		if len(fastTimers.rules) != 0 {
			t.Fatalf("fast_timers apagado sigue con %d reglas", len(fastTimers.rules))
		}
	})
	if len(fastTimers.rules) != antes {
		t.Fatalf("fast_timers no volvió: %d reglas, antes %d", len(fastTimers.rules), antes)
	}
}

// enProcesoAparte corre la prueba en otro proceso con sus JSON desde el
// arranque: lo que se lee una sola vez (sync.OnceValue) los ve.
func TestCaract_Infra_ProcesoAparte(t *testing.T) {
	if !enProcesoAparte(t, map[string]*string{"chapter_stars.json": texto(`{"enabled": true, "all_stars_on_win": false}`)}) {
		return
	}
	if allStarsOnWin() {
		t.Fatal("all_stars_on_win sigue encendido en el otro proceso")
	}
}
