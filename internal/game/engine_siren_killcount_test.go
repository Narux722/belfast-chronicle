package game

import "testing"

// TestEngine_Siren_KillCountOfTheMap: the enemies a fleet beat, which the
// compass shows, count from a new map (the client: WorldAtlas:UpdateCostMap)
// and go on in one the fleets had entered and not finished.
func TestEngine_Siren_KillCountOfTheMap(t *testing.T) {
	state := &worldState{Fleets: []*worldFleet{{ID: 1, KillCount: 3}, {ID: 2, KillCount: 1}}}
	first, second := &worldMap{RandomID: 11, TemplateID: 1}, &worldMap{RandomID: 12, TemplateID: 1}
	state.enterMap(first)
	if state.Fleets[0].KillCount != 0 || state.Fleets[1].KillCount != 0 {
		t.Fatalf("in a new map the fleets start with %d and %d", state.Fleets[0].KillCount, state.Fleets[1].KillCount)
	}
	state.Fleets[0].KillCount = 5
	state.enterMap(first)
	if state.Fleets[0].KillCount != 5 {
		t.Fatalf("back in the same map: %d, want 5", state.Fleets[0].KillCount)
	}
	state.enterMap(second)
	if state.Fleets[0].KillCount != 0 {
		t.Fatalf("in the next map: %d", state.Fleets[0].KillCount)
	}
}
