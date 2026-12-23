//go:build !core

package game

import "testing"

// TestLocal_DailyRaids_PackSaysIt: the pack that lists a raid's prizes has
// what a clear gives, about as many as it gives.
func TestLocal_DailyRaids_PackSaysIt(t *testing.T) {
	for stage, want := range map[uint32]map[uint32]uint32{
		1003: {53995: 17, 53992: 6},                                 // parts, designs of both rarities
		1005: {54100: 2, 53995: 13, 53992: 7, 16501: 2},             // the T4 parts are some of the 14
		4005: {150002: 2, 150001: 2, 150000: 1, 54034: 1, 54033: 1}, // 60 % and 40 % of 3 and of 2
		7001: {15015: 50, 15016: 5, 15017: 1, 15014: 2, 15020: 2, 15021: 1, 52041: 1},
		2008: {54105: 5, 54104: 5, 54103: 3}, // 13 parts: 40, 40 and 20 %
	} {
		got := map[uint32]uint32{}
		for _, award := range dailyStageList(dailyStages[stage]) {
			if award.kind == dropTypeItem {
				got[award.id] += award.max
			}
		}
		for id, count := range want {
			if got[id] != count {
				t.Errorf("stage %d lists %d of %d, expected %d", stage, got[id], id, count)
			}
		}
		if len(got) != len(want) {
			t.Errorf("stage %d lists %v, expected %v", stage, got, want)
		}
	}
}
