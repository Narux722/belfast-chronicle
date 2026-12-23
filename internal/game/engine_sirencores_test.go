package game

import (
	"math/rand/v2"
	"testing"
)

// TestEngine_Siren_SpecializedCores: a Zone Control Reward gives 10, an
// Obscured Zone's reward box 20 and a Stronghold's final boss 40 (EN wiki,
// Specialized Core Collection Plan); nothing else of the zones gives any.
func TestEngine_Siren_SpecializedCores(t *testing.T) {
	t.Cleanup(extDefaults["worldLootExt"]())
	rng := rand.New(rand.NewPCG(1, 2))
	want := map[uint32]uint32{
		worldBranchControl: 10, worldBranchCrate: 20, worldBranchCrate2: 20, worldBranchRareCrate: 20, worldBranchFinal: 40,
	}
	seen := map[uint32]bool{}
	for drop, source := range worldDropSources {
		cores := uint32(0)
		for _, given := range worldEventLoot(rng, drop, source.difficulty, worldZoneObscured) {
			if given.GetType() == dropTypeVItem && given.GetId() == vitemSpecializedCore {
				cores += given.GetNumber()
			}
		}
		if cores != want[source.branch] {
			t.Errorf("drop %d (branch %d, difficulty %d): %d cores, wanted %d", drop, source.branch, source.difficulty, cores, want[source.branch])
		}
		seen[source.branch] = true
	}
	for branch := range want {
		if !seen[branch] {
			t.Errorf("no drop of branch %d", branch)
		}
	}
}
