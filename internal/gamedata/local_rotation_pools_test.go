//go:build !core

package gamedata

// The config_client table_overrides.json leaves also names the rotation's
// own pool.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/ggmolly/belfast/internal/region"
)

// TestLocal_Rotation_ConfigClientOfOverrides: overriddenConfigClient returns
// the config_client of the last active rule that picks the activity by id.
func TestLocal_Rotation_ConfigClientOfOverrides(t *testing.T) {
	dir := t.TempDir()
	server := filepath.Join(dir, region.Current(), "server")
	if err := os.MkdirAll(server, 0o755); err != nil {
		t.Fatal(err)
	}
	rules := `{"activity_template": [
		{"ids": [4918], "set": {"config_client": {"id": 3, "rate_tip": ["old"]}}},
		{"ids": [4918], "set": {"config_client": {"id": 4, "rate_tip": ["historico"]}}},
		{"ids": [4918], "disabled": true, "set": {"config_client": {"id": 9}}},
		{"ids": [5401], "set": {"time": "always"}}
	]}`
	if err := os.WriteFile(filepath.Join(server, overridesFile), []byte(rules), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BELFAST_DATA", dir)
	var client map[string]any
	if raw := overriddenConfigClient(4918); json.Unmarshal(raw, &client) != nil || client["id"] != float64(4) {
		t.Errorf("4918: %s, wanted that of id 4 (the last active rule)", raw)
	}
	if raw := overriddenConfigClient(5401); raw != nil {
		t.Errorf("5401 has no config_client in the rules: %s", raw)
	}
}
