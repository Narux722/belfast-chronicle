//go:build !core

package gamedata

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// TestLocal_Rotation_BossBattlesOfAClosedRun: an open boss battle page gets the
// rotation's window whether its battle time is still the official run's or
// already "stop" (Reflections of the Oasis, Spring Auction Adventure); one that
// is always open keeps its own.
func TestLocal_Rotation_BossBattlesOfAClosedRun(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BELFAST_DATA", dir)
	tables := filepath.Join(dir, "EN", "ShareCfg")
	if err := os.MkdirAll(tables, 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{"1": {"time": "stop"}, "2": {"time": [[[2024, 1, 30], [0, 0, 0]], [[2024, 2, 21], [23, 59, 59]]]}, "3": {"time": "always"}, "4": {"time": "stop"}}`
	if err := os.WriteFile(filepath.Join(tables, "activity_event_worldboss.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	official := map[uint32]activityRow{
		10: {Type: 52, ConfigID: 1, ConfigData: json.RawMessage(`[]`)},
		20: {Type: 52, ConfigID: 2, ConfigData: json.RawMessage(`[]`)},
		30: {Type: 52, ConfigID: 3, ConfigData: json.RawMessage(`[]`)},
		40: {Type: 52, ConfigID: 4, ConfigData: json.RawMessage(`[]`)}, // not in the rotation
	}
	if got, want := worldBossConfigs([]uint32{20, 10, 30}, official), []uint32{1, 2}; !slices.Equal(got, want) {
		t.Errorf("boss battles opened: %v, wanted %v", got, want)
	}
}
