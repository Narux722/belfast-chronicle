package game

// Pruebas del motor y de la capa en Research Academy.

import (
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestMotor_Investigacion_PlanosDeLaActividad: con una actividad PR-Catchup
// (tipo 69) abierta, cobrar un proyecto da planos de su nave hasta
// obtain_max, y data1 lleva la cuenta, como la suma el cliente
// (finishtechnologycommand.lua: data1 + catchupact_list). Los datos son C:
// 51688 (Bayard) da el ítem 42065 (activity_template config_client.itemid)
// hasta 30 (activity_event_blueprint_catchup 38 obtain_max).
func TestMotor_Investigacion_PlanosDeLaActividad(t *testing.T) {
	acts := blueprintCatchupActs()
	bayard, ok := acts[51688]
	if !ok || bayard.item != 42065 || bayard.max != 30 {
		t.Fatalf("51688: %+v (ok %v), el cliente dice ítem 42065 y tope 30", bayard, ok)
	}
	// una actividad 69 abierta de prueba con los datos de 51688 (la real
	// está retirada por table_overrides.json)
	// sola: las de catch-up que la rotación activa tenga abiertas quedan
	// aparte mientras dura la prueba (el servidor atiende de a una)
	const id = 999069
	otras := map[uint32]blueprintCatchupAct{}
	for k, v := range acts {
		otras[k] = v
		delete(acts, k)
	}
	activityConfigs[id] = activityConfig{ID: id, Type: activityTypeBlueprintCatchup, Time: gamedata.Window{Always: true}}
	acts[id] = bayard
	defer func() {
		delete(activityConfigs, id)
		delete(acts, id)
		for k, v := range otras {
			acts[k] = v
		}
	}()
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	planos := func(units uint32) uint32 {
		var drops []*protobuf.DROPINFO
		enTx(t, game, c.ID, func(tx *Tx) (err error) {
			drops, err = tx.researchActivityCatchupDrop(units, time.Now())
			return err
		})
		n := uint32(0)
		for _, d := range drops {
			if d.GetType() != dropTypeItem || d.GetId() != 42065 {
				t.Fatalf("drop %v, el cliente espera el ítem 42065", d)
			}
			n += d.GetNumber()
		}
		return n
	}
	for i, caso := range []struct{ units, espera uint32 }{
		{0, 0},   // la capa apagada: ninguno
		{12, 12}, // 12
		{12, 12}, // 24
		{12, 6},  // el tope: 30
		{12, 0},  // lleno
	} {
		if got := planos(caso.units); got != caso.espera {
			t.Errorf("cobro %d (%d planos pedidos): %d, se esperaba %d", i, caso.units, got, caso.espera)
		}
	}
	state, err := activityState(t.Context(), game.DB.Queries, c.ID, activityConfigs[id])
	if err != nil {
		t.Fatal(err)
	}
	if state.Data1 != 30 {
		t.Errorf("data1 = %d, el juego cuenta 30", state.Data1)
	}
}
