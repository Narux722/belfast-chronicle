//go:build !core

package game

// Los archivos mixtos:
// lo que queda en el motor y lo que va a la capa, encendido y
// apagado. Están partidos, y "enabled" ya no apaga la parte del motor.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

// --- chapterstars.go: estrellas de tipo 3 a 6 (motor) y all_stars_on_win (capa)

func overlayFilas(t *testing.T, tabla string) map[string]json.RawMessage {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(datosReales, "EN", "server", "overlay", tabla+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if rows, ok := m["rows"]; ok {
		m = nil
		if err := json.Unmarshal(rows, &m); err != nil {
			t.Fatal(err)
		}
	}
	for k := range m {
		if len(k) > 0 && k[0] == '_' {
			delete(m, k)
		}
	}
	return m
}

func TestCaract_Mixtos_Overlay(t *testing.T) {
	comprobar := func(t *testing.T) {
		t.Helper()
		filas := overlayFilas(t, "ship_data_template")
		if len(filas) == 0 {
			t.Fatal("overlay de ship_data_template vacío")
		}
		motor := tablaMotor(t, "ship_data_template")
		keys := make([]string, 0, len(filas))
		for k := range filas {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			var v any
			if err := json.Unmarshal(filas[k], &v); err != nil {
				t.Fatal(err)
			}
			if !igualNormal(motor[k], normalizar(v)) {
				t.Errorf("fila %s del overlay distinta en el motor", k)
			}
		}
		t.Logf("%d filas del overlay en ship_data_template", len(keys))
	}
	t.Run("con_reglas", comprobar)
	t.Run("sin_reglas", func(t *testing.T) {
		if !enProcesoAparte(t, map[string]*string{"table_overrides.json": ausente}) {
			return
		}
		comprobar(t)
	})
}
