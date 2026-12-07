//go:build !core

package game

import (
	"context"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestMotor_CampamentoDeLaIsla_Misiones: las misiones 410 a 414 del campamento de
// Uncharted Summer (r03, lista 4867) salen del estado de sus actividades, y
// terminar un nodo de la isla las empuja en el momento.
func TestMotor_CampamentoDeLaIsla_Misiones(t *testing.T) {
	campamento := abrirActividad(t, 4850, activityTypeBuildingBuff2)
	abrirActividad(t, 4851, activityTypeSculpture)
	abrirActividad(t, 4862, activityTypeWorkbench)
	jardin := abrirActividad(t, 4863, activityTypeFlowerField)
	isla := abrirActividad(t, 4865, activityTypeIsland)
	abrirTareas(t, 4867)
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, time.Now())
	ctx := context.Background()

	// 410: "Upgrade the Crafting Station to Lv. 2" (18750, meta 1) y "Lv. 3"
	// (18751, meta 2): el edificio 24 empieza en el nivel 1
	if got := progresoDe(t, game, c.ID, 18750); got != 0 {
		t.Errorf("18750 con el taller en el nivel 1: %d", got)
	}
	enTx(t, game, c.ID, func(tx *Tx) error {
		return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, campamento.ID, buildingLevelList, 24, 2)
	})
	if got := progresoDe(t, game, c.ID, 18750); got != 1 {
		t.Errorf("18750 con el taller en el nivel 2: %d, se esperaba 1", got)
	}

	// 411: nodos de la isla terminados (evento 0)
	for _, nodo := range []uint32{1401, 1402} {
		if err := game.DB.SaveIslandNode(ctx, db.SaveIslandNodeParams{CommanderID: c.ID, ActivityID: isla.ID, NodeID: nodo, EventID: 0, RefreshedAt: time.Now().Unix()}); err != nil {
			t.Fatal(err)
		}
	}
	if got := progresoDe(t, game, c.ID, 18742); got != 2 {
		t.Errorf("18742 (los cinco cofres) con 1401 y 1402: %d, se esperaba 2", got)
	}
	if got := progresoDe(t, game, c.ID, 18700); got != 0 {
		t.Errorf("18700 (nodo 1001) sin explorar: %d", got)
	}

	// 412: "Harvest from the Garden 1 time" (diaria): cosechado hoy
	if err := game.DB.SaveActivity(ctx, db.SaveActivityParams{CommanderID: c.ID, ActivityID: jardin.ID, Data1: uint32(time.Now().Add(-48 * time.Hour).Unix())}); err != nil {
		t.Fatal(err)
	}
	if got := progresoDe(t, game, c.ID, 18768); got != 0 {
		t.Errorf("18768 con la cosecha de hace dos días: %d", got)
	}
	if err := game.DB.SaveActivity(ctx, db.SaveActivityParams{CommanderID: c.ID, ActivityID: jardin.ID, Data1: uint32(time.Now().Unix())}); err != nil {
		t.Fatal(err)
	}
	if got := progresoDe(t, game, c.ID, 18768); got != 1 {
		t.Errorf("18768 con la cosecha de hoy: %d, se esperaba 1", got)
	}

	// 413: muebles hechos en el taller (la receta 100 da un mueble; la 1, un
	// material, no cuenta)
	enTx(t, game, c.ID, func(tx *Tx) error {
		for formula, veces := range map[uint32]uint32{100: 2, 1: 5} {
			if err := tx.AddActivityKeyValue(tx.ctx, db.AddActivityKeyValueParams{CommanderID: tx.commanderID, ActivityID: 4862, ListKey: workbenchUseList, ItemKey: formula, Value: veces}); err != nil {
				return err
			}
		}
		return nil
	})
	if got := progresoDe(t, game, c.ID, 18765); got != 2 {
		t.Errorf("18765 (10 muebles) con 2 muebles y 5 materiales: %d, se esperaba 2", got)
	}

	// 414: regalos terminados (estado 4)
	enTx(t, game, c.ID, func(tx *Tx) error {
		for regalo, estado := range map[uint32]uint32{1: sculptureFinished, 2: 3, 3: sculptureFinished} {
			if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, 4851, sculptureStateList, regalo, estado); err != nil {
				return err
			}
		}
		return nil
	})
	if got := progresoDe(t, game, c.ID, 18769); got != 2 {
		t.Errorf("18769 con dos regalos terminados y uno armado: %d, se esperaba 2", got)
	}

	// en vivo: terminar el nodo 1001 (evento 1001, una historia) empuja 18700
	cliente := clienteFalso(c.ID)
	if err := game.handleActivityOperation(cliente, &protobuf.CS_11202{ActivityId: proto.Uint32(isla.ID), Cmd: proto.Uint32(1), Arg1: proto.Uint32(1001)}); err != nil {
		t.Fatal(err)
	}
	if r := primero[*protobuf.SC_11203](t, cliente, 11203); r.GetResult() != 0 {
		t.Fatalf("nodo 1001: result %d", r.GetResult())
	}
	if got, ok := progresoEmpujado(t, cliente, 18700); !ok || got != 1 {
		t.Errorf("18700 después de explorar 1001: empujado %v, progreso %d (se mandó %v)", ok, got, idsEnviados(t, cliente))
	}
}

// TestMotor_PrestamoDeIllusoryDrifters: la tarea NPC de Illusory Drifters
// (5987, r09) presta a BLACK★ROCK SHOOTER, como dice la wiki EN, y no a
// Little Anchorage, que ya presta 5910 en la misma rotación.
func TestMotor_PrestamoDeIllusoryDrifters(t *testing.T) {
	config, ok := taskConfigs[23844]
	if !ok {
		t.Fatal("23844 no está en task_data_template")
	}
	if len(config.awards) != 1 || len(config.awards[0]) < 3 || config.awards[0][0] != dropTypeShip || config.awards[0][1] != 11200011 {
		t.Errorf("23844 da %v, se esperaba [[4 11200011 1]]", config.awards)
	}
}

// TestMotor_MisionesDeEventoCalculadas: 33 (estrellas de un grupo), 63
// (mueble), 131 (stickers del grupo de medallas), 99 (misivas de la ruleta),
// 9007 (recetas sintetizadas) y 9009 (nivel de un lugar de la posada).
func TestMotor_MisionesDeEventoCalculadas(t *testing.T) {
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, time.Now())
	ctx := context.Background()

	// 33: "Limit Break Little Prinz Eugen to 3 Stars" (18540: grupo 40312, 3)
	enTx(t, game, c.ID, func(tx *Tx) error {
		_, err := tx.AddShip(403121) // dos estrellas
		return err
	})
	if got := progresoDe(t, game, c.ID, 18540); got != 2 {
		t.Errorf("18540 con la nave de dos estrellas: %d, se esperaba 2", got)
	}
	enTx(t, game, c.ID, func(tx *Tx) error {
		_, err := tx.AddShip(403123) // cuatro estrellas
		return err
	})
	if got := progresoDe(t, game, c.ID, 18540); got < 3 {
		t.Errorf("18540 con una nave de cuatro estrellas: %d, se esperaba la meta (3)", got)
	}

	// 63: "Obtain the commemorative event medal" (20887: el mueble 292)
	if got := progresoDe(t, game, c.ID, 20887); got != 0 {
		t.Errorf("20887 sin el mueble: %d", got)
	}
	if err := game.DB.AddFurniture(ctx, db.AddFurnitureParams{CommanderID: c.ID, FurnitureID: 292, Count: 1}); err != nil {
		t.Fatal(err)
	}
	if got := progresoDe(t, game, c.ID, 20887); got != 1 {
		t.Errorf("20887 con el mueble 292: %d, se esperaba 1", got)
	}

	// 131: "Collect 7 commemorative stickers from Spring Fashion Festa"
	// (21118: grupo 5769; sus stickers 65511-65518)
	enTx(t, game, c.ID, func(tx *Tx) error {
		for _, id := range []uint32{65512, 65513, 65514} {
			if err := tx.AddVirtualItem(id, 1); err != nil {
				return err
			}
		}
		return tx.AddVirtualItem(65510, 1) // la medalla (album_config {1, ...}) no es un sticker
	})
	if got := progresoDe(t, game, c.ID, 21118); got != 3 {
		t.Errorf("21118 con 3 stickers del grupo 5769: %d, se esperaba 3", got)
	}

	// 9007: "Synthesize 25 recipes" (24272): las recetas de la lista
	// sintetizadas al menos una vez (contadores 9001 por receta)
	enTx(t, game, c.ID, func(tx *Tx) error {
		tx.event(TaskEvent{SubType: TaskSubAtelierComposite, Target: 1001, Count: 3}, TaskEvent{SubType: TaskSubAtelierComposite, Target: 1002, Count: 1})
		return nil
	})
	if got := progresoDe(t, game, c.ID, 24272); got != 2 {
		t.Errorf("24272 con las recetas 1001 y 1002 sintetizadas: %d, se esperaba 2", got)
	}

	// 99: "Complete 3 days' worth of missions on the Mission Board" (19524,
	// la ruleta 5096): tres misivas abiertas, una en curso
	ruleta := abrirActividad(t, 5096, activityTypeTurntable)
	if err := game.DB.SaveActivity(ctx, db.SaveActivityParams{CommanderID: c.ID, ActivityID: ruleta.ID, Data3: 3, Data4: 2}); err != nil {
		t.Fatal(err)
	}
	if got := progresoDe(t, game, c.ID, 19524); got != 2 {
		t.Errorf("19524 con 3 misivas abiertas y una en curso: %d, se esperaban 2", got)
	}

	// 9009: "Raise the Restaurant to Lv. 6" (25231, grupo 1 de la posada:
	// el restaurante empieza en el nivel 0, fila 1; la fila 7 es el nivel 6)
	abrirPosada(t)
	if got := progresoDe(t, game, c.ID, 25231); got != 0 {
		t.Errorf("25231 con la posada recién abierta: %d, se esperaba el nivel 0", got)
	}
	enTx(t, game, c.ID, func(tx *Tx) error {
		return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, 50434, townPlaces, 1, 7)
	})
	if got := progresoDe(t, game, c.ID, 25231); got != 6 {
		t.Errorf("25231 con el restaurante en la fila 7: %d, se esperaba el nivel 6", got)
	}
}
