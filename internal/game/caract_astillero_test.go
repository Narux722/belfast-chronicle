//go:build !core

package game

// Astillero sin condiciones (tasks.go, admin_progress.go,
// blueprintresearch.go y blueprinttasks.go): la misión de investigación ya
// entregada que el juego vuelve a cobrar, y las investigaciones que da el
// panel.

import (
	"context"
	"math"
	"slices"
	"sort"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// primeraInvestigacion es la investigación de menor id con tareas.
func primeraInvestigacion(t *testing.T) (uint32, blueprintConfig) {
	t.Helper()
	var ids []uint32
	for id, c := range blueprintConfigs {
		if len(c.taskIDs()) > 0 {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		t.Fatal("sin investigaciones")
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids[0], blueprintConfigs[ids[0]]
}

// cobrar manda CS_20005 y devuelve el resultado de SC_20006.
func cobrar(t *testing.T, game *Game, commanderID, id uint32) *protobuf.SC_20006 {
	t.Helper()
	client := clienteFalso(commanderID)
	if err := game.handleSubmitTask(client, &protobuf.CS_20005{Id: proto.Uint32(id)}); err != nil {
		t.Fatal(err)
	}
	return primero[*protobuf.SC_20006](t, client, 20006)
}

func TestCaract_Astillero_TareaYaEntregada(t *testing.T) {
	_, config := primeraInvestigacion(t)
	tarea := config.taskIDs()[0]
	caso := func(t *testing.T, facil bool) {
		t.Helper()
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, diaTienda)
		ahora := uint32(diaTienda.Unix())
		ctx := context.Background()
		if _, err := acceptTasks(ctx, game.DB.Queries, c.ID, []uint32{tarea}, ahora); err != nil {
			t.Fatal(err)
		}
		// recién aceptada: con la regla fácil (remove_all) ya está hecha y
		// se cobra; sin ella se rechaza como siempre
		if r := cobrar(t, game, c.ID, tarea); (r.GetResult() == 0) != facil {
			t.Fatalf("recién aceptada: result %d (regla fácil %v)", r.GetResult(), facil)
		}
		// entregada (por el juego o por el servidor): el juego la vuelve a
		// cobrar y recibe 0, sin premio
		if _, err := claimBlueprintTask(ctx, game.DB.Queries, c.ID, tarea, ahora); err != nil {
			t.Fatal(err)
		}
		r := cobrar(t, game, c.ID, tarea)
		if r.GetResult() != 0 || len(r.GetAwardList()) != 0 {
			t.Fatalf("SC_20006 %v", r)
		}
	}
	t.Run("encendido", func(t *testing.T) { caso(t, true) })
	// el gancho de la tarea ya entregada no depende del interruptor
	t.Run("apagado", func(t *testing.T) {
		if err := conConfig(t, "blueprint_tasks.json", conEnabled(t, "blueprint_tasks.json", false), loadBlueprintTasks); err != nil {
			t.Fatal(err)
		}
		caso(t, false)
	})
	t.Run("otra_tarea_entregada", func(t *testing.T) {
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, diaTienda)
		ctx := context.Background()
		diaria := dailyTasks.ids[0]
		game.DB.DeleteCommanderTask(ctx, db.DeleteCommanderTaskParams{CommanderID: c.ID, TaskID: diaria})
		if _, err := acceptTasks(ctx, game.DB.Queries, c.ID, []uint32{diaria}, uint32(diaTienda.Unix())); err != nil {
			t.Fatal(err)
		}
		if _, err := game.DB.SubmitTask(ctx, db.SubmitTaskParams{SubmitTime: uint32(diaTienda.Unix()), CommanderID: c.ID, TaskID: diaria}); err != nil {
			t.Fatal(err)
		}
		if r := cobrar(t, game, c.ID, diaria); r.GetResult() == 0 {
			t.Fatal("una tarea que no es de investigación, ya cobrada, se volvió a cobrar")
		}
	})
}

// El panel construye una investigación: sus tareas quedan cobradas, así el
// Dev. Dock no las pide sin parar (CS_20007).
func TestCaract_Astillero_PanelConstruye(t *testing.T) {
	blueprintID, config := primeraInvestigacion(t)
	caso := func(t *testing.T, conNave bool) {
		t.Helper()
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, diaTienda)
		ctx := context.Background()
		var propia uint32
		if conNave {
			enTx(t, game, c.ID, func(tx *Tx) error {
				ship, err := tx.AddShip(config.shipTemplate())
				propia = ship.GetId()
				return err
			})
		}
		antes := len(barcos(t, game, c.ID))
		if _, err := game.UnlockBlueprint(ctx, c.ID, blueprintID); err != nil {
			t.Fatal(err)
		}
		for _, id := range config.taskIDs() {
			task, err := game.DB.GetTask(ctx, db.GetTaskParams{CommanderID: c.ID, TaskID: id})
			if err != nil {
				t.Fatalf("tarea %d: %v", id, err)
			}
			if task.SubmitTime == 0 || task.Progress < taskConfigs[id].TargetNum {
				t.Errorf("tarea %d: progreso %d/%d, entregada %d", id, task.Progress, taskConfigs[id].TargetNum, task.SubmitTime)
			}
		}
		row, err := blueprintRow(ctx, game.DB.Queries, c.ID, blueprintID)
		if err != nil {
			t.Fatal(err)
		}
		despues := len(barcos(t, game, c.ID))
		switch {
		case conNave && (row.ShipID != propia || despues != antes):
			t.Errorf("con la nave: la investigación tomó %d (la propia %d), naves %d -> %d", row.ShipID, propia, antes, despues)
		case !conNave && (row.ShipID == 0 || despues != antes+1):
			t.Errorf("sin la nave: nave %d, naves %d -> %d", row.ShipID, antes, despues)
		}
		if _, err := game.UnlockBlueprint(ctx, c.ID, blueprintID); err == nil {
			t.Error("construir dos veces no se rechaza")
		}
	}
	t.Run("sin_la_nave", func(t *testing.T) { caso(t, false) })
	t.Run("con_la_nave", func(t *testing.T) { caso(t, true) })
	t.Run("apagado", func(t *testing.T) {
		if err := conConfig(t, "blueprint_tasks.json", conEnabled(t, "blueprint_tasks.json", false), loadBlueprintTasks); err != nil {
			t.Fatal(err)
		}
		caso(t, false)
	})
}

// El progreso con la regla fácil: encendida, una tarea llega a su meta con
// el factor; apagada, el progreso no cambia.
func TestCaract_Astillero_ProgresoFacil(t *testing.T) {
	var tareas []uint32
	for id := range blueprintOfTask {
		tareas = append(tareas, id)
	}
	sort.Slice(tareas, func(i, j int) bool { return tareas[i] < tareas[j] })
	t.Run("encendido", func(t *testing.T) {
		if !blueprintEasy.on {
			t.Fatal("blueprint_tasks.json real apagado")
		}
		cero, conFactor := 0, 0
		for _, id := range tareas {
			target, ok := blueprintEasyTarget(id)
			if !ok {
				continue
			}
			meta := taskConfigs[id].TargetNum
			if target == 0 {
				cero++
			} else {
				conFactor++
			}
			if got := blueprintEasyProgress(id, target); got != max(target, meta) {
				t.Errorf("%d: con %d de progreso queda %d, se esperaba %d", id, target, got, max(target, meta))
			}
			if target > 0 && blueprintEasyProgress(id, target-1) != target-1 {
				t.Errorf("%d: antes de la meta fácil el progreso cambió", id)
			}
		}
		t.Logf("%d tareas de investigación: %d hechas al instante, %d con el factor %.2f", len(tareas), cero, conFactor, blueprintEasy.factor)
		if cero+conFactor == 0 {
			t.Fatal("la regla fácil no toca ninguna tarea")
		}
	})
	t.Run("factor", func(t *testing.T) {
		// sin remove_all ni complete_exp_tasks: las metas bajan con el factor
		if err := conConfig(t, "blueprint_tasks.json", conCampos(t, "blueprint_tasks.json", map[string]any{"enabled": true, "remove_all": false, "complete_exp_tasks": false, "remove": map[string]any{}}), loadBlueprintTasks); err != nil {
			t.Fatal(err)
		}
		conFactor := 0
		for _, id := range tareas {
			target, ok := blueprintEasyTarget(id)
			if !ok || target == 0 {
				continue
			}
			conFactor++
			meta := taskConfigs[id].TargetNum
			if want := min(uint32(math.Ceil(float64(meta)*blueprintEasy.factor-1e-9)), meta); target != want {
				t.Errorf("%d: meta fácil %d, se esperaba %d (meta %d, factor %g)", id, target, want, meta, blueprintEasy.factor)
			}
		}
		if conFactor == 0 {
			t.Fatal("ninguna tarea con el factor")
		}
		t.Logf("%d tareas con el factor %g", conFactor, blueprintEasy.factor)
	})
	t.Run("apagado", func(t *testing.T) {
		if err := conConfig(t, "blueprint_tasks.json", conEnabled(t, "blueprint_tasks.json", false), loadBlueprintTasks); err != nil {
			t.Fatal(err)
		}
		for _, id := range tareas {
			if _, ok := blueprintEasyTarget(id); ok {
				t.Fatalf("%d: regla fácil con la función apagada", id)
			}
			if blueprintEasyProgress(id, 1) != 1 || blueprintRemovedTask(id) {
				t.Fatalf("%d: el progreso cambió o el servidor la entrega", id)
			}
		}
		if blueprintNoCooldown() {
			t.Fatal("sin cooldown con la función apagada")
		}
	})
}

// Empezar una investigación (CS_63200), que ninguna transcripción de la
// batería recorre: con la configuración real (remove_all y tiempos rápidos)
// las tareas que se abren quedan entregadas, no hay enfriamiento y el estado
// se reenvía (SC_63100) después de la respuesta; con las dos funciones
// apagadas, el enfriamiento oficial y nada entregado.
func TestCaract_Astillero_EmpezarInvestigacion(t *testing.T) {
	blueprintID, config := primeraInvestigacion(t)
	empezar := func(t *testing.T) (*Game, uint32, []int, int64) {
		t.Helper()
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, diaTienda)
		ctx := context.Background()
		ahora := uint32(time.Now().Unix())
		for _, id := range config.OpenCondition {
			if _, err := acceptTasks(ctx, game.DB.Queries, c.ID, []uint32{id}, ahora); err != nil {
				t.Fatal(err)
			}
			if _, err := claimBlueprintTask(ctx, game.DB.Queries, c.ID, id, ahora); err != nil {
				t.Fatal(err)
			}
		}
		client := clienteFalso(c.ID)
		antes := time.Now().Unix()
		if err := game.handleStartBlueprint(client, &protobuf.CS_63200{BlueprintId: proto.Uint32(blueprintID)}); err != nil {
			t.Fatal(err)
		}
		if r := primero[*protobuf.SC_63201](t, client, 63201).GetResult(); r != 0 {
			t.Fatalf("result %d", r)
		}
		state, err := blueprintState(ctx, game.DB.Queries, c.ID, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return game, c.ID, idsEnviados(t, client), state.ColdTime - antes
	}
	entregadas := func(t *testing.T, game *Game, cid uint32) int {
		t.Helper()
		n := 0
		for _, id := range config.taskIDs() {
			task, err := game.DB.GetTask(context.Background(), db.GetTaskParams{CommanderID: cid, TaskID: id})
			if err == nil && task.SubmitTime != 0 {
				n++
			}
		}
		return n
	}
	t.Run("config_real", func(t *testing.T) {
		game, cid, ids, frio := empezar(t)
		if ids[len(ids)-1] != 63100 {
			t.Errorf("enviados %v: falta SC_63100 al final", ids)
		}
		if frio > 1 {
			t.Errorf("enfriamiento de %d s", frio)
		}
		if n := entregadas(t, game, cid); n != len(config.taskIDs()) {
			t.Errorf("%d de %d tareas entregadas", n, len(config.taskIDs()))
		}
	})
	t.Run("apagado", func(t *testing.T) {
		if err := conConfig(t, "blueprint_tasks.json", conEnabled(t, "blueprint_tasks.json", false), loadBlueprintTasks); err != nil {
			t.Fatal(err)
		}
		if err := conConfig(t, "fast_timers.json", texto(`{"enabled": false}`), loadFastTimers); err != nil {
			t.Fatal(err)
		}
		game, cid, ids, frio := empezar(t)
		if slices.Contains(ids, 63100) {
			t.Errorf("enviados %v: SC_63100 sin las funciones", ids)
		}
		if frio < blueprintColdSeconds-5 {
			t.Errorf("enfriamiento de %d s, el oficial es %d", frio, blueprintColdSeconds)
		}
		if n := entregadas(t, game, cid); n != 0 {
			t.Errorf("%d tareas entregadas sin la función", n)
		}
	})
}
