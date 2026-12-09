package game

import (
	"maps"
	"slices"
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Siren_StructuresNoEnclose: in each Explorable and Safe zone,
// with its contents deployed as the game asks for it (the controller's
// automatic effects, one per request) and the final repair, no "Pawn",
// node, chest or hidden reward is enclosed by islands or rocks (the fleets
// arrive from their entry cell; the currents are stepped on and the pawns
// and nodes are cleared) nor under an island's drawing. With the old
// placement (only the point's cell) 49 pawns, 42 promoted and 1,110 hidden
// rewards were enclosed and 1,756 objects were under islands in 7,500 maps.
func TestEngine_Siren_StructuresNoEnclose(t *testing.T) {
	var zones []uint32
	for _, rid := range slices.Sorted(maps.Keys(worldRandomMaps)) {
		if z := worldZones[rid]; z == worldZoneExplorable || z == worldZoneSafe {
			zones = append(zones, rid)
		}
	}
	if len(zones) < 100 {
		t.Fatalf("only %d Explorable and Safe zones", len(zones))
	}
	theMaps := 0
	for _, rid := range zones {
		for seed := uint64(1); seed <= 2; seed++ {
			tid := drawWorldTemplate(rid, 9999, seed)
			template := worldTemplates[tid]
			if template == nil {
				continue
			}
			m := generateWorldMap(rid, tid, seed)
			op := &worldOp{state: &worldState{}, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(seed)}
			for range 5000 {
				i := slices.IndexFunc(m.Attachments, func(a *worldAttachment) bool {
					return a.Type == worldAttachEvent && len(a.Effects) > 0 && worldEffects[a.Effects[0]].AutoActivate > 0
				})
				if i < 0 {
					break
				}
				next := m.Attachments[i]
				if err := op.event([2]uint32{next.Row, next.Column}, 0); err != nil {
					next.Effects = nil
				}
			}
			op.unfoldRepair()
			theMaps++
			wall := func(c [2]uint32) bool {
				if land, ok := m.land(c); ok && land.Type == worldTerrainFog && land.Distance == 0 {
					return true
				}
				return slices.ContainsFunc(m.cellAttachments(c[0], c[1]), func(a *worldAttachment) bool {
					return a.alive() && !a.allows(worldObstaclePass) && !a.allows(worldObstacleArrive)
				})
			}
			starts := worldStartCells(m, 1)
			if len(starts) == 0 {
				continue
			}
			arrives := map[[2]uint32]bool{starts[0]: true}
			queue := [][2]uint32{starts[0]}
			for len(queue) > 0 {
				c := queue[0]
				queue = queue[1:]
				for _, step := range worldSteps {
					n, ok := worldNeighbour(c, step)
					if ok && !arrives[n] && template.isWalkable(n[0], n[1]) && !wall(n) {
						arrives[n] = true
						queue = append(queue, n)
					}
				}
			}
			islands := map[[2]uint32]bool{}
			for _, a := range m.Attachments {
				if a.Type == worldAttachArtifact {
					islands[[2]uint32{a.Row, a.Column}] = true
				}
			}
			for _, a := range m.Attachments {
				c := [2]uint32{a.Row, a.Column}
				if a.Type == worldAttachArtifact || !a.alive() || (a.Type == worldAttachEvent && !a.allows(worldObstacleArrive)) {
					continue
				}
				if !arrives[c] {
					t.Errorf("zone %d (seed %d): %d at (%d,%d) enclosed", rid, seed, a.ID, c[0], c[1])
				}
				if islands[c] {
					t.Errorf("zone %d (seed %d): %d at (%d,%d) under an island", rid, seed, a.ID, c[0], c[1])
				}
			}
		}
	}
	t.Logf("%d zones, %d maps", len(zones), theMaps)
}
