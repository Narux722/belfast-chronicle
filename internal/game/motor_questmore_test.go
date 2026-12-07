package game

// Auditoría C de las rotaciones (2026-12-04): misiones de evento con un
// sub_type que el servidor no contaba (questmore.go y los eventos 14, 82,
// 122 y 123).

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// progresoDe es el progreso que el servidor calcula para una misión.
func progresoDe(t *testing.T, game *Game, commanderID, tarea uint32) uint32 {
	t.Helper()
	config, ok := taskConfigs[tarea]
	if !ok {
		t.Fatalf("la misión %d no está en task_data_template", tarea)
	}
	valor, _, err := newQuestState(context.Background(), game.DB.Queries, commanderID).progress(config)
	if err != nil {
		t.Fatal(err)
	}
	return valor
}

// TestMotor_MisionesDeEventoContadas: 122 (oro gastado), 123 (moneda gastada
// en la tienda del evento) y 82 (comisiones del evento) se cuentan al pasar.
func TestMotor_MisionesDeEventoContadas(t *testing.T) {
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	ctx := context.Background()
	if _, err := acceptTasks(ctx, game.DB.Queries, c.ID, []uint32{19532, 20866, 25514}, uint32(time.Now().Unix())); err != nil {
		t.Fatal(err)
	}
	// 122: "Spend 5,000 Coins during the collab event period" (19532)
	enTx(t, game, c.ID, func(tx *Tx) error {
		if err := tx.AddResource(ResourceGold, 1000); err != nil {
			return err
		}
		return tx.SpendResource(ResourceGold, 700)
	})
	// 123: "Spend 1,000 Energy Stones in the event exchange" (20866, la tienda 5686)
	tienda := abrirActividad(t, 5686, activityTypeEventShop)
	gastado := uint32(0)
	for _, id := range gamedata.IDs(tienda.ConfigData) {
		goods, ok := eventPages().goods[id]
		if !ok || goods.Activity != 5686 || len(gamedata.IDs(goods.LimitArgs)) > 0 || goods.ResourceNum == 0 {
			continue
		}
		enTx(t, game, c.ID, func(tx *Tx) error {
			return tx.grantDrops(configDrops([][]uint32{{goods.ResourceCategory, goods.ResourceType, goods.ResourceNum}}))
		})
		r := operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5686), Cmd: proto.Uint32(1), Arg1: proto.Uint32(id), Arg2: proto.Uint32(1)})
		if r.GetResult() != 0 {
			t.Fatalf("comprar %d en 5686: result %d", id, r.GetResult())
		}
		gastado = goods.ResourceNum
		break
	}
	if gastado == 0 {
		t.Fatal("5686 sin artículos para probar")
	}
	// 82: "Complete 1 event commission" (25514, comisiones 50001-50014)
	abrirComisiones(t)
	naves := navesNuevas(t, game, c.ID, 4)
	if r := operarComision(t, game, c.ID, 1, 50005, naves); r.GetResult() != 0 {
		t.Fatalf("unirse a 50005: result %d", r.GetResult())
	}
	enTx(t, game, c.ID, func(tx *Tx) error {
		return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, 50801, eventCommissionRun, 2, uint32(time.Now().Add(-time.Second).Unix()))
	})
	if r := operarComision(t, game, c.ID, 2, 50005, nil); r.GetResult() != 0 {
		t.Fatalf("entregar 50005: result %d", r.GetResult())
	}
	for tarea, want := range map[uint32]uint32{19532: 700, 20866: min(gastado, taskConfigs[20866].TargetNum), 25514: 1} {
		task, err := game.DB.GetTask(ctx, db.GetTaskParams{CommanderID: c.ID, TaskID: tarea})
		if err != nil {
			t.Fatal(err)
		}
		if task.Progress != want {
			t.Errorf("misión %d: progreso %d, se esperaba %d", tarea, task.Progress, want)
		}
	}
}
