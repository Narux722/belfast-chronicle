//go:build !core

package game

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// TestLocal_Events_PTOfTheActiveRotation: the activities that pay
// event_pt_drops.json's points are open in their rotations and closed in the
// others: on changing rotation a coin stops dropping and the new one starts.
func TestLocal_Events_PTOfTheActiveRotation(t *testing.T) {
	raw, err := gamedata.ServerFile("event_rotation.json")
	if err != nil || raw == nil {
		t.Skip("no event_rotation.json")
	}
	var file struct {
		Active    string `json:"active"`
		Rotations []struct {
			ID     string `json:"id"`
			Events []struct {
				Activities []uint32 `json:"activities"`
			} `json:"events"`
		} `json:"rotations"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	rotations := map[uint32][]string{}
	for _, rotation := range file.Rotations {
		for _, event := range rotation.Events {
			for _, id := range event.Activities {
				rotations[id] = append(rotations[id], rotation.ID)
			}
		}
	}
	for _, entries := range eventPTDropsWithoutClient() {
		for _, entry := range entries {
			_, open := openActivity(entry[0], time.Now())
			if active := slices.Contains(rotations[entry[0]], file.Active); open != active {
				t.Errorf("activity %d (rotations %v, active %s): open %v", entry[0], rotations[entry[0]], file.Active, open)
			}
		}
	}
}
