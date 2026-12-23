package game

import (
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Island_FishWaters: each fish bites in its water, as BWIKI lists
// them with the rod of each tier: the sea's in the harbor, two of them only at
// the far pier, and the fresh water's in the plains and the plantation. A bait
// sends some fish away: between the four of them every one bites.
func TestEngine_Island_FishWaters(t *testing.T) {
	baits := []uint32{islandDefaultBait, 1500, 1502, 1503}
	fresh := map[uint32][]uint32{1: {5001, 5002, 5003, 5004}, 2: {5005, 5006}, 3: {5007, 5008}}
	sea := map[uint32][]uint32{1: {5101, 5102, 5103}, 2: {5104, 5105}, 3: {5106}}
	farPier := []uint32{5107, 5108}
	for point := range islandFishPoints {
		scene := productionObjects[islandFishPoints[point].ObjectID].MapID
		var want []uint32
		for rod := uint32(1); rod <= 3; rod++ {
			if scene == islandHarborMap {
				want = append(want, sea[rod]...)
				if rod == 3 && point == 5 {
					want = append(want, farPier...)
				}
			} else {
				want = append(want, fresh[rod]...)
			}
			got := map[uint32]bool{}
			for i := range 8000 {
				fish, weight, _ := pickIslandFish(point, baits[i%len(baits)], rod)
				if fish == 0 || weight == 0 {
					t.Fatalf("nothing bites at point %d with rod %d", point, rod)
				}
				got[fish] = true
			}
			slices.Sort(want)
			if bites := sortedKeys(got); !slices.Equal(bites, want) {
				t.Errorf("point %d (scene %d), rod %d: %v bite, want %v", point, scene, rod, bites, want)
			}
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
