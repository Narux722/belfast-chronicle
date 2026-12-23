package game

import (
	"testing"
	"time"
)

// TestEngine_PuzzleConnect_CampaignFragments: with the page open, the boss of
// a normal campaign stage from chapter 3 on gives 40 Energy Fragments
// (resource 441); chapter 2, a hard map, a common enemy or the page closed
// give nothing.
func TestEngine_PuzzleConnect_CampaignFragments(t *testing.T) {
	now := time.Now()
	normal3, normal2, hard := chapterTemplates[301], chapterTemplates[202], chapterTemplates[10301]
	if normal3 == nil || normal2 == nil || hard == nil {
		t.Fatal("stages 3-1, 2-2 or hard 3-1 (10301) are missing")
	}
	closeTestActivity(t, 5691) // the data's rotation may have it open (r08)
	if d := campaignFragments(normal3, true, now); len(d) != 0 {
		t.Errorf("page closed: %v", d)
	}
	openMissLala(t, 0)
	d := campaignFragments(normal3, true, now)
	if len(d) != 1 || d[0].GetType() != dropTypeResource || d[0].GetId() != 441 || d[0].GetNumber() != 40 {
		t.Errorf("3-1's boss: %v (40 of resource 441)", d)
	}
	for name, tc := range map[string]struct {
		template *chapterTemplate
		boss     bool
	}{"2-2": {normal2, true}, "hard 3-1": {hard, true}, "3-1 common": {normal3, false}} {
		if d := campaignFragments(tc.template, tc.boss, now); len(d) != 0 {
			t.Errorf("%s: %v", name, d)
		}
	}
}

// TestEngine_Inferred_Amounts: what has no source stays within the bounds its
// code says: an ordinary red envelope's coins and oil, and a research
// project's PR-Catchup blueprints.
func TestEngine_Inferred_Amounts(t *testing.T) {
	for range 200 {
		extras := redPacketExtras()
		if len(extras) != 2 || extras[0].GetId() != ResourceGold || extras[1].GetId() != ResourceOil {
			t.Fatalf("an ordinary envelope adds %v", extras)
		}
		if gold, oil := extras[0].GetNumber(), extras[1].GetNumber(); gold < 200 || gold > 1000 || oil < 50 || oil > 200 {
			t.Fatalf("an ordinary envelope adds %d coins and %d oil", gold, oil)
		}
	}
	for hours, want := range map[uint32]uint32{1: 1, 2: 1, 6: 3, 12: 6} {
		if got := catchupActivityUnits(researchConfig{Time: hours * 3600}); got != want {
			t.Errorf("a project of %d h gives %d blueprints, want %d", hours, got, want)
		}
	}
}
