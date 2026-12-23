package game

import "testing"

// TestOracle_Affinity_OfABattle: a win gives a ship 0.03 to 0.09, 0.06 or 0.07
// a battle, and the MVP twice it (the three wikis: some 16 battles a point). The
// official capture's two battles are in it.
func TestOracle_Affinity_OfABattle(t *testing.T) {
	const battles = 20000
	for _, mvp := range []bool{false, true} {
		seen, total := map[uint32]bool{}, 0.0
		for range battles {
			gain := battleAffinity(mvp)
			seen[gain] = true
			total += float64(gain)
		}
		captured, times := []uint32{4, 5, 9}, 1.0 // any ship, and the flagship's most
		if mvp {
			captured, times = []uint32{8, 14}, 2
		}
		for _, gain := range captured {
			if !seen[gain] {
				t.Errorf("MVP %v: never %d, which the official game gave", mvp, gain)
			}
		}
		if len(seen) != 7 {
			t.Errorf("MVP %v: %d different gains, 7 were expected", mvp, len(seen))
		}
		if mean := total / battles / times; mean < 5.9 || mean > 6.5 {
			t.Errorf("MVP %v: %.2f hundredths a battle on average, 6 or so was expected", mvp, mean)
		}
	}
}
