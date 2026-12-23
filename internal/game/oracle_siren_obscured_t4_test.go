package game

import (
	"slices"
	"testing"
)

// TestOracle_Siren_ObscuredT4: the T4 parts of an Obscured Zone. The CN wiki: none
// at corrosion 2 and 3, one at least at 4, two at least at 5 and 6. A players'
// count, without the Meowfficer searches (0.08): 1.02, 2.54 and 3.33 at 4 to 6.
func TestOracle_Siren_ObscuredT4(t *testing.T) {
	official(t)
	// the zone's end, by size, as the Siren Transference Device puts it, and how
	// many gimmicks of the rare branch a zone has on average (2.5 in a big one)
	device := map[uint32]uint32{2: 1000032, 3: 1000033, 4: 1000033, 5: 1000034, 6: 1000034}
	gimmicks := map[uint32]float64{2: 0, 3: 1, 4: 1, 5: 2.5, 6: 2.5}
	average := map[uint32]float64{2: 0, 3: 0, 4: 1.02, 5: 2.54, 6: 3.33}
	least := map[uint32]uint32{4: 1, 5: 2, 6: 2}
	drop := func(branch, h uint32) uint32 {
		for id, source := range worldDropSources {
			if source.branch == branch && source.difficulty == h {
				return id
			}
		}
		t.Fatalf("no drop for branch %d at corrosion %d", branch, h)
		return 0
	}
	t4 := func(branch, h uint32, seed uint64) uint32 {
		n := uint32(0)
		for _, d := range worldEventLoot(worldRand(seed), drop(branch, h), h, worldZoneExplorable) {
			if d.GetType() == dropTypeWorldItem && d.GetId() == worldItemT4Part {
				n += d.GetNumber()
			}
		}
		return n
	}
	for h := uint32(2); h <= 6; h++ {
		crates := 0
		for _, effect := range eventEffects(device[h], worldEffectSpawnRelative) {
			for _, id := range paramUints(effectParams(effect)) {
				if slices.Contains(worldEvents[id].Effect, worldBranchRareCrate) {
					crates++
				}
			}
		}
		const zones = 2000
		total := 0.0
		for zone := range uint64(zones) {
			n := uint32(0)
			for crate := range crates {
				n += t4(worldBranchRareCrate, h, zone*10+uint64(crate))
			}
			if n < least[h] {
				t.Fatalf("corrosion %d: %d T4 parts from the zone's end, %d at least", h, n, least[h])
			}
			total += float64(n) + gimmicks[h]*float64(t4(worldBranchRare, h, zone*10+9))
		}
		if got := total / zones; got < average[h]-0.15 || got > average[h]+0.15 {
			t.Errorf("corrosion %d: %.2f T4 parts a zone, the count says %.2f", h, got, average[h])
		}
	}
}
