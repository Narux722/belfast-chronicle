//go:build !core

package gamedata

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

// TestLocal_Rotation_RaidsOfItsMissions: with the data of the repo, a rotation with
// one of the lists of Emergency Module Development missions has the raid they ask
// for open while they are, in the table the server and the game read. Its own dates
// are those of its last official week.
func TestLocal_Rotation_RaidsOfItsMissions(t *testing.T) {
	t.Setenv("BELFAST_DATA", filepath.Join("..", "..", "data"))
	raw, err := tableWithRuns("activity_template")
	if err != nil {
		t.Fatal(err)
	}
	activities, err := rows[map[string]json.RawMessage](raw)
	if err != nil {
		t.Fatal(err)
	}
	window := json.RawMessage(`[[[2030,1,1],[0,0,0]],[[2030,12,31],[23,59,59]]]`)
	const raid = 801
	for _, test := range []struct {
		name string
		open []uint32
		want bool
	}{
		{"the missions of December 2026", []uint32{51165}, true},
		{"the first ones, a run the client deleted", []uint32{4728}, true},
		{"an event's missions, which don't ask for it", []uint32{51215}, false},
		{"nothing open", nil, false},
	} {
		rules, err := raidRules("r00", test.open, activities, window)
		if err != nil {
			t.Fatal(err)
		}
		if !test.want {
			if len(rules) != 0 {
				t.Errorf("%s: opens %+v", test.name, rules)
			}
			continue
		}
		if len(rules) != 1 || len(rules[0].IDs) != 1 || rules[0].IDs[0] != raid || string(rules[0].Set["limit_period"]) != string(window) {
			t.Errorf("%s: %+v, want %d open in the rotation's window", test.name, rules, raid)
			continue
		}
		table, err := tableWithRuns("expedition_daily_template")
		if err != nil {
			t.Fatal(err)
		}
		if table, _, _, err = applyRules("expedition_daily_template", table, rules); err != nil {
			t.Fatal(err)
		}
		raids, err := rows[struct {
			Period json.RawMessage `json:"limit_period"`
		}](table)
		if err != nil {
			t.Fatal(err)
		}
		var got, want any
		if json.Unmarshal(raids[raid].Period, &got) != nil || json.Unmarshal(window, &want) != nil {
			t.Fatalf("limit_period %s", raids[raid].Period)
		}
		if a, b := mustJSON(t, got), mustJSON(t, want); a != b {
			t.Errorf("%s: the raid's window is %s, want %s", test.name, a, b)
		}
	}
}

// TestLocal_Rotation_IslandMissionsOfItsEvents: the missions the island keeps for an
// event are open with its page: the points of Tactical Simulation and the seven days
// of Core Sync.
func TestLocal_Rotation_IslandMissionsOfItsEvents(t *testing.T) {
	t.Setenv("BELFAST_DATA", filepath.Join("..", "..", "data"))
	raw, err := tableWithRuns("activity_template")
	if err != nil {
		t.Fatal(err)
	}
	activities, err := rows[map[string]json.RawMessage](raw)
	if err != nil {
		t.Fatal(err)
	}
	window := json.RawMessage(`[[[2030,1,1],[0,0,0]],[[2030,12,31],[23,59,59]]]`)
	for _, test := range []struct {
		name        string
		open        uint32
		first, last uint32
		count       int
	}{
		{"the points of Tactical Simulation", 990015, 90001001, 90001020, 13},
		{"Core Sync", 990021, 90002001, 90002007, 7},
		{"the daily missions of Tactical Simulation, which are the game's own", 990014, 0, 0, 0},
		{"a season of the island", 990031, 0, 0, 0},
	} {
		rules, err := islandTaskRules("r00", []uint32{test.open}, activities, window)
		if err != nil {
			t.Fatal(err)
		}
		if test.count == 0 {
			if len(rules) != 0 {
				t.Errorf("%s: opens %+v", test.name, rules)
			}
			continue
		}
		if len(rules) != 1 || len(rules[0].IDs) != test.count || rules[0].IDs[0] != test.first || rules[0].IDs[test.count-1] != test.last || string(rules[0].Set["unlock_time"]) != string(window) {
			t.Errorf("%s: %+v, want %d missions from %d to %d", test.name, rules, test.count, test.first, test.last)
		}
	}
}

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
