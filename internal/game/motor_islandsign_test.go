package game

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestMotor_IslaFirmaAlEntrar: las tareas de la firma
// de la isla (activity_const.ISLAND_SIGN_ID) se le muestran al juego en 0
// mientras no se cobran, aunque las entradas a la isla las hayan contado (la
// página solo manda las que no están cumplidas), y el envío de la página las
// cobra debajo de su meta.
func TestMotor_IslaFirmaAlEntrar(t *testing.T) {
	act := islandSignActivity()
	if act != 7503 {
		t.Errorf("ISLAND_SIGN_ID: %d, el cliente 9.3.397 dice 7503", act)
	}
	game := nuevoJuego(t)
	ahora := time.Now()
	com := nuevoComandante(t, game.DB, ahora)
	ctx := context.Background()
	lista := func() *protobuf.ACT_TASK_INIT_LIST {
		msg, err := game.activityTasksList(ctx, game.DB.Queries, com.ID, ahora)
		if err != nil {
			t.Fatal(err)
		}
		for _, info := range msg.GetInfo() {
			if info.GetActId() == act {
				return info
			}
		}
		return nil
	}
	info := lista()
	if info == nil || len(info.GetTasks()) == 0 {
		t.Skipf("la firma de la isla %d no está abierta con tareas", act)
	}
	var ids []uint32
	for _, task := range info.GetTasks() {
		ids = append(ids, task.GetId())
		// lo que el contador de entradas a la isla dejó en la base
		if err := game.DB.SetActivityTaskProgress(ctx, db.SetActivityTaskProgressParams{CommanderID: com.ID, ActID: act, TaskID: task.GetId(), Progress: 2}); err != nil {
			t.Fatal(err)
		}
	}
	for _, task := range lista().GetTasks() {
		if task.GetProgress() != 0 {
			t.Errorf("tarea %d mostrada con progreso %d: la página no la mandaría", task.GetId(), task.GetProgress())
		}
	}
	cliente := clienteFalso(com.ID)
	if err := game.handleSubmitActivityTasks(cliente, &protobuf.CS_20205{ActId: proto.Uint32(act), TaskIds: ids}); err != nil {
		t.Fatal(err)
	}
	if r := primero[*protobuf.SC_20206](t, cliente, 20206); r.GetResult() != 0 || len(r.GetAwardList()) == 0 {
		t.Fatalf("envío de la página: resultado %d, %d premios", r.GetResult(), len(r.GetAwardList()))
	}
	despues := lista()
	for _, id := range ids {
		if !slices.Contains(despues.GetFinishIds(), id) {
			t.Errorf("tarea %d sin cobrar después del envío", id)
		}
	}
}
