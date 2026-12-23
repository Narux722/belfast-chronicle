package game

import (
	"slices"
	"strings"
	"testing"
)

// TestEngine_NewEducate_Shelves: Oceana's shop has 4, 5 and 6 goods as the
// phases go by, and the stronger ones, by the "+" of their names, wait for theirs
// [wiki JP]; Explorer's has two attributes or resources and, half of the times,
// two readings or cards.
func TestEngine_NewEducate_Shelves(t *testing.T) {
	strongest := map[uint32]int{}
	for round := uint32(8); round <= 20; round++ {
		ne := educateAt(1, round)
		want := map[bool]int{true: 4}[round <= 10] + map[bool]int{true: 5}[round >= 11 && round <= 15] + map[bool]int{true: 6}[round >= 16]
		for range 80 {
			shelf := ne.rollShops()
			if len(shelf) != want || len(slices.Compact(slices.Clone(shelf))) != want {
				t.Fatalf("round %d: %v, expected %d goods", round, shelf, want)
			}
			for _, id := range shelf {
				name := neGoods[id].Name
				strongest[ne.phase()] = max(strongest[ne.phase()], len(name)-len(strings.TrimRight(name, "+")))
			}
		}
	}
	if strongest[2] != 0 || strongest[3] != 1 || strongest[4] != 2 {
		t.Errorf("the strongest goods of each phase have %v +, expected 0, 1 and 2", strongest)
	}
	sizes := map[int]int{}
	for range 400 {
		shelf := educateAt(2, 9).rollShops()
		readings := 0
		for _, id := range shelf {
			if kind := neGoods[id].Type; kind == neGoodsChoose || kind == neGoodsUpEntry {
				readings++
			}
		}
		if len(shelf)-readings != 2 || readings != 0 && readings != 2 {
			t.Fatalf("Explorer's shelf %v has %d readings", shelf, readings)
		}
		sizes[len(shelf)]++
	}
	if sizes[2] < 100 || sizes[4] < 100 {
		t.Errorf("Explorer's shelves by size: %v", sizes)
	}
}
