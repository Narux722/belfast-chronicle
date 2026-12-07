//go:build !core

package game

// Invariantes críticos: lo que ningún cambio puede romper.

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// Las reglas de table_overrides.json cambian las tablas cargadas en memoria;
// los archivos de las tablas quedan como estaban. Con la regla apagada
// ("disabled": true) la tabla es la del archivo.
func TestCaract_Overrides_EnMemoria(t *testing.T) {
	leerArchivo := func(t *testing.T) (int, []byte) {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(datosPrueba, "EN", "ShareCfg", "gameset.json"))
		if err != nil {
			t.Fatal(err)
		}
		var filas map[string]struct {
			KeyValue int `json:"key_value"`
		}
		if err := json.Unmarshal(raw, &filas); err != nil {
			t.Fatal(err)
		}
		return filas["max_oil"].KeyValue, raw
	}
	t.Run("encendida", func(t *testing.T) {
		enArchivo, antes := leerArchivo(t)
		gameset, err := gamedata.Gameset()
		if err != nil {
			t.Fatal(err)
		}
		if gameset["max_oil"] != 999999 {
			t.Fatalf("max_oil en memoria %d, la regla dice 999999", gameset["max_oil"])
		}
		if enArchivo == 999999 {
			t.Fatal("el archivo ya tiene 999999: la prueba no distingue")
		}
		_, despues := leerArchivo(t)
		if !bytes.Equal(antes, despues) {
			t.Fatal("gameset.json cambió en disco")
		}
		real, err := os.ReadFile(filepath.Join(datosReales, "EN", "ShareCfg", "gameset.json"))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(real, despues) {
			t.Fatal("la copia de gameset.json no es igual a la real")
		}
	})
	t.Run("apagada", func(t *testing.T) {
		raw, err := os.ReadFile(filepath.Join(datosReales, "EN", "server", "table_overrides.json"))
		if err != nil {
			t.Fatal(err)
		}
		var reglas map[string]json.RawMessage
		if err := json.Unmarshal(raw, &reglas); err != nil {
			t.Fatal(err)
		}
		var gameset []map[string]any
		if err := json.Unmarshal(reglas["gameset"], &gameset); err != nil {
			t.Fatal(err)
		}
		for _, regla := range gameset {
			regla["disabled"] = true
		}
		reglas["gameset"], _ = json.Marshal(gameset)
		nuevo, _ := json.Marshal(reglas)
		if !enProcesoAparte(t, map[string]*string{"table_overrides.json": texto(string(nuevo))}) {
			return
		}
		enArchivo, _ := leerArchivo(t)
		gs, err := gamedata.Gameset()
		if err != nil {
			t.Fatal(err)
		}
		if int(gs["max_oil"]) != enArchivo {
			t.Fatalf("con la regla apagada max_oil %d, el archivo dice %d", gs["max_oil"], enArchivo)
		}
	})
}
