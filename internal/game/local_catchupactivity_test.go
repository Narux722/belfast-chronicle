//go:build !core

package game

import (
	"testing"
)

// TestLocal_CatchupActivity: the layer decides how many blueprints a project
// gives (one per 2 h, at least one); off, 0.
func TestLocal_CatchupActivity(t *testing.T) {
	sixHours := researchConfig{Time: 21600}
	anHour := researchConfig{Time: 3600}
	if err := withConfig(t, catchupActivityFile, text(`{"enabled": true, "hours_per_blueprint": 2}`), loadCatchupActivity); err != nil {
		t.Fatal(err)
	}
	if got := catchupActivityUnits(sixHours); got != 3 {
		t.Errorf("6 h: %d blueprints, expected 3", got)
	}
	if got := catchupActivityUnits(anHour); got != 1 {
		t.Errorf("1 h: %d blueprints, expected 1 (the minimum)", got)
	}
	if err := withConfig(t, catchupActivityFile, text(`{"enabled": false, "hours_per_blueprint": 2}`), loadCatchupActivity); err != nil {
		t.Fatal(err)
	}
	if got := catchupActivityUnits(sixHours); got != 0 {
		t.Errorf("off: %d blueprints, the engine gives none", got)
	}
	if err := withConfig(t, catchupActivityFile, nil, loadCatchupActivity); err != nil {
		t.Fatal(err)
	}
	if got := catchupActivityUnits(sixHours); got != 0 {
		t.Errorf("without the file: %d blueprints", got)
	}
}
