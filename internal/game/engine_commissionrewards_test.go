package game

import "testing"

// TestEngine_Commission_Rewards: "N+" is N up to a third more, other
// amounts stay as they are; the great success rewards that aren't one come
// with their count (Enemy Attack III: 4 Wisdom Cubes), the rest with one.
func TestEngine_Commission_Rewards(t *testing.T) {
	for nums, want := range map[string]string{"3000+": "3000~4000", "3800+": "3800~5067", "880+": "880~1173", "100~170": "100~170", "5": "5"} {
		if got := commissionMinimumRange(nums); got != want {
			t.Errorf("%q: %q, expected %q", nums, got, want)
		}
	}
	coins := commissionRewards[20101]
	found := false
	for _, award := range coins.awards {
		if award.min == 3000 {
			found = true
			if award.max != 4000 {
				t.Errorf("Self Training's 3000+ coins: %d to %d, expected 3000 to 4000", award.min, award.max)
			}
		}
	}
	if !found {
		t.Error("Self Training (20101) has no 3000+ award")
	}
	for id, want := range map[uint32]uint32{10604: 4, 10504: 3, 307: 2, 105: 1} {
		special := commissionRewards[id].special
		if special == nil || special.min != want || special.max != want {
			t.Errorf("commission %d's great success reward: %+v, expected %d", id, special, want)
		}
	}
}
