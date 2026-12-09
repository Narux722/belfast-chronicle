package game

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// TestOracle_BossesOfEvent_DataComplete: each event boss (type 52) has all its
// stages (normal and EX) in activity_boss_drops.json, and each reward is an
// item that exists in the client (an id that does not exist never drops:
// 1789003/1789004 had the gear's, 55000, instead of blueprint 11049).
func TestOracle_BossesOfEvent_DataComplete(t *testing.T) {
	theRows := activityBossDropRows()
	items := map[uint32]bool{}
	for _, table := range []string{"item_data_statistics", "item_virtual_data_statistics"} {
		rows, err := gamedata.Table[struct{}](table)
		if err != nil {
			t.Fatal(err)
		}
		for id := range rows {
			items[id] = true
		}
	}
	// the rotations' bosses: event_rotation.json's type 52 activities
	raw, err := gamedata.ServerFile("event_rotation.json")
	if err != nil || raw == nil {
		t.Skip("no event_rotation.json")
	}
	var rot struct {
		Rotations []struct {
			Events []struct {
				Activities []uint32 `json:"activities"`
			} `json:"events"`
		} `json:"rotations"`
	}
	if err := json.Unmarshal(raw, &rot); err != nil {
		t.Fatal(err)
	}
	activities, err := gamedata.Table[struct {
		Type     uint32 `json:"type"`
		ConfigID uint32 `json:"config_id"`
	}]("activity_template")
	if err != nil {
		t.Fatal(err)
	}
	configs := actBossConfigs()
	n := 0
	for _, r := range rot.Rotations {
		for _, ev := range r.Events {
			for _, a := range ev.Activities {
				row, ok := activities[a]
				if !ok || row.Type != 52 {
					continue
				}
				config := configs[row.ConfigID]
				for _, stage := range append(slices.Clone(config.NormalStages), config.ExExpedition) {
					if stage == 0 {
						continue
					}
					n++
					data, ok := theRows[stage]
					if !ok {
						t.Errorf("activity %d's boss: stage %d has no data (no contribution or rewards)", a, stage)
						continue
					}
					for _, roll := range data.Rolls {
						if len(roll) >= 2 && uint32(roll[0]) == dropTypeItem && !items[uint32(roll[1])] {
							t.Errorf("stage %d: reward %v is not a client item", stage, roll[1])
						}
					}
				}
			}
		}
	}
	if n == 0 {
		t.Fatal("no event bosses in the rotations")
	}
}
