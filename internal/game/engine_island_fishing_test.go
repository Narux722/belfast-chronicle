package game

import (
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Island_FishWaters: each fish bites at its points, as WIKIRU lists
// them, once the rod reaches it, with any bait: a bait draws some fish and sends
// others away, never for good.
func TestEngine_Island_FishWaters(t *testing.T) {
	baits := []uint32{islandDefaultBait, 1500, 1502, 1503}
	// by rod: the ones that already bite, and the ones the next rods add
	spots := map[uint32][3][]uint32{
		1: {{5001, 5002, 5003, 5004}, {}, {5008}},
		2: {{5002, 5003, 5004}, {5005}, {5007}},
		3: {{5002, 5004}, {5005, 5006}, {5007}},
		4: {{5101, 5102}, {5105}, {5106}},
		5: {{5101, 5103}, {5104}, {5106, 5107, 5108}},
		6: {{5101, 5102, 5103}, {5105}, {}},
		7: {{5001, 5002, 5003}, {5006}, {5008}},
	}
	if len(spots) != len(islandFishPoints) {
		t.Fatalf("%d fishing points, want %d", len(islandFishPoints), len(spots))
	}
	places := map[uint32]int{}
	for _, point := range sortedKeys(islandFishPoints) {
		var want []uint32
		for rod := uint32(1); rod <= 3; rod++ {
			want = append(want, spots[point][rod-1]...)
			slices.Sort(want)
			for _, bait := range baits {
				got := map[uint32]bool{}
				for range 3000 {
					fish, weight, _ := pickIslandFish(point, bait, rod)
					if fish == 0 || weight == 0 {
						t.Fatalf("nothing bites at point %d with rod %d", point, rod)
					}
					got[fish] = true
				}
				if bites := sortedKeys(got); !slices.Equal(bites, want) {
					t.Errorf("point %d, rod %d, bait %d: %v bite, want %v", point, rod, bait, bites, want)
				}
			}
		}
		for _, fish := range want {
			places[fish]++
		}
	}
	for _, fish := range sortedKeys(islandFishes) {
		if places[fish] == 0 {
			t.Errorf("fish %d bites nowhere", fish)
		}
	}
}

// TestEngine_Island_Baits: a bait draws the fish its table says: the Octopus Arm
// the tunas, the Earthworm the Black Porgy and the Shelled Shrimp the Mackerel.
func TestEngine_Island_Baits(t *testing.T) {
	const corn, worm, shrimp, octopus = islandDefaultBait, 1500, 1502, 1503
	share := func(fish, point, bait uint32) float64 {
		n := 0
		for range 20000 {
			if got, _, _ := pickIslandFish(point, bait, 3); got == fish {
				n++
			}
		}
		return float64(n) / 20000
	}
	for _, c := range []struct {
		fish, point, more, less uint32
	}{
		{5107, 5, octopus, corn},
		{5103, 6, octopus, corn},
		{5106, 4, worm, corn},
		{5102, 6, shrimp, worm},
		{5003, 1, worm, octopus},
	} {
		if more, less := share(c.fish, c.point, c.more), share(c.fish, c.point, c.less); more < less*1.05 {
			t.Errorf("fish %d at point %d: %.3f with bait %d, %.3f with %d", c.fish, c.point, more, c.more, less, c.less)
		}
	}
}

// TestEngine_Island_CatchGivesNoItem: a catch is recorded and counts, and
// changes nothing in the warehouse, which the client isn't told of.
func TestEngine_Island_CatchGivesNoItem(t *testing.T) {
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now()).ID
	client := fakeClient(commander)
	if err := game.handleIslandEnter(client, &protobuf.CS_21202{IslandId: proto.Uint32(commander), Code: proto.String("0")}); err != nil {
		t.Fatal(err)
	}
	const point = 1
	if err := game.handleIslandFishingCast(client, &protobuf.CS_21060{IslandId: proto.Uint32(commander), PointId: proto.Uint32(point)}); err != nil {
		t.Fatal(err)
	}
	cast := firstOne[*protobuf.SC_21061](t, client, 21061)
	if cast.GetResult() != 0 || cast.GetFishId() == 0 {
		t.Fatalf("the cast: %v", cast)
	}
	end := fakeClient(commander)
	if err := game.handleIslandFishingEnd(end, &protobuf.CS_21062{IslandId: proto.Uint32(commander), PointId: proto.Uint32(point), EndResult: proto.Uint32(islandFishingSuccess)}); err != nil {
		t.Fatal(err)
	}
	if got := firstOne[*protobuf.SC_21063](t, end, 21063).GetResult(); got != 0 {
		t.Fatalf("the catch: result %d", got)
	}
	inTx(t, game, commander, func(tx *Tx) error {
		state, err := tx.island()
		if err != nil {
			return err
		}
		records := state.private().GetFishSys().GetFishWeight()
		if len(records) != 1 || records[0].GetFishId() != cast.GetFishId() || records[0].GetMaxWeight() != cast.GetWeight() {
			t.Errorf("the record: %v, want fish %d of %d g", records, cast.GetFishId(), cast.GetWeight())
		}
		if n := state.islandItemCount(cast.GetFishId()); n != 0 {
			t.Errorf("%d fish in the warehouse, which the client doesn't know of", n)
		}
		return nil
	})
}
