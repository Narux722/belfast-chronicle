package game

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// weaknessLevel is the level of the weakness among an enemy's buffs, 0 for
// none (WorldMapAttachment:GetWeaknessBuffId).
func weaknessLevel(enemy uint32, buffs []uint32) int {
	for _, levels := range worldExpeditions[enemy].WeakList {
		for i, level := range levels {
			if slices.Contains(buffs, level) {
				return i + 1
			}
		}
	}
	return 0
}

// TestOracle_Siren_WeaknessChances: every enemy with a weakness of the client's
// table shows it, and raises it, as often as its columns say; the others never
// have one.
func TestOracle_Siren_WeaknessChances(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	const tries = 4000
	enforcers, elites := 0, 0
	for id, row := range worldExpeditions {
		if len(row.WeakList) == 0 {
			if got := row.weakened(rng, []uint32{610}); !slices.Equal(got, []uint32{610}) {
				t.Errorf("enemy %d has no weakness and shows %v", id, got)
			}
			continue
		}
		levels := row.WeakList[0]
		if len(levels) != 3 || len(row.WeakUpgrade) != 2 || len(row.WeakWeight) != 2 || row.WeakWeight[0]+row.WeakWeight[1] != 100 || len(row.WeakList[1]) != 0 {
			t.Fatalf("enemy %d: weak_list %v, weak_weight %v, weak_upgrade %v", id, row.WeakList, row.WeakWeight, row.WeakUpgrade)
		}
		if row.WeakWeight[0] == 100 {
			enforcers++
		} else {
			elites++
		}
		var shown, second, third int
		for range tries {
			if got := row.weakened(rng, nil); weaknessLevel(id, got) == 1 {
				shown++
			} else if len(got) != 0 {
				t.Fatalf("enemy %d starts with %v", id, got)
			}
			if weaknessLevel(id, row.weakened(rng, []uint32{610, levels[0]})) == 2 {
				second++
			}
			if weaknessLevel(id, row.weakened(rng, []uint32{levels[1]})) == 3 {
				third++
			}
		}
		for what, got := range map[string][2]int{
			"shows it":           {shown, int(row.WeakWeight[0]) * tries / 100},
			"raises it to II":    {second, int(row.WeakUpgrade[0]) * tries / 10000},
			"raises it to III":   {third, int(row.WeakUpgrade[1]) * tries / 10000},
			"keeps it at III":    {len(row.weakened(rng, []uint32{levels[2]})), 1},
			"keeps what it had":  {len(row.weakened(rng, []uint32{610, levels[2]})), 2},
			"never goes back":    {weaknessLevel(id, row.weakened(rng, []uint32{levels[2]})), 3},
			"shows it once only": {len(row.weakened(rng, []uint32{610, levels[0]})), 2},
		} {
			if diff := got[0] - got[1]; diff*diff > 150*150 || got[1] < 10 && diff != 0 {
				t.Errorf("enemy %d %s %d of %d times, want about %d", id, what, got[0], tries, got[1])
			}
		}
	}
	if enforcers != 25 || elites != 10 {
		t.Fatalf("%d Enforcers and %d elites with a weakness, the client has 25 and 10", enforcers, elites)
	}
}

// TestEngine_Siren_AbyssalWeakness: a battle an Enforcer outlives leaves its
// weakness on the zone's cell, told right after the battle and kept in the
// stored map; more battles take it to its last level, and a won one brings
// none.
func TestEngine_Siren_AbyssalWeakness(t *testing.T) {
	const enforcer = 295102 // XIV: Equilibrium, shelling
	z := newSirenZone(t, zoneOfLevel(t, 120), enforcer, 120)
	if _, item := z.fight(0, 9000); weaknessLevel(enforcer, item.GetBuffList()) != 1 || item.GetBossHp() != 9000 {
		t.Fatalf("after the first battle: %v, hp %d", item.GetBuffList(), item.GetBossHp())
	}
	level := 1
	for battle := 2; level < 3 && battle < 200; battle++ {
		_, item := z.fight(0, 9000)
		now := weaknessLevel(enforcer, item.GetBuffList())
		if now != level && now != level+1 || len(item.GetBuffList()) != 1 {
			t.Fatalf("battle %d: level %d after %d, %v", battle, now, level, item.GetBuffList())
		}
		level = now
	}
	if level != 3 {
		t.Fatalf("two hundred battles left it at level %d", level)
	}
	if _, item := z.fight(scoreS, 0); item != nil && (item.GetItemFlag() != 1 || weaknessLevel(enforcer, item.GetBuffList()) != 3) {
		t.Fatalf("beaten: %v", item)
	}

	z = newSirenZone(t, zoneOfLevel(t, 120), enforcer, 120)
	if _, item := z.fight(scoreS, 0); len(item.GetBuffList()) != 0 {
		t.Fatalf("beaten in one battle, it shows %v", item.GetBuffList())
	}
}

// TestEngine_Siren_WeaknessOfAZoneHalfDone: a boss left with less hp by a
// server that knew of no weakness shows it after the next battle.
func TestEngine_Siren_WeaknessOfAZoneHalfDone(t *testing.T) {
	const enforcer = 295122 // VIII: Determination, airstrikes
	z := newSirenZone(t, zoneOfLevel(t, 120), enforcer, 120)
	half := newWorldEnemy(enforcer, 3, 4)
	half.BossHP = 4200
	z.save(&worldMap{RandomID: z.zone, TemplateID: zoneOfLevel(t, 120), Attachments: []*worldAttachment{half}})
	if _, item := z.fight(0, 4000); weaknessLevel(enforcer, item.GetBuffList()) != 1 || item.GetBossHp() != 4000 {
		t.Fatalf("%v, hp %d", item.GetBuffList(), item.GetBossHp())
	}
}
