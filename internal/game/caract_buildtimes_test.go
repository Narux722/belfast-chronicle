//go:build !core

package game

// Tiempos de construcción agregados (build_times.local.json,
// motor con valores sin fuente). Ahora: las wikis en
// build_times.wiki.json (motor) y la mediana en build_times.local.json (capa,
// con "enabled").

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// tiemposDe lee un JSON de tiempos (id -> segundos, sin "_comment").
func tiemposDe(t *testing.T, nombre string) map[uint32]uint32 {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(datosReales, "EN", "server", nombre))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	out := map[uint32]uint32{}
	for k, v := range m {
		id, err := strconv.ParseUint(k, 10, 32)
		if err != nil {
			continue
		}
		var s uint32
		if json.Unmarshal(v, &s) == nil {
			out[uint32(id)] = s
		}
	}
	return out
}

// tiemposWiki lee build_times.wiki.json (id -> segundos).
func tiemposWiki(t *testing.T) map[uint32]uint32 {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(datosReales, "EN", "server", "build_times.wiki.json"))
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Times map[string]struct {
			Seconds uint32 `json:"seconds"`
		} `json:"times"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	out := map[uint32]uint32{}
	for k, v := range file.Times {
		if id, err := strconv.ParseUint(k, 10, 32); err == nil {
			out[uint32(id)] = v.Seconds
		}
	}
	return out
}

func TestCaract_BuildTimes_Local(t *testing.T) {
	oficial := tiemposDe(t, "build_times.json")
	wiki := tiemposWiki(t)
	local := tiemposDe(t, "build_times.local.json")
	if len(oficial) == 0 || len(local) == 0 || len(wiki) == 0 {
		t.Fatal("faltan los tiempos")
	}
	// los de la wiki que el oficial no tiene (motor)
	deWiki := 0
	for id := range wiki {
		if _, ok := oficial[id]; !ok {
			deWiki++
		}
	}
	t.Run("config_real", func(t *testing.T) {
		// la carga de TestMain: los oficiales más los locales que faltan
		for id, s := range oficial {
			if buildTimes[id] != s {
				t.Errorf("%d: %d, el oficial dice %d", id, buildTimes[id], s)
			}
		}
		for id, s := range wiki {
			if _, ok := oficial[id]; !ok && buildTimes[id] != s {
				t.Errorf("%d: %d, la wiki dice %d", id, buildTimes[id], s)
			}
		}
		agregados := 0
		for id, s := range local {
			if _, ok := oficial[id]; ok || s == 0 {
				continue
			}
			if _, ok := wiki[id]; ok {
				continue
			}
			agregados++
			if buildTimes[id] != s {
				t.Errorf("%d: %d, el local dice %d", id, buildTimes[id], s)
			}
		}
		if len(buildTimes) != len(oficial)+deWiki+agregados {
			t.Errorf("%d tiempos, se esperaban %d + %d + %d", len(buildTimes), len(oficial), deWiki, agregados)
		}
		t.Logf("%d oficiales, %d de las wikis, %d agregados por build_times.local.json", len(oficial), deWiki, agregados)
	})
	t.Run("sin_local", func(t *testing.T) {
		if err := conConfig(t, "build_times.local.json", ausente, loadBuildTimes); err != nil {
			t.Fatal(err)
		}
		if len(buildTimes) != len(oficial)+deWiki {
			t.Fatalf("%d tiempos, el oficial y las wikis tienen %d", len(buildTimes), len(oficial)+deWiki)
		}
	})
	t.Run("no_reemplaza", func(t *testing.T) {
		var id, s uint32
		for id, s = range oficial {
			break
		}
		contenido := `{"_comment": "prueba", "enabled": true, "` + strconv.Itoa(int(id)) + `": ` + strconv.Itoa(int(s)+1) + `, "999999": 0, "999998": 60}`
		if err := conConfig(t, "build_times.local.json", texto(contenido), loadBuildTimes); err != nil {
			t.Fatal(err)
		}
		if buildTimes[id] != s {
			t.Errorf("%d: %d, el local no reemplaza el oficial %d", id, buildTimes[id], s)
		}
		if _, ok := buildTimes[999999]; ok {
			t.Error("un tiempo 0 no se agrega")
		}
		if buildTimes[999998] != 60 {
			t.Errorf("999998: %d, se esperaba 60", buildTimes[999998])
		}
	})
	t.Run("roto", func(t *testing.T) {
		err := conConfig(t, "build_times.local.json", jsonRoto, loadBuildTimes)
		if err == nil || !strings.Contains(err.Error(), "build times (local)") {
			t.Fatalf("error %v", err)
		}
		// lo oficial y lo de las wikis quedó cargado
		if len(buildTimes) != len(oficial)+deWiki {
			t.Fatalf("%d tiempos, el oficial y las wikis tienen %d", len(buildTimes), len(oficial)+deWiki)
		}
	})
}

// TestMotor_Construccion_Tiempos: las naves de banner con tiempo en las wikis
// (build_times.wiki.json) lo usan en el motor; la capa apagada no agrega
// la mediana, y prendida solo completa las que no tienen ninguna fuente.
func TestMotor_Construccion_Tiempos(t *testing.T) {
	wiki := tiemposWiki(t)
	if len(wiki) != 20 {
		t.Fatalf("%d naves en build_times.wiki.json, la colecta encontró 20", len(wiki))
	}
	// Nagato (305051): 04:20:00 en la wiki JP (イベント31 y 71)
	if wiki[305051] != 15600 || buildTimes[305051] != 15600 {
		t.Errorf("Nagato: wiki %d, motor %d; la wiki JP dice 15600", wiki[305051], buildTimes[305051])
	}
	if err := conConfig(t, "build_times.local.json", texto(`{"enabled": false, "305061": 7200}`), loadBuildTimes); err != nil {
		t.Fatal(err)
	}
	if _, ok := buildTimes[305061]; ok {
		t.Error("Mutsu (sin fuente) con la capa apagada: no tiene tiempo")
	}
	if err := conConfig(t, "build_times.local.json", texto(`{"enabled": true, "305061": 7200, "305051": 1}`), loadBuildTimes); err != nil {
		t.Fatal(err)
	}
	if buildTimes[305061] != 7200 || buildTimes[305051] != 15600 {
		t.Errorf("capa prendida: Mutsu %d (7200), Nagato %d (la wiki, 15600)", buildTimes[305061], buildTimes[305051])
	}
}
