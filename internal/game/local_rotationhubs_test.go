//go:build !core

package game

// The hub of a minigame shared by two events points to the active
// rotation's activity (layer, gamedata/local_rotation.go).

import (
	"encoding/json"
	"os"
	"testing"
)

// withRotationActive runs the rest of the test in another process with the
// rotation active since today; false in the process that launched it.
func withRotationActive(t *testing.T, rotation string, extra ...map[string]*string) bool {
	t.Helper()
	path, err := pathServer("event_rotation.json")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var config map[string]any
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}
	config["active"] = rotation
	config["activated_at"] = todayOfTheServer()
	fresh, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]*string{"event_rotation.json": text(string(fresh))}
	for _, m := range extra {
		for k, v := range m {
			files[k] = v
		}
	}
	return inProcessApart(t, files)
}

// rotationWith is the id of the event_rotation.json rotation that opens the
// activity ("" if none): the tests do not depend on how the rotations are
// numbered (the chronological line renumbers them).
func rotationWith(t *testing.T, activity uint32, without ...uint32) string {
	t.Helper()
	path, err := pathServer("event_rotation.json")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Rotations []struct {
			ID     string `json:"id"`
			Events []struct {
				Activities []uint32 `json:"activities"`
			} `json:"events"`
		} `json:"rotations"`
	}
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}
	for _, r := range config.Rotations {
		has, excluded := false, false
		for _, e := range r.Events {
			for _, a := range e.Activities {
				if a == activity {
					has = true
				}
				for _, x := range without {
					if a == x {
						excluded = true
					}
				}
			}
		}
		if has && !excluded {
			return r.ID
		}
	}
	return ""
}

// withRotationOf leaves active since day `from` the rotation that opens the
// activity and runs the rest of the test in another process (false in the
// one that launched it). If no rotation opens it, the test goes on in this
// process with the data as it is.
func withRotationOf(t *testing.T, activity uint32, from string) bool {
	t.Helper()
	if isChild {
		return true
	}
	rot := rotationWith(t, activity)
	if rot == "" {
		return true
	}
	path, err := pathServer("event_rotation.json")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var config map[string]any
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}
	config["active"] = rot
	config["activated_at"] = from
	delete(config, "resumed_at")
	delete(config, "started")
	fresh, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	return inProcessApart(t, map[string]*string{"event_rotation.json": text(string(fresh))})
}

// TestLocal_Rotation_HubOfSailBoatInR03: hub 50 (Sail Boat) points to 5626
// (Tempesta and the Sleeping Sea, r06) in client 9.3.397; with r03 active its
// minigame is 5047 (Fountain of Youth) and the hub moves to 5047, so the
// server gives tickets and the game does not stay at round 0
// (SailBoatEquipUI:showUI, game_equip_round[0]).
func TestLocal_Rotation_HubOfSailBoatInR03(t *testing.T) {
	rot := rotationWith(t, 5047, 5626) // the Fountain of Youth one (r03 in the old numbering)
	if rot == "" {
		t.Skip("no rotation opens 5047 without 5626")
	}
	if !withRotationActive(t, rot) {
		return
	}
	if got := miniGameHub[50].ActID; got != 5047 {
		t.Fatalf("hub 50 with %s: act_id %d, expected 5047", rot, got)
	}
}

// TestLocal_Rotation_HubOfSailBoatInR06: with r06 (where 5626 is open) the
// hub stays as in the client.
func TestLocal_Rotation_HubOfSailBoatInR06(t *testing.T) {
	rot := rotationWith(t, 5626) // the Tempesta and the Sleeping Sea one (r06 in the old numbering)
	if rot == "" {
		t.Skip("no rotation opens 5626")
	}
	if !withRotationActive(t, rot) {
		return
	}
	if got := miniGameHub[50].ActID; got != 5626 {
		t.Fatalf("hub 50 with %s: act_id %d, expected 5626 (the client's)", rot, got)
	}
}
