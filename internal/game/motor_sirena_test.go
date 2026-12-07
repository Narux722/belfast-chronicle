package game

import (
	"maps"
	"slices"
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestOraculo_Sirena_RaicesDeLaHistoria: las misiones de
// historia que solo dan eventos raíz (eventos de "mapas" que
// world_chapter_random no tiene, que ningún efecto pone ni ninguna misión
// nombra) son las cinco que el motor pone, cada una con la misión que la
// precede. Y ninguna otra misión de historia depende de un evento raíz que
// el motor ignore: o la encadena un next_task o la da una raíz conocida.
func TestOraculo_Sirena_RaicesDeLaHistoria(t *testing.T) {
	esperadas := map[uint32][2]uint32{ // misión: {raíz, la misión que la precede (0: la espera otra)}
		2010: {20900, 2004},
		2110: {21900, 2105},
		2210: {22900, 2205},
		2310: {23600, 2305},
		2150: {21000, 0},
	}
	if got := slices.Sorted(maps.Keys(worldStoryRoots())); !slices.Equal(got, slices.Sorted(maps.Keys(esperadas))) {
		t.Fatalf("misiones con raíz: %v, se esperaban %v", got, slices.Sorted(maps.Keys(esperadas)))
	}
	for task, e := range esperadas {
		root := worldStoryRoots()[task]
		if root.event != e[0] || root.after != e[1] {
			t.Errorf("misión %d: raíz %d tras %d, se esperaba %d tras %d", task, root.event, root.after, e[0], e[1])
		}
	}
	if chain := worldStoryRoots()[2150].chain; !slices.Contains(chain, 21010) || !slices.Contains(chain, 21020) {
		t.Errorf("la cadena de 21000 tiene que incluir 21010 y 21020: %v", chain)
	}

	// las misiones de historia que da cada evento huérfano de un "mapa" que no existe
	encadenadas := map[uint32]bool{}
	for _, config := range worldTasks {
		for _, id := range config.NextTask {
			encadenadas[id] = true
		}
	}
	for _, id := range slices.Sorted(maps.Keys(worldEvents)) {
		family := id / 100
		if family < 200 || family >= 1000 || worldSpawnedEvents[id] || worldTaskEvents[id] {
			continue
		}
		if _, ok := worldRandomMaps[family]; ok {
			continue
		}
		for _, task := range storyTasksGiven(storyChain(id, nil)) {
			if _, ok := worldStoryRoots()[task]; !ok && !encadenadas[task] {
				t.Errorf("la misión de historia %d solo la da el evento huérfano %d, que el motor no pone", task, id)
			}
		}
	}
}

// TestMotor_Sirena_SeAbrenSolos: lo comprado con open_directly (los 21
// usage_drop que venden los puertos) llega abierto: un logger R5 da
// coordenadas, no el logger; lo que no lo tiene llega tal cual.
func TestMotor_Sirena_SeAbrenSolos(t *testing.T) {
	if n := len(worldOpenDirectly()); n != 21 {
		t.Errorf("%d ítems con open_directly, se esperaban 21", n)
	}
	got := openDirectly([]*protobuf.DROPINFO{dropInfo(dropTypeWorldItem, 2005, 2), dropInfo(dropTypeWorldItem, 102, 1)})
	for _, drop := range got {
		if drop.GetId() == 2005 {
			t.Errorf("el logger 2005 llegó sin abrir: %v", got)
		}
	}
	if !slices.ContainsFunc(got, func(d *protobuf.DROPINFO) bool { return d.GetId() == 102 }) {
		t.Errorf("el Data Logger (sin open_directly) se perdió: %v", got)
	}
	if !slices.ContainsFunc(got, func(d *protobuf.DROPINFO) bool {
		return d.GetType() == dropTypeWorldItem && worldItems[d.GetId()].Usage == "usage_world_map"
	}) {
		t.Errorf("el logger no dio coordenadas: %v", got)
	}
}

