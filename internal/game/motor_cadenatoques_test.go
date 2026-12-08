package game

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// actividadAkashi es la cadena de misiones de Akashi (TaskProxy:
// mingshiActivityId).
const actividadAkashi = 21

// resultadoDe es el result del último SC_11203 que el cliente falso recibió.
func resultadoDe(t *testing.T, client *connection.Client) uint32 {
	t.Helper()
	resultado, visto := uint32(0), false
	for _, e := range enviados(t, client) {
		if msg, ok := e.Msg.(*protobuf.SC_11203); ok {
			resultado, visto = msg.GetResult(), true
		}
	}
	if !visto {
		t.Fatal("sin SC_11203")
	}
	return resultado
}

// TestOraculo_CadenaDeAkashi_Datos: la actividad 21 es de tipo 17, su primera
// tarea es la 5001, la de las huellas la 5019 (sub_type 100, 11 huellas) y la
// sexta cuenta los cobros de una misión diaria (sub_type 91). La cadena tiene
// veinte tareas enlazadas por next_task, como la wiki.
func TestOraculo_CadenaDeAkashi_Datos(t *testing.T) {
	config, ok := activityConfigs[actividadAkashi]
	if !ok || config.Type != activityTypeTapQuest {
		t.Fatalf("actividad %d: %+v", actividadAkashi, config)
	}
	quest := tapQuest(config)
	if quest.first != 5001 || quest.touchTask != 5019 || len(quest.touches) != 11 {
		t.Fatalf("cadena: %+v", quest)
	}
	if got := taskConfigs[quest.touchTask]; got.SubType != TaskSubTouch || got.TargetNum != 11 {
		t.Fatalf("tarea de las huellas: sub_type %d, %d", got.SubType, got.TargetNum)
	}
	largo := 0
	for id := quest.first; id != 0; {
		tarea, ok := taskConfigs[id]
		if !ok {
			t.Fatalf("la cadena se corta en la tarea %d", id)
		}
		largo++
		if largo > 30 {
			t.Fatal("la cadena no termina")
		}
		id = 0
		if siguientes := tarea.next; len(siguientes) > 0 {
			id = siguientes[0]
		}
	}
	if largo != 20 {
		t.Fatalf("la cadena tiene %d tareas, la wiki lista 20", largo)
	}
	diaria := taskConfigs[5006]
	if diaria.SubType != TaskSubClaimTask || !slices.Equal(diaria.target.ids, []uint32{7203}) || taskConfigs[7203].Type != taskTypeRoutine {
		t.Fatalf("sexta tarea: sub_type %d, objetivo %v", diaria.SubType, diaria.target.ids)
	}
}

// TestMotor_CadenaDeAkashi: cmd 1 da la primera tarea una sola vez; una
// huella (cmd 2) solo cuenta con la tarea de las huellas en curso, una vez
// cada una, y queda en data1_list.
func TestMotor_CadenaDeAkashi(t *testing.T) {
	oficial(t)
	game := nuevoJuego(t)
	commander := nuevoComandante(t, game.DB, time.Now())
	ctx := context.Background()
	config := activityConfigs[actividadAkashi]
	quest := tapQuest(config)
	if activityOperation(config.Type) == nil {
		t.Fatal("el tipo 17 no tiene quién lo atienda")
	}

	lista, err := game.activityList(ctx, commander)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(lista.GetActivityList(), func(a *protobuf.ACTIVITYINFO) bool { return a.GetId() == actividadAkashi }) {
		t.Fatal("la actividad 21 no está en SC_11200: el juego no mostraría las huellas")
	}

	operar := func(cmd, arg1 uint32) uint32 {
		t.Helper()
		client := clienteFalso(commander.ID)
		req := &protobuf.CS_11202{ActivityId: proto.Uint32(actividadAkashi), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(arg1)}
		if err := game.tapQuestOperation(client, config, req); err != nil {
			t.Fatal(err)
		}
		return resultadoDe(t, client)
	}
	tarea := func(id uint32) (db.CommanderTask, bool) {
		t.Helper()
		row, err := game.DB.GetTask(ctx, db.GetTaskParams{CommanderID: commander.ID, TaskID: id})
		return row, err == nil
	}

	if r := operar(tapQuestCmdTouch, 3); r == 0 {
		t.Fatal("una huella contó sin la tarea de las huellas")
	}
	if r := operar(tapQuestCmdStart, 0); r != 0 {
		t.Fatalf("cmd 1: result %d", r)
	}
	if _, ok := tarea(quest.first); !ok {
		t.Fatal("cmd 1 no dio la primera tarea")
	}
	if r := operar(tapQuestCmdStart, 0); r == 0 {
		t.Fatal("la cadena empezó dos veces")
	}

	// con la tarea de las huellas en curso
	if _, err := acceptTasks(ctx, game.DB.Queries, commander.ID, []uint32{quest.touchTask}, uint32(time.Now().Unix())); err != nil {
		t.Fatal(err)
	}
	if r := operar(tapQuestCmdTouch, 3); r != 0 {
		t.Fatalf("huella 3: result %d", r)
	}
	if r := operar(tapQuestCmdTouch, 3); r == 0 {
		t.Fatal("la misma huella contó dos veces")
	}
	if r := operar(tapQuestCmdTouch, 99); r == 0 {
		t.Fatal("una huella que no existe contó")
	}
	if r := operar(tapQuestCmdTouch, 7); r != 0 {
		t.Fatalf("huella 7: result %d", r)
	}
	state, err := activityState(ctx, game.DB.Queries, commander.ID, config)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(state.Data1List, []uint32{3, 7}) {
		t.Fatalf("data1_list: %v", state.Data1List)
	}
	if row, _ := tarea(quest.touchTask); row.Progress != 2 {
		t.Fatalf("tarea de las huellas: %d de 2", row.Progress)
	}
}

// TestMotor_CadenaDeAkashi_Objetivos: los pasos de la cadena que piden algo
// en particular lo cuentan: abrir un T3 Sakura Tech Pack (5011, el ítem
// 30033) y fabricar la Healing Cat's Paw (5020, la receta 11028); otro pack
// u otra receta, no.
func TestMotor_CadenaDeAkashi_Objetivos(t *testing.T) {
	oficial(t)
	game := nuevoJuego(t)
	commander := nuevoComandante(t, game.DB, time.Now())
	ctx := context.Background()
	if _, err := acceptTasks(ctx, game.DB.Queries, commander.ID, []uint32{5011, 5020}, uint32(time.Now().Unix())); err != nil {
		t.Fatal(err)
	}
	enTx(t, game, commander.ID, func(tx *Tx) error {
		tx.event(TaskEvent{SubType: TaskSubUseItem, Target: 30033, Count: 2}) // T3 Sakura Tech Pack
		tx.event(TaskEvent{SubType: TaskSubUseItem, Target: 30013, Count: 5}) // otro pack
		tx.event(TaskEvent{SubType: TaskSubCraftGear, Target: 11020, Count: 3})
		tx.event(TaskEvent{SubType: TaskSubCraftGear, Target: 11028, Count: 1})
		return nil
	})
	for id, quiero := range map[uint32]uint32{5011: 2, 5020: 1} {
		row, err := game.DB.GetTask(ctx, db.GetTaskParams{CommanderID: commander.ID, TaskID: id})
		if err != nil || row.Progress != quiero {
			t.Errorf("tarea %d: %d, quería %d (%v)", id, row.Progress, quiero, err)
		}
	}
}

// TestMotor_CobrosDeDiarias: cobrar una misión diaria deja su evento (el que
// cuenta la sexta tarea de la cadena de Akashi); cobrar otra tarea, nada.
func TestMotor_CobrosDeDiarias(t *testing.T) {
	oficial(t)
	if got := taskClaimEvents(5001); got != nil {
		t.Fatalf("una tarea que nadie cuenta dejó evento: %v", got)
	}
	if got := taskClaimEvents(7203); len(got) != 1 || got[0].SubType != TaskSubClaimTask || got[0].Target != 7203 {
		t.Fatalf("misión diaria 7203: %v", got)
	}
	game := nuevoJuego(t)
	commander := nuevoComandante(t, game.DB, time.Now())
	ctx := context.Background()
	if _, err := acceptTasks(ctx, game.DB.Queries, commander.ID, []uint32{5006}, uint32(time.Now().Unix())); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		enTx(t, game, commander.ID, func(tx *Tx) error {
			tx.event(taskClaimEvents(7203)...)
			tx.event(taskClaimEvents(7201)...) // otra diaria: no es la que pide
			return nil
		})
	}
	row, err := game.DB.GetTask(ctx, db.GetTaskParams{CommanderID: commander.ID, TaskID: 5006})
	if err != nil || row.Progress != 3 {
		t.Fatalf("tarea 5006: %d de 3 (%v)", row.Progress, err)
	}
}
