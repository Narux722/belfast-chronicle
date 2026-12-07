//go:build !core

package game

import (
	"context"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// rotacionDePrueba arma una configuración con dos rotaciones que comparten el
// hub 50 (Sail Boat): rA con el minijuego 5047 y la lista de misiones 5625, rB
// con el minijuego 5626.
func rotacionDePrueba(activa string) gamedata.RotationConfig {
	return gamedata.RotationConfig{
		Active:     activa,
		Generation: "prueba",
		Rotations: []gamedata.RotationEntry{
			{ID: "rA", Events: []gamedata.RotationEvent{{Name: "a", Activities: []uint32{5047, 5625}}}},
			{ID: "rB", Events: []gamedata.RotationEvent{{Name: "b", Activities: []uint32{5626}}}},
		},
	}
}

// filasDe cuenta las filas vivas de una tabla para unos ids (las saca y las
// vuelve a poner).
func filasDe(t *testing.T, store *db.Store, tabla, columna string, ids ...uint32) []db.SlotRow {
	t.Helper()
	var filas []db.SlotRow
	err := store.InTx(context.Background(), func(q *db.Queries) error {
		var err error
		if filas, err = q.TakeRows(context.Background(), tabla, columna, ids, nil); err != nil {
			return err
		}
		return q.PutRows(context.Background(), tabla, filas)
	})
	if err != nil {
		t.Fatal(err)
	}
	return filas
}

func cambiar(t *testing.T, store *db.Store, config gamedata.RotationConfig) {
	t.Helper()
	err := store.InTx(context.Background(), func(q *db.Queries) error {
		return switchRotation(context.Background(), q, config, time.Now())
	})
	if err != nil {
		t.Fatal(err)
	}
}

func sembrar(t *testing.T, store *db.Store, tabla string, filas ...db.SlotRow) {
	t.Helper()
	err := store.InTx(context.Background(), func(q *db.Queries) error {
		return q.PutRows(context.Background(), tabla, filas)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Al cambiar de rotación el estado de los eventos de la que se deja va a su
// ranura y vuelve al retomarla; lo que comparten dos rotaciones (el hub 50)
// queda uno por rotación; --restart aparta lo guardado sin restaurarlo.
func TestLocal_Rotacion_CambioDeRanura(t *testing.T) {
	if _, ok := activityConfigs[5047]; !ok {
		t.Skip("sin la actividad 5047 en los datos")
	}
	store := nuevaBase(t)
	comandante := nuevoComandante(t, store, time.Now())
	id := int64(comandante.ID)

	// primera corrida con ranuras: nada que guardar, queda rA como la actual
	cambiar(t, store, rotacionDePrueba("rA"))
	sembrar(t, store, "commander_activities", db.SlotRow{"commander_id": id, "activity_id": int64(5047), "data1": int64(7), "data2": int64(0), "data3": int64(0), "data4": int64(0), "data1_list": "", "str_data1": ""})
	sembrar(t, store, "commander_minigame_hubs", db.SlotRow{"commander_id": id, "hub_id": int64(50), "used_cnt": int64(3), "ultimate": int64(0), "opened_at": int64(0)})
	tarea := activityConfigs[5625].tasks
	if len(tarea) == 0 {
		t.Fatal("la 5625 no trae tareas")
	}
	sembrar(t, store, "commander_tasks", db.SlotRow{"commander_id": id, "task_id": int64(tarea[0]), "progress": int64(2), "accept_time": int64(100), "submit_time": int64(0)})
	// una tarea que no es de ninguna rotación no se mueve
	sembrar(t, store, "commander_tasks", db.SlotRow{"commander_id": id, "task_id": int64(7201), "progress": int64(1), "accept_time": int64(100), "submit_time": int64(0)})

	// rA -> rB: lo de rA sale de las tablas vivas
	cambiar(t, store, rotacionDePrueba("rB"))
	if n := len(filasDe(t, store, "commander_activities", "activity_id", 5047)); n != 0 {
		t.Errorf("la actividad 5047 sigue viva tras dejar rA: %d filas", n)
	}
	if n := len(filasDe(t, store, "commander_minigame_hubs", "hub_id", 50)); n != 0 {
		t.Errorf("el hub 50 de rA sigue vivo en rB: %d filas", n)
	}
	if n := len(filasDe(t, store, "commander_tasks", "task_id", tarea[0])); n != 0 {
		t.Errorf("la tarea %d de rA sigue viva en rB", tarea[0])
	}
	if n := len(filasDe(t, store, "commander_tasks", "task_id", 7201)); n != 1 {
		t.Errorf("la tarea diaria 7201 se movió con la rotación: %d filas", n)
	}
	// en rB el hub 50 empieza de cero y avanza por su cuenta
	sembrar(t, store, "commander_minigame_hubs", db.SlotRow{"commander_id": id, "hub_id": int64(50), "used_cnt": int64(9), "ultimate": int64(1), "opened_at": int64(0)})

	// rB -> rA: vuelve lo de rA, lo de rB queda guardado
	cambiar(t, store, rotacionDePrueba("rA"))
	hub := filasDe(t, store, "commander_minigame_hubs", "hub_id", 50)
	if len(hub) != 1 || hub[0]["used_cnt"] != int64(3) {
		t.Errorf("el hub 50 de rA no volvió como estaba: %v", hub)
	}
	act := filasDe(t, store, "commander_activities", "activity_id", 5047)
	if len(act) != 1 || act[0]["data1"] != int64(7) {
		t.Errorf("la actividad 5047 no volvió como estaba: %v", act)
	}
	if n := len(filasDe(t, store, "commander_tasks", "task_id", tarea[0])); n != 1 {
		t.Errorf("la tarea %d no volvió con rA", tarea[0])
	}

	// la misma rotación otra vez: nada cambia
	cambiar(t, store, rotacionDePrueba("rA"))
	if hub := filasDe(t, store, "commander_minigame_hubs", "hub_id", 50); len(hub) != 1 || hub[0]["used_cnt"] != int64(3) {
		t.Errorf("volver a arrancar con la misma rotación tocó el hub: %v", hub)
	}

	// rA -> rB: el hub de rB vuelve con lo suyo
	cambiar(t, store, rotacionDePrueba("rB"))
	if hub := filasDe(t, store, "commander_minigame_hubs", "hub_id", 50); len(hub) != 1 || hub[0]["used_cnt"] != int64(9) {
		t.Errorf("el hub 50 de rB no volvió como estaba: %v", hub)
	}

	// empezar rA de nuevo estando en rB: lo guardado de rA no se restaura
	otra := rotacionDePrueba("rA")
	otra.Restart.ID, otra.Restart.Token = "rA", "ficha-1"
	cambiar(t, store, otra)
	if n := len(filasDe(t, store, "commander_activities", "activity_id", 5047)); n != 0 {
		t.Errorf("rA empezada de nuevo trajo su estado viejo: %d filas", n)
	}
	// la misma ficha no vuelve a empezar: lo que se juegue después queda
	sembrar(t, store, "commander_minigame_hubs", db.SlotRow{"commander_id": id, "hub_id": int64(50), "used_cnt": int64(1), "ultimate": int64(0), "opened_at": int64(0)})
	cambiar(t, store, otra)
	if hub := filasDe(t, store, "commander_minigame_hubs", "hub_id", 50); len(hub) != 1 || hub[0]["used_cnt"] != int64(1) {
		t.Errorf("la ficha de reinicio se aplicó dos veces: %v", hub)
	}
	// y lo apartado sigue en la base (no se pierde nada)
	err := store.InTx(context.Background(), func(q *db.Queries) error {
		var actual rotationCurrent
		if _, err := readSlotJSON(context.Background(), q, rotationCurrentKey, &actual); err != nil {
			return err
		}
		if actual.ID != "rA" || actual.Generation != "prueba" {
			t.Errorf("la rotación actual guardada es %+v", actual)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Una salida en curso en un mapa de un evento que no está abierto se cierra al
// cambiar de rotación; una de campaña queda.
func TestLocal_Rotacion_SalidaEnMapaCerrado(t *testing.T) {
	var cerrado uint32
	for capitulo, actividad := range chapterActIDs() {
		if actividad == 0 {
			continue
		}
		if _, abierta := openActivity(actividad, time.Now()); !abierta {
			cerrado = capitulo
			break
		}
	}
	if cerrado == 0 {
		t.Skip("sin capítulos de eventos cerrados en los datos")
	}
	store := nuevaBase(t)
	uno := nuevoComandante(t, store, time.Now())
	dos := nuevoComandante(t, store, time.Now())
	guardar := func(comandante, capitulo uint32) {
		estado, _ := proto.MarshalOptions{AllowPartial: true}.Marshal(&protobuf.CURRENTCHAPTERINFO{Id: proto.Uint32(capitulo)})
		err := store.InTx(context.Background(), func(q *db.Queries) error {
			return q.SaveChapterState(context.Background(), db.SaveChapterStateParams{CommanderID: comandante, State: estado})
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	guardar(uno.ID, cerrado)
	guardar(dos.ID, 101)
	cambiar(t, store, rotacionDePrueba("rA"))
	err := store.InTx(context.Background(), func(q *db.Queries) error {
		quedan, err := q.ListChapterStateOwners(context.Background())
		if err != nil {
			return err
		}
		if len(quedan) != 1 || quedan[0] != dos.ID {
			t.Errorf("quedan las salidas de %v; se esperaba solo la de campaña (%d)", quedan, dos.ID)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// El pase de Black Friday (7301: config_data son grupos del pase, 1-13; comparte
// misiones con el de 2026, 7306, listado en la otra rotación como en la
// propuesta) y el
// boss rush de la colaboración DAL (50256: config_data son sus series, 1-6) no
// se llevan con la rotación las misiones 1-13 de la campaña ("Clear 1-1"…);
// las de los grupos del pase sí son de la rotación. Una misión de campaña que
// un binario viejo ya guardó en una ranura vuelve solo si no hay fila viva.
func TestLocal_Rotacion_MisionesDeCampanaQuedan(t *testing.T) {
	pase, ok := activityConfigs[7301]
	if !ok || !isPassType(pase.Type) {
		t.Skip("sin el pase 7301 en los datos")
	}
	if tareas := rotationTasksOf(activityConfigs[50256]); len(tareas) != 0 {
		t.Errorf("el boss rush 50256 da tareas %v", tareas)
	}
	if azar, ok := activityConfigs[50344]; ok && len(randomDailyPools()[50344]) > 0 && !slices.Equal(rotationTasksOf(azar), randomDailyPools()[50344]) {
		t.Errorf("las misiones al azar 50344 no llevan su pool: %v", rotationTasksOf(azar))
	}
	delPase := rotationTasksOf(pase)
	if len(delPase) == 0 {
		t.Fatal("el pase 7301 no da las tareas de sus grupos")
	}
	for _, tarea := range delPase {
		if tarea >= 1 && tarea <= 13 {
			t.Fatalf("el pase 7301 da la tarea de campaña %d", tarea)
		}
	}
	config := gamedata.RotationConfig{Active: "rP", Generation: "prueba", Rotations: []gamedata.RotationEntry{
		{ID: "rP", Events: []gamedata.RotationEvent{{Name: "bf", Activities: []uint32{7301, 50256}}}},
		{ID: "rQ", Events: []gamedata.RotationEvent{{Name: "otra", Activities: []uint32{5626, 7306}}}},
	}}
	alcance := rotationScopeOf(config.Rotations[0], config.Rotations)
	for _, tarea := range alcance.Tasks {
		if tarea >= 1 && tarea <= 13 {
			t.Fatalf("el alcance de la rotación tiene la misión de campaña %d", tarea)
		}
	}
	store := nuevaBase(t)
	comandante := nuevoComandante(t, store, time.Now())
	id := int64(comandante.ID)
	cambiar(t, store, config)
	sembrar(t, store, "commander_tasks", db.SlotRow{"commander_id": id, "task_id": int64(5), "progress": int64(1), "accept_time": int64(100), "submit_time": int64(0)})
	sembrar(t, store, "commander_tasks", db.SlotRow{"commander_id": id, "task_id": int64(delPase[0]), "progress": int64(2), "accept_time": int64(100), "submit_time": int64(0)})
	config.Active = "rQ"
	cambiar(t, store, config)
	if n := len(filasDe(t, store, "commander_tasks", "task_id", 5)); n != 1 {
		t.Errorf("la misión de campaña 5 se fue con la rotación: %d filas", n)
	}
	if n := len(filasDe(t, store, "commander_tasks", "task_id", delPase[0])); n != 0 {
		t.Errorf("la tarea %d del pase sigue viva fuera de su rotación", delPase[0])
	}
	// una ranura vieja con la misión 6 de campaña (binario anterior): vuelve
	// solo si no está viva; la 5, viva, gana sobre la guardada
	err := store.InTx(context.Background(), func(q *db.Queries) error {
		var slot rotationSlot
		key := rotationSlotKey(rotationSlotPrefix, "prueba", "rP")
		if _, err := readSlotJSON(context.Background(), q, key, &slot); err != nil {
			return err
		}
		slot.Tables["commander_tasks"] = append(slot.Tables["commander_tasks"],
			db.SlotRow{"commander_id": id, "task_id": int64(6), "progress": int64(3), "accept_time": int64(100), "submit_time": int64(0)},
			db.SlotRow{"commander_id": id, "task_id": int64(5), "progress": int64(9), "accept_time": int64(100), "submit_time": int64(0)})
		return writeSlotJSON(context.Background(), q, key, slot)
	})
	if err != nil {
		t.Fatal(err)
	}
	config.Active = "rP"
	cambiar(t, store, config)
	if filas := filasDe(t, store, "commander_tasks", "task_id", 5); len(filas) != 1 || filas[0]["progress"] != int64(1) {
		t.Errorf("la misión viva 5 fue pisada por la de la ranura: %v", filas)
	}
	if n := len(filasDe(t, store, "commander_tasks", "task_id", 6)); n != 1 {
		t.Errorf("la misión 6 guardada por un binario viejo no volvió: %d filas", n)
	}
	if n := len(filasDe(t, store, "commander_tasks", "task_id", delPase[0])); n != 1 {
		t.Errorf("la tarea %d del pase no volvió con su rotación", delPase[0])
	}
}
