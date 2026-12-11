package game

import "testing"

// researchProjectOf finds a project of series version whose name starts
// with letter and lasts minutes.
func researchProjectOf(t *testing.T, version uint32, letter byte, minutes uint32) researchConfig {
	t.Helper()
	for _, id := range researchIDs {
		config := researchProjects[id]
		if config.Version == version && config.Name != "" && config.Name[0] == letter && config.Time/60 == minutes {
			return config
		}
	}
	t.Fatalf("no %c project of %d minutes in series %d", letter, minutes, version)
	return researchConfig{}
}

// TestEngine_Research_Yields: the projects give what was measured: a
// cube project's blueprints and chips, a Random Blueprint drawn three to one
// between a priority and a decisive ship, a design project's chance of a
// series design, the catch-up blueprints one to three.
func TestEngine_Research_Yields(t *testing.T) {
	if researchRound(2.3, func() float64 { return 0.99 }) != 2 || researchRound(2.3, func() float64 { return 0.1 }) != 3 {
		t.Error("researchRound doesn't round at random")
	}
	cube := researchProjectOf(t, 4, 'H', 60)
	if chips, ok := researchChips(cube); !ok || chips < 3*researchChipsPerCubeMin || chips > 3*researchChipsPerCubeMax {
		t.Errorf("H-1 (3 cubes) gave %d chips", chips)
	}
	if yield, ok := researchYieldOf(cube); !ok || yield.blueprints != 3.57 {
		t.Errorf("H-1's yield: %+v", yield)
	}
	pool := dropPools[52031]
	if len(pool) != 5 {
		t.Fatalf("series 4's Random Blueprint has %d ships", len(pool))
	}
	counts := map[uint32]int{}
	for _, drop := range researchBlueprintDraw(pool, 22000) {
		counts[drop.GetId()] += int(drop.GetNumber())
	}
	for _, ref := range pool {
		low, high := 5400, 6600
		if researchDecisive(ref.id) {
			low, high = 1700, 2300
		}
		if counts[ref.id] < low || counts[ref.id] > high {
			t.Errorf("blueprint %d drawn %d times of 22000, expected %d to %d", ref.id, counts[ref.id], low, high)
		}
	}
	design := researchProjectOf(t, 4, 'Q', 30)
	got := 0
	for range 4000 {
		drops, ok := researchMeasuredDrops(design, dropTypeItem, 52032)
		if !ok {
			t.Fatal("Q-0.5's design pool isn't measured")
		}
		if len(drops) > 0 {
			got++
		}
	}
	if got < 1200 || got > 1520 {
		t.Errorf("Q-0.5 gave a series design %d times of 4000, expected about 1360", got)
	}
	for minutes, want := range map[uint32]uint32{30: 1, 150: 1, 360: 2, 720: 3} {
		if n := researchCatchupCount(researchConfig{Time: minutes * 60}); n != want {
			t.Errorf("a %d minute project adds %d catch-up blueprints, expected %d", minutes, n, want)
		}
	}
}
