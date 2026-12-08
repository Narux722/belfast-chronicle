package game

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestOraculo_ArchivosBossRush_Datos: los archivos de boss rush del servidor
// son las filas de re_map_template del cliente que se juegan por su actividad
// (activity_type 3 o 4), con sus series y el progreso de cada una.
func TestOraculo_ArchivosBossRush_Datos(t *testing.T) {
	cliente := tablaCliente(t, "re_map_template")
	rushes, err := archiveRushes()
	if err != nil {
		t.Fatal(err)
	}
	vistos := 0
	for id, fila := range cliente {
		row, _ := fila.(map[string]any)
		if row == nil {
			continue
		}
		tipo, _ := row["activity_type"].(float64)
		actividad, _ := row["activity_id"].(float64)
		if tipo != remasterTypeSEA && tipo != remasterTypeSIA {
			continue
		}
		vistos++
		rush, ok := rushes[uint32(actividad)]
		// las listas del cliente llegan como mapas de posición (normalizar)
		series, _ := row["config_data"].(map[string]any)
		progreso, _ := row["chapter_progress"].(map[string]any)
		if !ok || len(rush.series) != len(series) || len(rush.progress) != len(progreso) || len(series) == 0 {
			t.Fatalf("re_map_template %s (actividad %v): %+v en el servidor, %v y %v en el cliente", id, actividad, rush, series, progreso)
		}
		for i := range rush.series {
			lugar := strconv.Itoa(i + 1)
			if float64(rush.series[i]) != series[lugar] || float64(rush.progress[i]) != progreso[lugar] {
				t.Errorf("re_map_template %s: serie %d, %v/%v en el cliente y %d/%d en el servidor", id, i, series[lugar], progreso[lugar], rush.series[i], rush.progress[i])
			}
		}
		if permanentType(uint32(actividad)) != permanentTypeRemaster {
			t.Errorf("la actividad %v no es un archivo permanente", actividad)
		}
	}
	if vistos == 0 || vistos != len(rushes) {
		t.Fatalf("%d archivos de boss rush en el cliente, %d en el servidor", vistos, len(rushes))
	}
}

// TestMotor_ArchivosBossRush_Progreso: el progreso de un archivo de boss rush
// sale de las series pasadas, va en SC_11210 y CS_11216 se responde 0 cuando
// el juego manda ese progreso (o menos); más de lo que el servidor cuenta, u
// otra actividad, se rechaza.
func TestMotor_ArchivosBossRush_Progreso(t *testing.T) {
	oficial(t)
	game := nuevoJuego(t)
	commander := nuevoComandante(t, game.DB, time.Now())
	ctx := context.Background()
	rushes, err := archiveRushes()
	if err != nil {
		t.Fatal(err)
	}
	var actividad uint32
	var rush archiveRush
	for id, r := range rushes {
		if len(r.series) >= 2 && (actividad == 0 || id < actividad) {
			actividad, rush = id, r
		}
	}
	if actividad == 0 {
		t.Fatal("sin archivos de boss rush en los datos")
	}
	registrar := func(act, progreso uint32) uint32 {
		t.Helper()
		client := clienteFalso(commander.ID)
		if err := game.handleArchiveProgress(client, &protobuf.CS_11216{ActId: proto.Uint32(act), Progress: proto.Uint32(progreso)}); err != nil {
			t.Fatal(err)
		}
		for _, e := range enviados(t, client) {
			if msg, ok := e.Msg.(*protobuf.SC_11217); ok {
				return msg.GetResult()
			}
		}
		t.Fatal("sin SC_11217")
		return 0
	}
	enviado := func() map[uint32]uint32 {
		t.Helper()
		state, err := permanentState(ctx, game.DB.Queries, commander.ID)
		if err != nil {
			t.Fatal(err)
		}
		progreso := map[uint32]uint32{}
		for _, kv := range state.GetProgress() {
			progreso[kv.GetKey()] = kv.GetValue()
		}
		return progreso
	}

	if got := enviado(); len(got) != 0 {
		t.Fatalf("progreso sin haber jugado: %v", got)
	}
	if r := registrar(actividad, rush.progress[0]); r == 0 {
		t.Fatal("se aceptó un progreso sin ninguna serie pasada")
	}
	// la primera serie pasada con una flota, la segunda con varias
	if err := game.DB.SetActivityKeyValue(ctx, commander.ID, actividad, bossRushPassedSingle, rush.series[0], 1); err != nil {
		t.Fatal(err)
	}
	if r := registrar(actividad, rush.progress[0]); r != 0 {
		t.Fatalf("CS_11216 con el progreso de la primera serie: result %d", r)
	}
	if r := registrar(actividad, rush.progress[1]); r == 0 {
		t.Fatal("se aceptó el progreso de una serie que no se pasó")
	}
	if err := game.DB.SetActivityKeyValue(ctx, commander.ID, actividad, bossRushPassedMulti, rush.series[1], 1); err != nil {
		t.Fatal(err)
	}
	if r := registrar(actividad, rush.progress[1]); r != 0 {
		t.Fatalf("CS_11216 con el progreso de la segunda serie: result %d", r)
	}
	if got := enviado(); len(got) != 1 || got[actividad] != rush.progress[1] {
		t.Fatalf("SC_11210 progress: %v, quería %d en la actividad %d", got, rush.progress[1], actividad)
	}
	if r := registrar(21, 0); r == 0 {
		t.Fatal("se aceptó el progreso de una actividad que no es un archivo de boss rush")
	}
}
