//go:build !core

package gamedata

import (
	"path/filepath"
	"testing"
)

// TestLocal_VoteDates: the rounds of the polls keep the dates they were voted on, for the
// pages to show, whatever the rotation's window: the qualifiers of 2019 and of 2025.
func TestLocal_VoteDates(t *testing.T) {
	t.Setenv("BELFAST_DATA", filepath.Join("..", "..", "data"))
	dates := voteDates()
	activities, err := Table[struct {
		Type     uint32 `json:"type"`
		ConfigID uint32 `json:"config_id"`
	}]("activity_template")
	if err != nil {
		t.Fatal(err)
	}
	config, _, ok, err := ReadRotation()
	if err != nil || !ok {
		t.Skip("no rotations in this data", err)
	}
	rounds := 0
	for _, rotation := range config.Rotations {
		for _, event := range rotation.Events {
			for _, id := range event.Activities {
				if row := activities[id]; row.Type == activityTypeVote && row.ConfigID != 0 {
					rounds++
					if dates[row.ConfigID] == nil {
						t.Errorf("%s %s: the round %d (%d) has no dates of its own", rotation.ID, event.Name, row.ConfigID, id)
					}
				}
			}
		}
	}
	if rounds < 5 {
		t.Errorf("only %d rounds", rounds)
	}
}
