//go:build !core

package game

import (
	"slices"
	"testing"
)

// TestLocal_LoginShowsWhatItGives: a login page shows one prize a day, its table's, and
// of the ones that give several (login_awards.json) it is the first.
func TestLocal_LoginShowsWhatItGives(t *testing.T) {
	if len(loginAwards()) == 0 {
		t.Fatal("no login with several prizes a day")
	}
	for id, days := range loginAwards() {
		shown := sevenDaySignConfigs[activityConfigs[id].ConfigID].FrontDrops
		if len(shown) != len(days) {
			t.Errorf("%d shows %d days and gives %d", id, len(shown), len(days))
			continue
		}
		for n, day := range days {
			if !slices.Equal(shown[n], day[0]) {
				t.Errorf("%d, day %d: it shows %v and gives %v", id, n+1, shown[n], day)
			}
		}
	}
}
