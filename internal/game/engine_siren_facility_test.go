package game

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// facilityOf is a floor of a Research Facility with a fleet on its entry.
func facilityOf(t *testing.T, randomID uint32) *worldOp {
	t.Helper()
	m := generateWorldMap(randomID, worldRandomMaps[randomID].Templates[0][0], 1)
	fleet := &worldFleet{ID: 1}
	state := &worldState{MapID: randomID, EnterMapID: 83, Fleets: []*worldFleet{fleet}}
	op := &worldOp{m: m, state: state, fleet: fleet, rng: rand.New(rand.NewPCG(1, 1)), reply: &protobuf.SC_33104{}}
	cells := storyLanding(m, nil, 1)
	if len(cells) != 1 || cells[0] != [2]uint32{14, 3} {
		t.Fatalf("map %d: the fleet comes in on %v", randomID, cells)
	}
	fleet.Row, fleet.Column = cells[0][0], cells[0][1]
	return op
}

// stepOn puts the fleet on a cell and runs what is there, as the client asks
// for it: the next effect of what the fleet stands on, until nothing is left.
func stepOn(t *testing.T, op *worldOp, cell [2]uint32) {
	t.Helper()
	op.fleet.Row, op.fleet.Column = cell[0], cell[1]
	if op.m.cellEvent(cell) == nil {
		t.Fatalf("map %d: nothing on %v", op.m.RandomID, cell)
	}
	for range 200 {
		ev := op.m.cellEvent(fleetCell(op.fleet))
		if ev == nil {
			return
		}
		next := worldEffects[ev.Effects[0]]
		if next.EffectiveNum > 1 || next.EffectType == worldEffectTeleport || next.EffectType == worldEffectCondition {
			return
		}
		if err := op.event(fleetCell(op.fleet), 0); err != nil {
			t.Fatal(err)
		}
	}
	t.Fatalf("map %d: %v never ends", op.m.RandomID, cell)
}

func facilityCell(id uint32) [2]uint32 {
	entry := worldEvents[id].Grid[0]
	return [2]uint32{uint32(entry[0]), uint32(entry[1])}
}

// TestEngine_Siren_TwoFloorFacilities: the floors that have no events under
// their own number have their switches, the right order opens the way out and
// a wrong step starts over.
func TestEngine_Siren_TwoFloorFacilities(t *testing.T) {
	for random, first := range map[uint32]uint32{840: 24120, 841: 24224, 843: 24420, 844: 24524, 846: 24720, 847: 24820, 849: 25020} {
		exit := first/100*100 + 40
		op := facilityOf(t, random)
		if !op.m.hasEvent(first) || op.m.hasEvent(exit) {
			t.Errorf("map %d: first switch %v, way out %v", random, op.m.hasEvent(first), op.m.hasEvent(exit))
			continue
		}
		next := first/100*100 + 21 // the second, third and fourth
		wrong := facilityCell(next + 1)
		if op.m.cellEvent(facilityCell(next)) == nil {
			t.Errorf("map %d: no switch where the second one goes", random)
		}
		// out of order: everything from the beginning
		stepOn(t, op, facilityCell(first))
		stepOn(t, op, wrong)
		if got := fleetCell(op.fleet); got != [2]uint32{14, 3} {
			t.Errorf("map %d: a wrong step leaves the fleet on %v", random, got)
		}
		again := first/100*100 + 20
		if !op.m.hasEvent(again) || op.m.hasEvent(next) {
			t.Errorf("map %d: it didn't start over: first %v, second %v", random, op.m.hasEvent(again), op.m.hasEvent(next))
			continue
		}
		for _, id := range []uint32{again, next, next + 1, next + 2} {
			if !op.m.hasEvent(id) {
				t.Errorf("map %d: switch %d isn't there in its turn", random, id)
				break
			}
			stepOn(t, op, facilityCell(id))
		}
		if !op.m.hasEvent(exit) {
			t.Errorf("map %d: the right order doesn't open the way out", random)
		}
	}
}

// TestEngine_Siren_FacilityTiles: on the last floor the way out opens when
// every yellow tile was stepped on, and only then.
func TestEngine_Siren_FacilityTiles(t *testing.T) {
	var tiles []uint32
	for id := uint32(25150); id <= 25176; id++ {
		if id != worldTileEntry { // the cell the fleets come in by has none
			tiles = append(tiles, id)
		}
	}
	for _, missing := range []int{0, 1} {
		op := facilityOf(t, 850)
		stepOn(t, op, facilityCell(25120))
		stepOn(t, op, facilityCell(25121))
		for _, id := range tiles[missing:] {
			if !op.m.hasEvent(id) {
				t.Fatalf("tile %d isn't there", id)
			}
			stepOn(t, op, facilityCell(id))
		}
		stepOn(t, op, facilityCell(25122))
		if all := op.m.hasEvent(worldTileAll); all != (missing == 0) {
			t.Errorf("%d tiles missing: the last switch is there: %v", missing, all)
		}
		stepOn(t, op, facilityCell(worldTileAll))
		if out := op.m.hasEvent(25140); out != (missing == 0) {
			t.Errorf("%d tiles missing: the way out is open: %v", missing, out)
		}
	}
	// a tile already stepped on starts over
	op := facilityOf(t, 850)
	stepOn(t, op, facilityCell(25120))
	stepOn(t, op, facilityCell(25150))
	stepOn(t, op, facilityCell(25151))
	stepOn(t, op, facilityCell(25150))
	if fleetCell(op.fleet) != [2]uint32{14, 3} || op.m.hasEvent(25152) || !op.m.hasEvent(25120) {
		t.Errorf("stepping twice on a tile: fleet on %v, tiles %v, first switch %v", fleetCell(op.fleet), op.m.hasEvent(25152), op.m.hasEvent(25120))
	}
}

// TestEngine_Siren_FacilitiesEndTheirMission: every mission of a facility is
// over with the trigger its end fires, and its device is back on the zone
// while it isn't.
func TestEngine_Siren_FacilitiesEndTheirMission(t *testing.T) {
	missions := 0
	for id, config := range worldTasks {
		if len(config.TaskEvent) != 1 || config.TaskEvent[0]/100 != 890 {
			continue
		}
		missions++
		zone := config.FollowingRandom[0]
		m := generateWorldMap(zone, worldRandomMaps[zone].Templates[0][0], 1)
		state := &worldState{MapID: zone, Fleets: []*worldFleet{{ID: 1}}, Tasks: []worldTask{{ID: id, AcceptTime: 1}}}
		op := &worldOp{m: m, state: state, fleet: state.Fleets[0], rng: rand.New(rand.NewPCG(1, 1)), reply: &protobuf.SC_33104{}}
		op.facilityDoors(m)
		if !m.hasEvent(config.TaskEvent[0]) {
			t.Errorf("mission %d: no device on zone %d", id, zone)
		}
		// the device arms two triggers: the mission's and the facility's end
		ended := config.CompleteParameter[0] / 10 * 10
		op.fireTriggers(m.Attachments[0], []uint32{ended})
		if !slices.Contains(op.happened.Triggers, config.CompleteParameter[0]) {
			t.Errorf("mission %d: %d fires %v", id, ended, op.happened.Triggers)
		}
		if changed := state.recountWorldTasks(&op.happened); !slices.Contains(changed, id) {
			t.Errorf("mission %d isn't over", id)
		}
		m.Attachments = nil
		if op.facilityDoors(m); m.hasEvent(config.TaskEvent[0]) {
			t.Errorf("mission %d is over and its device is back", id)
		}
	}
	if missions != 12 {
		t.Errorf("%d facility missions, expected 12", missions)
	}
}

// TestEngine_Siren_TheFacilitysDoorIsNotUnderAnIsland: what a structure of
// the zone covers moves to where a fleet gets to; the rest stays.
func TestEngine_Siren_TheFacilitysDoorIsNotUnderAnIsland(t *testing.T) {
	const zone, door, island = 84, 89031, 505
	template := worldTemplates[worldRandomMaps[zone].Templates[0][0]]
	m := &worldMap{RandomID: zone, TemplateID: worldRandomMaps[zone].Templates[0][0]}
	m.addAttachment(newWorldEvent(door, 4, 4))
	m.uncover(template, door)
	if a := m.Attachments[0]; a.Row != 4 || a.Column != 4 {
		t.Fatalf("a device nothing covers moved to %d, %d", a.Row, a.Column)
	}
	m.addAttachment(newWorldEvent(island, 4, 4))
	m.uncover(template, door)
	a := m.Attachments[0]
	if a.Row == 4 && a.Column == 4 || chebyshev([2]uint32{a.Row, a.Column}, [2]uint32{4, 4}) != 1 || !m.stayPoint([2]uint32{a.Row, a.Column}, nil, nil) {
		t.Errorf("the covered device is on %d, %d", a.Row, a.Column)
	}
}

// TestEngine_Siren_TheGuardsTakeTheWayOut: the guards of the first facilities
// are what is on the cell of the device that led out.
func TestEngine_Siren_TheGuardsTakeTheWayOut(t *testing.T) {
	for random, pair := range map[uint32][2]uint32{800: {80001, 80099}, 803: {80307, 80399}} {
		m := generateWorldMap(random, worldRandomMaps[random].Templates[0][0], 1)
		op := &worldOp{m: m, state: &worldState{}, rng: rand.New(rand.NewPCG(1, 1)), reply: &protobuf.SC_33104{}}
		exit := worldFacilityGuards[pair[1]]
		if !m.hasEvent(exit) {
			t.Fatalf("facility %d: no way out at the start", random)
		}
		seal := newWorldEvent(pair[0], 0, 0)
		for _, id := range seal.Effects {
			if worldEffects[id].EffectType == worldEffectSpawnEvents {
				if err := op.runEffect(seal, id, 0); err != nil {
					t.Fatal(err)
				}
			}
		}
		if m.hasEvent(exit) || !m.hasEvent(pair[1]) {
			t.Errorf("facility %d: way out %v, guards %v", random, m.hasEvent(exit), m.hasEvent(pair[1]))
		}
		if ev := m.cellEvent(facilityCell(pair[1])); ev == nil || ev.ID != pair[1] {
			t.Errorf("facility %d: what the fleet finds there is %v", random, ev)
		}
	}
}

// TestEngine_Siren_TheOtherFleetsStayInTheCorners: on every floor with
// switches the first fleet comes in on the entry and the others on corners
// nobody gets to, from which the devices of 841 can be used.
func TestEngine_Siren_TheOtherFleetsStayInTheCorners(t *testing.T) {
	for random := range worldFacilityFamilies {
		m := generateWorldMap(random, worldRandomMaps[random].Templates[0][0], 1)
		cells := storyLanding(m, nil, 4)
		if len(cells) != 4 || cells[0] != [2]uint32{14, 3} {
			t.Fatalf("map %d: the fleets come in on %v", random, cells)
		}
		seen := m.getsTo(cells[0])
		for _, cell := range cells[1:] {
			if !worldTemplates[m.TemplateID].isWalkable(cell[0], cell[1]) || random != 844 && seen[cell] {
				t.Errorf("map %d: a fleet can't wait on %v", random, cell)
			}
		}
	}
	m := generateWorldMap(841, worldRandomMaps[841].Templates[0][0], 1)
	for device, corner := range map[uint32][2]uint32{24210: {11, 6}, 24211: {11, 6}, 24212: {17, 0}, 24213: {17, 0}} {
		if !m.getsTo(corner)[facilityCell(device)] {
			t.Errorf("the device %d can't be reached from %v", device, corner)
		}
	}
}
