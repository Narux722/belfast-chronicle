//go:build !core

package gamedata

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"testing"
)

// TestLocal_Rotation_MapsOfTheEventThatListsThem: a map bound to a closed run
// goes to the open maps activity that lists its chapters; one whose chapters
// only name that activity (the client's rows of Tempesta and Islas de
// Libertad) stays with its own event.
func TestLocal_Rotation_MapsOfTheEventThatListsThem(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BELFAST_DATA", dir)
	tables := filepath.Join(dir, "EN", "ShareCfg")
	if err := os.MkdirAll(tables, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"chapter_template":       `{"11": {"map": 1, "act_id": 500}, "21": {"map": 2, "act_id": 500}, "31": {"map": 3, "act_id": 900}}`,
		"expedition_data_by_map": `{"1": {"on_activity": 500}, "2": {"on_activity": 400}, "3": {"on_activity": 900}}`,
	} {
		if err := os.WriteFile(filepath.Join(tables, name+".json"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	official := map[uint32]activityRow{
		400: {Type: activityTypeEventMaps, ConfigData: json.RawMessage(`[21]`)},
		500: {Type: activityTypeEventMaps, ConfigData: json.RawMessage(`[11]`)},
		600: {Type: activityTypeEventMaps, ConfigData: json.RawMessage(`[31]`)},
	}
	opened := map[uint32]bool{500: true, 600: true}
	events := []RotationEvent{{Name: "a", Activities: []uint32{500}}, {Name: "b", Activities: []uint32{600}}}
	// 31 is bound by the rotation to 600, which lists it (rotationChapters)
	got, err := rotationMaps(events, opened, official, map[uint32]uint32{31: 600})
	if err != nil {
		t.Fatal(err)
	}
	if want := (map[uint32]uint32{3: 600}); !maps.Equal(got, want) {
		t.Errorf("maps moved: %v, wanted %v", got, want)
	}
}
