package game

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_World_HandoverLoot: a delegated high corrosion sector gives
// T4 Random Gear Parts at times, at half a Promoted Pawn's chance (10 %),
// not never (the official loot, whatever the layer does).
func TestEngine_World_HandoverLoot(t *testing.T) {
	var ids []uint32
	for id, m := range worldRandomMaps {
		if worldHazard(m.HazardLevel) >= 4 {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		t.Fatal("no sector of corrosion 4 or more")
	}
	slices.Sort(ids)
	lootBefore, sectorBefore := worldLootExt, worldSectorDropsExt
	worldLootExt = func(loot []worldLoot) []worldLoot { return loot }
	worldSectorDropsExt = func(_ *rand.Rand, drops []*protobuf.DROPINFO, _ uint32) []*protobuf.DROPINFO { return drops }
	t.Cleanup(func() { worldLootExt, worldSectorDropsExt = lootBefore, sectorBefore })
	tx := &Tx{commanderID: 1}
	state := &worldState{}
	const draws = 4000
	parts := 0
	for finish := range int64(draws) {
		for _, drop := range worldAutoLoot(tx, state, ids[0], finish) {
			if drop.GetType() == dropTypeWorldItem && drop.GetId() == worldItemT4Part {
				parts++
			}
		}
	}
	if share := float64(parts) / draws; share < 0.07 || share > 0.13 {
		t.Errorf("T4 parts in %.3f of the handovers, expected about 0.10", share)
	}
}
