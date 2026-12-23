//go:build !core

package game

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// TestLocal_Rotation_BossScenes: every event boss a rotation opens (activity type 52)
// names its own screen: the client has one a boss, with that boss's art and rewards, and
// a row of 2022, from before it chose the screen by it, names none. Two bosses with the
// same screen means one of them shows the other's: Fight On, Royal Maids! (Part 3) opened
// Bristol's instead of Albion's.
func TestLocal_Rotation_BossScenes(t *testing.T) {
	rotations := openedByRotations(t)
	bosses, err := gamedata.Table[struct {
		Boss []uint32 `json:"boss_id"`
	}]("activity_event_worldboss")
	if err != nil {
		t.Fatal(err)
	}
	rows, err := gamedata.Table[struct {
		Type   uint32          `json:"type"`
		Config uint32          `json:"config_id"`
		Client json.RawMessage `json:"config_client"`
	}]("activity_template")
	if err != nil {
		t.Fatal(err)
	}
	// the rows that came without one, with who each event's boss is: "Fight the world boss
	// Bristol" (the notes of 2022-01-27), Joffre (2022-06-30) and Albion, whose Exercise
	// Report its shop sells (2022-10-27)
	bossOf := map[uint32]string{4221: "ActivityBossBristolScene", 4435: "ActivityBossJofferScene", 4552: "ActivityBossAlbionScene"}
	owner, open := map[string]uint32{}, 0
	for id, row := range rows {
		if row.Type != activityTypeBossBattleMark2 {
			continue
		}
		var client struct {
			Scene string `json:"scene"`
		}
		_ = json.Unmarshal(row.Client, &client) // "" when it has none
		if rotations[id] != "" {
			open++
			if client.Scene == "" {
				t.Errorf("%d (%s) names no screen", id, rotations[id])
			}
			if want := bossOf[id]; want != "" && client.Scene != want {
				t.Errorf("%d (%s) opens %s, not %s", id, rotations[id], client.Scene, want)
			}
		}
		if client.Scene == "" || len(bosses[row.Config].Boss) == 0 {
			continue
		}
		boss := bosses[row.Config].Boss[0]
		if other := owner[client.Scene]; other != 0 && other != boss {
			t.Errorf("%d (%s): %s is the screen of another boss", id, rotations[id], client.Scene)
		}
		owner[client.Scene] = boss
	}
	if open < 9 {
		t.Errorf("only %d bosses in the rotations", open)
	}
}

// openedByRotations is the rotation that opens each activity.
func openedByRotations(t *testing.T) map[uint32]string {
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
	rotations := map[uint32]string{}
	for _, rotation := range config.Rotations {
		for _, event := range rotation.Events {
			for _, id := range event.Activities {
				rotations[id] = rotation.ID
			}
		}
	}
	return rotations
}
