package game

// Auditoría C de las rotaciones (2026-12-04): el Ninjutsu Dojo de The Ninja
// Scrolls: Azur Flash (r04, 5099, tipo 107).

import (
	"context"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestMotor_DojoNinja: las Shinobi Teachings que pagan las misiones ([2,
// 59507, n]) van al data1 del dojo; cmd 2 sube un atributo por su costo
// (activity_event_pt_consume), da el premio de arg_list y cuenta lo gastado
// para "Spend 1,000 Shinobi Teachings in the Ninjutsu Dojo" (sub_type 123);
// el juego recibe un nivel por atributo (data1_list) y los premios tomados.
func TestMotor_DojoNinja(t *testing.T) {
	config := abrirActividad(t, 5099, activityTypeTrain)
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, time.Now())
	ctx := context.Background()
	if _, err := acceptTasks(ctx, game.DB.Queries, c.ID, []uint32{19522}, uint32(time.Now().Unix())); err != nil {
		t.Fatal(err)
	}
	// la recompensa de una misión del evento: 600 Teachings como ítem comodín
	enTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops(configDrops([][]uint32{{2, 59507, 600}}))
	})
	if s := estadoDe(t, game, c.ID, config); s.Data1 != 600 {
		t.Fatalf("data1 del dojo = %d, se esperaban las 600 Teachings", s.Data1)
	}
	subir := func(atributo uint32, premios ...uint32) *protobuf.SC_11203 {
		return operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5099), Cmd: proto.Uint32(2), Arg1: proto.Uint32(atributo), ArgList: premios})
	}
	r := subir(1, 1)
	if r.GetResult() != 0 {
		t.Fatalf("subir el atributo 1: result %d", r.GetResult())
	}
	if len(r.GetAwardList()) != 1 || r.GetAwardList()[0].GetType() != dropTypeResource || r.GetAwardList()[0].GetNumber() != 500 {
		t.Errorf("premio 1: %v, se esperaba [1, 1, 500] (reward_display)", r.GetAwardList())
	}
	s := estadoDe(t, game, c.ID, config)
	if s.Data1 != 300 || !slices.Equal([]uint32(s.Data1List), []uint32{1, 0, 0, 0, 0}) {
		t.Errorf("después de subir: data1 %d, data1_list %v; se esperaban 300 y [1 0 0 0 0]", s.Data1, s.Data1List)
	}
	if subir(1, 2).GetResult() == 0 {
		t.Error("subió el atributo 1 a nivel 2 con 300 Teachings (cuesta 500)")
	}
	if r := operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5099), Cmd: proto.Uint32(1), ArgList: []uint32{1}}); r.GetResult() == 0 {
		t.Error("dio dos veces el premio 1")
	}
	task, err := game.DB.GetTask(ctx, db.GetTaskParams{CommanderID: c.ID, TaskID: 19522})
	if err != nil {
		t.Fatal(err)
	}
	if task.Progress != 300 {
		t.Errorf("19522 (Spend 1,000 Shinobi Teachings) en %d, se esperaban las 300 gastadas", task.Progress)
	}
	lista, err := game.activityList(ctx, db.Commander{ID: c.ID})
	if err != nil {
		t.Fatal(err)
	}
	for _, info := range lista.GetActivityList() {
		if info.GetId() == 5099 && (len(info.GetData1List()) != 5 || !slices.Equal(info.GetData2List(), []uint32{1})) {
			t.Errorf("SC_11200 del dojo: data1_list %v, data2_list %v", info.GetData1List(), info.GetData2List())
		}
	}
}
