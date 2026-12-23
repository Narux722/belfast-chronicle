package game

import (
	"testing"
	"time"
)

// TestOracle_Guild_NodesAreDrawn: a mission's nodes are drawn by the ships on it,
// 95 % at most: a guild of one, whose missions are graded B, had 5 of 13 succeed
// in recordings of the official game with two fleets of four on each.
func TestOracle_Guild_NodesAreDrawn(t *testing.T) {
	official(t)
	if got := guildNodeChance(0); got != 0 {
		t.Errorf("no ships: %d", got)
	}
	last := uint32(0)
	for ships := 1; ships <= 200; ships++ {
		got := guildNodeChance(ships)
		if got < last || got > 9500 {
			t.Fatalf("%d ships: a chance of %d after one of %d", ships, got, last)
		}
		last = got
	}
	if last != 9500 {
		t.Errorf("200 ships: a chance of %d, 9500 at most and it isn't reached", last)
	}
	if got := guildNodeChance(8); got < 2000 || got > 6000 { // 5 of 13, give or take
		t.Errorf("two fleets: a chance of %d", got)
	}

	// what the draw says is what the mission gets, whatever it is graded
	before := guildNodeRoll
	t.Cleanup(func() { guildNodeRoll = before })
	for _, comesUp := range []bool{true, false} {
		var chances []uint32
		guildNodeRoll = func(chance uint32) bool { chances = append(chances, chance); return comesUp }
		g := newGuildAtWork(t, 1)
		g.at(0, func(tx *Tx, state *guildOperationState) { g.send(tx, state, 0, g.commander, 1, 100_000) })
		g.at(48*time.Hour, func(tx *Tx, state *guildOperationState) {
			first := state.missions[0]
			if first.FinishedAt == 0 {
				t.Fatal("the mission isn't over in two days")
			}
			if score := guildMissionScore(guildBaseEvents[first.EventID], state.missionShips(first.EventID), state.weighed); score != guildScoreB {
				t.Fatalf("the mission of a guild of one is graded %d", score)
			}
			want, nodes := uint32(guildNodeFailure), 0
			if comesUp {
				want = guildNodeSuccess
			}
			for _, node := range state.nodes {
				if node.EventID == first.EventID {
					nodes++
					if node.Status != want {
						t.Errorf("drawn %v: node at %d is %d", comesUp, node.Position, node.Status)
					}
				}
			}
			if nodes == 0 || len(chances) != nodes {
				t.Errorf("%d nodes and %d draws", nodes, len(chances))
			}
			for _, chance := range chances {
				if chance != guildNodeChance(len(state.missionShips(first.EventID))) {
					t.Errorf("a chance of %d", chance)
				}
			}
		})
	}
}

// TestOracle_Guild_OperationLength: the main missions of each operation: five in
// the first (the game's "2/6" with the boss), more in each and nine at least in
// the fourth, all of them different, and the boss after the last.
func TestOracle_Guild_OperationLength(t *testing.T) {
	official(t)
	last := uint32(0)
	for operation := uint32(1); operation <= 4; operation++ {
		g := newGuildAtWork(t, operation)
		mains, seen := map[uint32]uint32{}, map[uint32]bool{}
		g.at(0, func(tx *Tx, state *guildOperationState) {
			for _, mission := range state.missions {
				if seen[mission.EventID] {
					t.Errorf("operation %d: mission %d twice", operation, mission.EventID)
				}
				seen[mission.EventID] = true
				if guildBaseEvents[mission.EventID].SubType == 1 {
					mains[mission.Position]++
				}
			}
		})
		n := uint32(len(mains))
		for position := uint32(1); position <= n; position++ {
			if mains[position] != 1 {
				t.Errorf("operation %d: %d main missions at %d", operation, mains[position], position)
			}
		}
		if n <= last || operation == 1 && n != 5 || operation == 4 && n < 10 {
			t.Errorf("operation %d has %d main missions, the one before %d", operation, n, last)
		}
		last = n
	}
}
