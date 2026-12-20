package game

import (
	"maps"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// drawnIslands are the cells the map's islands are drawn over: each island's
// own and the ones its rocks go to, from its footprint.
func drawnIslands(m *worldMap) map[[2]uint32]bool {
	cells := map[[2]uint32]bool{}
	for _, a := range m.Attachments {
		if a.Type != worldAttachArtifact {
			continue
		}
		cells[[2]uint32{a.Row, a.Column}] = true
		for _, offset := range worldFootprint(a.ID).Walls {
			if r, c := int(a.Row)+offset[0], int(a.Column)+offset[1]; r >= 0 && c >= 0 {
				cells[[2]uint32{uint32(r), uint32(c)}] = true
			}
		}
	}
	return cells
}

// TestEngine_Siren_TheFacilitysDoorIsSeenOnTheSea: the device a mission puts
// on a zone is never on top of an island, whether the mission comes before the
// zone unfolds or after. The device of zone 21 always goes to (5, 6), where the
// rock of an island on (4, 6) goes too: in one map in eleven it was seen there,
// on a cell of the island the fleets could sail to.
func TestEngine_Siren_TheFacilitysDoorIsSeenOnTheSea(t *testing.T) {
	doors := map[uint32]uint32{}
	for _, config := range worldTasks {
		if config.CompleteCondition != worldTaskTrigger || len(config.FollowingRandom) == 0 {
			continue
		}
		for _, id := range config.TaskEvent {
			if id/100 == 890 {
				doors[config.FollowingRandom[0]] = id
			}
		}
	}
	if len(doors) != 12 {
		t.Fatalf("%d zones with a facility's device, expected 12", len(doors))
	}
	for zone, door := range doors {
		for seed := uint64(1); seed <= 24; seed++ {
			before := seed%2 == 0
			tid := drawWorldTemplate(zone, 9999, seed)
			m, template, rng := generateWorldMap(zone, tid, seed), worldTemplates[tid], worldRand(seed)
			accept := func() {
				spawnWorldEvent(m, template, door, nil, rng)
				m.uncover(template, door)
			}
			if before {
				accept()
			}
			deployMap(m, rng)
			if !before {
				accept()
			}
			at := slices.IndexFunc(m.Attachments, func(a *worldAttachment) bool { return a.Type == worldAttachEvent && a.ID == door })
			if at < 0 {
				t.Errorf("zone %d (seed %d): no device", zone, seed)
				continue
			}
			if cell := [2]uint32{m.Attachments[at].Row, m.Attachments[at].Column}; drawnIslands(m)[cell] || !m.stayPoint(cell, nil, nil) {
				t.Errorf("zone %d (seed %d, mission before the zone unfolds: %v): the device is on an island, %v", zone, seed, before, cell)
			}
		}
	}
}

// deployMap unfolds a new map as the game asks for it: the automatic effects,
// one at a time, and the repair after the last.
func deployMap(m *worldMap, rng *rand.Rand) {
	op := &worldOp{state: &worldState{}, m: m, reply: &protobuf.SC_33104{}, rng: rng}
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
}

// TestEngine_Siren_StructuresNoEnclose: in each Explorable and Safe zone,
// with its contents deployed as the game asks for it (the controller's
// automatic effects, one per request) and the final repair, no "Pawn",
// node, chest or hidden reward is enclosed by islands or rocks (the fleets
// arrive from their entry cell; the currents are stepped on and the pawns
// and nodes are cleared) nor under an island's drawing. With the old
// placement (only the point's cell) 49 pawns, 42 promoted and 1,110 hidden
// rewards were enclosed and 1,756 objects were under islands in 7,500 maps.
// Looking only at each island's own cell, one thing in twelve maps was still
// seen on top of an island's edge, where its rock hadn't fit.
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
			deployMap(m, worldRand(seed))
			theMaps++
			starts := worldStartCells(m, 1)
			if len(starts) == 0 {
				continue
			}
			arrives := m.getsTo(starts[0]) // a current only leads where it goes
			islands := drawnIslands(m)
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
