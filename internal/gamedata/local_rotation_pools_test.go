//go:build !core

package gamedata

// Auditoría estática C, M3: el config_client que deja table_overrides.json
// también nombra el pool propio de la rotación.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/ggmolly/belfast/internal/region"
)

// TestLocal_Rotacion_ConfigClientDeOverrides: overriddenConfigClient devuelve
// el config_client de la última regla activa que elige la actividad por id.
func TestLocal_Rotacion_ConfigClientDeOverrides(t *testing.T) {
	dir := t.TempDir()
	server := filepath.Join(dir, region.Current(), "server")
	if err := os.MkdirAll(server, 0o755); err != nil {
		t.Fatal(err)
	}
	reglas := `{"activity_template": [
		{"ids": [4918], "set": {"config_client": {"id": 3, "rate_tip": ["viejo"]}}},
		{"ids": [4918], "set": {"config_client": {"id": 4, "rate_tip": ["historico"]}}},
		{"ids": [4918], "disabled": true, "set": {"config_client": {"id": 9}}},
		{"ids": [5401], "set": {"time": "always"}}
	]}`
	if err := os.WriteFile(filepath.Join(server, overridesFile), []byte(reglas), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BELFAST_DATA", dir)
	var client map[string]any
	if raw := overriddenConfigClient(4918); json.Unmarshal(raw, &client) != nil || client["id"] != float64(4) {
		t.Errorf("4918: %s, quería el de id 4 (la última regla activa)", raw)
	}
	if raw := overriddenConfigClient(5401); raw != nil {
		t.Errorf("5401 no tiene config_client en las reglas: %s", raw)
	}
}
