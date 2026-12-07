//go:build !core

package game

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestMotor_TareasCobradasDeOtraActividad: "Unlock all the clues" (21656,
// sub_type 90, en 5875) nombra las 105 pistas de 5877. El servidor solo
// contaba las cobradas en la misma actividad, así que quedaba en 0 aunque se
// cobraran pistas. Ahora cuenta las cobradas en
// cualquiera.
func TestMotor_TareasCobradasDeOtraActividad(t *testing.T) {
	const (
		pistas  = 5877
		resumen = 5875
		pista   = 21501 // "Clear any stage" 2 veces
		todas   = 21656 // "Unlock all the clues"
	)
	rot := rotacionCon(t, pistas)
	if rot == "" {
		t.Skip("ninguna rotación abre 5877")
	}
	if !conRotacionActiva(t, rot) {
		return
	}
	ctx := t.Context()
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, time.Now())
	if err := game.DB.Queries.SetActivityTaskProgress(ctx, db.SetActivityTaskProgressParams{CommanderID: c.ID, ActID: pistas, TaskID: pista, Progress: 2}); err != nil {
		t.Fatal(err)
	}
	client := clienteFalso(c.ID)
	if err := game.handleSubmitActivityTasks(client, &protobuf.CS_20205{ActId: proto.Uint32(pistas), TaskIds: []uint32{pista}}); err != nil {
		t.Fatal(err)
	}
	if r := primero[*protobuf.SC_20206](t, client, 20206).GetResult(); r != 0 {
		t.Fatalf("cobrar la pista %d: result %d", pista, r)
	}
	activities, err := game.activityTaskLists(ctx, game.DB.Queries, c.ID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, activity := range activities {
		if activity.id != resumen {
			continue
		}
		for _, task := range activity.tasks {
			if task.taskID == todas {
				if task.progress != 1 {
					t.Errorf("'Unlock all the clues' (%d): progreso %d con una pista cobrada", todas, task.progress)
				}
				return
			}
		}
	}
	t.Fatalf("%d no está entre las tareas abiertas de %d", todas, resumen)
}
