//go:build !core

package game

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// openRotation opens the activities of a rotation and closes the rest of the
// rotations' ones, whatever the data's active one.
func openRotation(t *testing.T, id string) {
	t.Helper()
	raw, err := gamedata.ServerFile("event_rotation.json")
	if err != nil || raw == nil {
		t.Skip("no event_rotation.json")
	}
	var file struct {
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
	mine := map[uint32]bool{}
	var others []uint32
	for _, rotation := range file.Rotations {
		for _, event := range rotation.Events {
			for _, activity := range event.Activities {
				if rotation.ID == id {
					mine[activity] = true
				} else {
					others = append(others, activity)
				}
			}
		}
	}
	for _, activity := range others {
		if _, ok := activityConfigs[activity]; ok && !mine[activity] {
			closeTestActivity(t, activity)
		}
	}
	for activity := range mine {
		if config, ok := activityConfigs[activity]; ok {
			openTestActivity(t, activity, config.Type)
		}
	}
}

// rotationIDs are the rotations of the data.
func rotationIDs(t *testing.T) []string {
	t.Helper()
	raw, err := gamedata.ServerFile("event_rotation.json")
	if err != nil || raw == nil {
		t.Skip("no event_rotation.json")
	}
	var file struct {
		Rotations []struct {
			ID string `json:"id"`
		} `json:"rotations"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, rotation := range file.Rotations {
		ids = append(ids, rotation.ID)
	}
	return ids
}

// rotationEntry is a rotation of the data, with the file.
func rotationEntry(t *testing.T, id string) (gamedata.RotationConfig, gamedata.RotationEntry) {
	t.Helper()
	config, _, ok, err := gamedata.ReadRotation()
	if err != nil || !ok {
		t.Skip("no rotations in this data", err)
	}
	rotation, found := config.Find(id)
	if !found {
		t.Fatalf("no rotation %s", id)
	}
	return config, rotation
}

// TestLocal_ClientEventPT_BossSaysWhatItPays: in every rotation, what the game
// lists for a boss before the battle is what the server pays for it, and once
// each thing: the game shows a single entry of each.
func TestLocal_ClientEventPT_BossSaysWhatItPays(t *testing.T) {
	now := time.Now()
	for _, rotation := range rotationIDs(t) {
		t.Run(rotation, func(t *testing.T) {
			openRotation(t, rotation)
			listed := map[uint32][][]uint32{}
			clientEventPT(func(table, key, field string, value any) {
				if entries, ok := value.([][]uint32); ok && table == "expedition_activity_template" && field == "pt_drop_display" {
					id, _ := strconv.ParseUint(key, 10, 32)
					listed[uint32(id)] = entries
				}
			}, now)
			// the most any chapter pays for a boss they share
			pays := map[uint32]map[[2]uint32]uint32{}
			for _, template := range chapterTemplates {
				for _, boss := range everyBossOf(template) {
					sum := map[[2]uint32]uint32{}
					for _, drop := range slices.Concat(eventPTBattleDrops(template, boss, true, now), companionTrustDrops(template, boss, true, companionFleet{}, now), localPuzzleConnectFragments(template, true, now)) {
						sum[[2]uint32{drop.GetType(), drop.GetId()}] += drop.GetNumber()
					}
					for thing, n := range sum {
						if pays[boss] == nil {
							pays[boss] = map[[2]uint32]uint32{}
						}
						pays[boss][thing] = max(pays[boss][thing], n)
					}
				}
			}
			wrong := 0
			for boss, things := range pays {
				says := map[[2]uint32]uint32{}
				for _, entry := range listed[boss] {
					if _, twice := says[[2]uint32{entry[1], entry[2]}]; twice {
						t.Errorf("boss %d lists %d/%d twice", boss, entry[1], entry[2])
					}
					says[[2]uint32{entry[1], entry[2]}] = entry[3]
				}
				for thing, n := range things {
					if says[thing] != n {
						if wrong++; wrong <= 3 {
							t.Errorf("boss %d pays %d of %d/%d and the game says %s", boss, n, thing[0], thing[1], fmt.Sprint(listed[boss]))
						}
					}
				}
			}
			t.Logf("%d bosses pay, %d wrong", len(pays), wrong)
		})
	}
}
