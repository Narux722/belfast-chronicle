//go:build !core

package game

// Conteo de Daily Raids que ve el juego (dailylevels.go y
// dailyraidsplus.go): SC_13201.count_list con client_limit 0 (juego
// oficial) y 10 (juego con el mod daily-raids-10), y con la función apagada.

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// conCampos es el JSON real de server\<nombre> con estos campos cambiados.
func conCampos(t *testing.T, nombre string, cambios map[string]any) *string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(datosReales, "EN", "server", nombre))
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		t.Fatal(err)
	}
	for k, v := range cambios {
		m[k] = v
	}
	out, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return texto(string(out))
}

