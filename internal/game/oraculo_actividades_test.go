package game

// Oráculos de actividades.

import (
	"sort"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestOraculo_Actividades_Cerrada: qué espera el juego cuando opera sobre una
// actividad que ya terminó (controller/command/activity/
// activityoperationcommand.lua, callback de 11203):
//   - en las construcciones (ACTIVITY_TYPE_BUILDSHIP_1 y NEWSERVER_BUILD),
//     result 1 muestra "activity_build_end_tip";
//   - en el resto, result 3 o 4 muestra "common_activity_end" ("This event
//     has already ended"); cualquier otro, "activity_op_error" con el código.
//
// El motor usa 3 (error_message 3, "Time Out.": la ventana de la actividad
// pasó). Antes respondía 1 en todos los casos.
func TestOraculo_Actividades_Cerrada(t *testing.T) {
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	now := time.Now()
	ids := make([]uint32, 0, len(activityConfigs))
	for id := range activityConfigs {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	var cerrada, construccion uint32
	for _, id := range ids {
		if _, open := openActivity(id, now); open {
			continue
		}
		if isActivityBuild(activityConfigs[id].Type) {
			if construccion == 0 {
				construccion = id
			}
		} else if cerrada == 0 {
			cerrada = id
		}
	}
	if cerrada == 0 || construccion == 0 {
		t.Fatalf("sin actividades cerradas para probar (%d, %d)", cerrada, construccion)
	}
	for _, caso := range []struct {
		id     uint32
		espera uint32
	}{
		{cerrada, 3},      // common_activity_end
		{construccion, 1}, // activity_build_end_tip
	} {
		client := clienteFalso(c.ID)
		req := &protobuf.CS_11202{ActivityId: proto.Uint32(caso.id), Cmd: proto.Uint32(1)}
		if err := game.handleActivityOperation(client, req); err != nil {
			t.Fatal(err)
		}
		r := primero[*protobuf.SC_11203](t, client, 11203)
		if r.GetResult() != caso.espera {
			t.Errorf("actividad %d (tipo %d) cerrada: result %d, el juego espera %d",
				caso.id, activityConfigs[caso.id].Type, r.GetResult(), caso.espera)
		}
	}
}
