package game

import "testing"

// TestEngine_GuildSupply_Chances: a day's guild supplies always give 30
// Guild Tokens and, each on its own, 10 more at 40 % and at 10 %, 10
// Prototype Cores at 5 % (the CN wiki's table).
func TestEngine_GuildSupply_Chances(t *testing.T) {
	pack, ok := dropPacks[53000]
	if !ok {
		t.Fatal("no guild supply pack 53000")
	}
	const draws = 20000
	tokens, cores := 0, 0
	for range draws {
		got := map[uint32]uint32{}
		for _, drop := range pack.draw(1) {
			if drop.GetType() == dropTypeResource {
				got[drop.GetId()] += drop.GetNumber()
			}
		}
		if got[ResourceGuildCoin] < 30 {
			t.Fatalf("a day gave %d Guild Tokens, fewer than 30", got[ResourceGuildCoin])
		}
		tokens += int(got[ResourceGuildCoin])
		if got[9] > 0 {
			cores++
		}
	}
	if mean := float64(tokens) / draws; mean < 34.6 || mean > 35.4 {
		t.Errorf("%.2f Guild Tokens a day on average, expected 35", mean)
	}
	if share := float64(cores) / draws; share < 0.04 || share > 0.06 {
		t.Errorf("Prototype Cores %.3f of the days, expected 0.05", share)
	}
}
