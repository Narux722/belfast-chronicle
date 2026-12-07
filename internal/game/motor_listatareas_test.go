package game

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestMotor_ListaDeTareas_MuestraElDiaSiguiente (reporte de juego del
// 2026-12-06): una lista de tareas por día (tipo 18, 5140 de r05, Night
// Princess's Festive Feast) con los 7 días abiertos entrega todas las tareas
// en el primer cmd 1. El juego no vuelve a pedir (ya las tiene) y la página
// quedaba en el día cuyas tareas se acababan de cobrar. Al cobrar las de un
// día, el servidor pasa data3 al siguiente y se lo avisa (SC_11201); al
// entrar, la lista de actividades trae el día que corresponde aunque lo
// guardado se haya quedado atrás.
func TestMotor_ListaDeTareas_MuestraElDiaSiguiente(t *testing.T) {
	vieja, ok := activityConfigs[5140]
	if !ok || vieja.Type != activityTypeTaskList {
		t.Fatalf("5140: %+v", vieja)
	}
	t.Cleanup(func() { activityConfigs[5140] = vieja })
	config := vieja
	hoy := startOfDay(time.Now())
	config.Time = gamedata.Window{Start: hoy.AddDate(0, 0, -10), End: hoy.AddDate(0, 0, 30)}
	activityConfigs[5140] = config
	dias := taskListDays(config)
	if len(dias) != 7 {
		t.Fatalf("5140 con %d días", len(dias))
	}
	game := nuevoJuego(t)
	com := nuevoComandante(t, game.DB, time.Now())
	if r := operar(t, game, com.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5140), Cmd: proto.Uint32(1)}); r.GetResult() != 0 {
		t.Fatalf("cmd 1: result %d", r.GetResult())
	}
	if d := estadoDe(t, game, com.ID, config).Data3; d != 1 {
		t.Fatalf("después del cmd 1, día %d", d)
	}
	ctx := context.Background()
	cobrar := func(dia int) []proto.Message {
		cliente := clienteFalso(com.ID)
		for _, id := range dias[dia-1] {
			tarea, err := game.DB.GetTask(ctx, db.GetTaskParams{CommanderID: com.ID, TaskID: id})
			if err != nil {
				t.Fatalf("tarea %d del día %d sin entregar: %v", id, dia, err)
			}
			if _, err := game.claimTasks(ctx, cliente, []taskClaimed{{task: tarea, config: taskConfigs[id]}}, nil); err != nil {
				t.Fatal(err)
			}
		}
		var msgs []proto.Message
		for _, e := range enviados(t, cliente) {
			msgs = append(msgs, e.Msg)
		}
		return msgs
	}
	diaAvisado := func(msgs []proto.Message) uint32 {
		var dia uint32
		for _, m := range msgs {
			if aviso, ok := m.(*protobuf.SC_11201); ok && aviso.GetActivityInfo().GetId() == 5140 {
				dia = aviso.GetActivityInfo().GetData3()
			}
		}
		return dia
	}
	for dia := 1; dia <= 2; dia++ {
		msgs := cobrar(dia)
		if d := estadoDe(t, game, com.ID, config).Data3; d != uint32(dia+1) {
			t.Errorf("cobrado el día %d, la página guarda el día %d", dia, d)
		}
		if d := diaAvisado(msgs); d != uint32(dia+1) {
			t.Errorf("cobrado el día %d, el aviso dice día %d", dia, d)
		}
	}
	// lo guardado antes del arreglo: la página quedó en el día 2 con sus
	// tareas cobradas; al entrar, la lista trae el día 3
	enTx(t, game, com.ID, func(tx *Tx) error {
		estado, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		estado.Data3 = 2
		return tx.SaveActivity(tx.ctx, db.SaveActivityParams(estado))
	})
	lista, err := game.activityList(ctx, com)
	if err != nil {
		t.Fatal(err)
	}
	var visto uint32
	for _, info := range lista.GetActivityList() {
		if info.GetId() == 5140 {
			visto = info.GetData3()
		}
	}
	if visto != 3 {
		t.Errorf("al entrar, la página muestra el día %d; se esperaba el 3", visto)
	}
	// cobrados los siete, se queda en el último
	for dia := 3; dia <= 7; dia++ {
		cobrar(dia)
	}
	if d := estadoDe(t, game, com.ID, config).Data3; d != 7 {
		t.Errorf("con todo cobrado, día %d", d)
	}
}
