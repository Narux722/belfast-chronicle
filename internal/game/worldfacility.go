package game

// The Siren Research Facilities (maps 800 to 869): where the Siren
// Transference Device a mission puts on a zone (3101 to 3402, "Investigate
// Siren Research Facility") takes the fleets.
//
// Four of them have two floors (840/841, 843/844, 846/847, 849/850) and no
// events of their own under their number: theirs are the families 241, 242,
// 244, 245, 247, 248, 250 and 251 (and 252, the last tiles of 251), which no
// map has. The tables tie them together: each first floor's Transference
// Device leads to its second floor (24440: [[844, [-1, -1], 2]]), and each
// second floor's back to the zone of its mission (24540: 83, where 89032 takes
// the fleets to 843). What the maps 841, 844, 847 and 850 have under their
// number are the events of "Ask TB for help" of the floor before them (84455
// takes 24420-24432 away, from 843); what brings those isn't in the tables.
//
// A floor is a closed room (rows 11 to 17) where four Switch Mechanisms are
// to be stepped on in the order the lights of the other room show (24401 to
// 24404). Stepping on the wrong one starts over: it takes them all away,
// moves the fleet to the entry (type 20, [[14, 3]]) and puts the first ones
// again.
//
// The Chinese wiki's page of these puzzles (大世界解密关合集) and recordings of
// the official game agree with that reading: on 841 "the controllers on the top
// right and the bottom left turn the inner and the outer current", on 844 they
// change "the cells above and below the starting one", on 847 a step takes the
// fleet to "the cell symmetric about the starting one", and 850 is "a drawing
// of a single stroke", where the tiles stepped on turn red and the other three
// fleets wait in the corners.

import (
	"slices"
	"sync"
)

// worldFacilityFamilies are the event families of the floors that have none
// under their own number.
var worldFacilityFamilies = map[uint32][]uint32{
	840: {241}, 841: {242},
	843: {244}, 844: {245},
	846: {247}, 847: {248},
	849: {250}, 850: {251, 252},
}

// The tiles of 850: each has to be stepped on once (25150 to 25176, "Our route
// didn't take us over every single yellow tile"). Each one, and the switches
// in between, fires this trigger; nothing in the tables waits on it, and
// nothing brings the last switch that opens the way out (25124) instead of
// the one that says that some tile is missing (25123): it comes when all of
// them have fired it.
const (
	worldTileTrigger = 251001
	worldTileShort   = 25123
	worldTileAll     = 25124
)

// worldTileEntry is the tile of the tables that isn't there: on (14, 3), the
// cell the fleets come in by, the one that starts over is from the first step,
// in a recording of the official game, and with it no single stroke goes over
// them all.
const worldTileEntry = 25162

// worldFacilityEvents are the events of a floor, by map, with the ones it
// starts with.
var worldFacilityEvents = sync.OnceValue(func() map[uint32]worldFacility {
	floors := map[uint32]worldFacility{}
	for random, families := range worldFacilityFamilies {
		var floor worldFacility
		for _, family := range families {
			for id := family * 100; id < family*100+100; id++ {
				if _, ok := worldEvents[id]; ok {
					floor.events = append(floor.events, id)
				}
			}
		}
		floor.start = startingEvents(floor.events)
		for _, id := range floor.events {
			for _, effect := range eventEffects(id, worldEffectMoveFleet) {
				if cell := rawCell(effect); cell != nil && len(worldEvents[id].Name) > 0 {
					floor.entry = *cell
				}
			}
		}
		floors[random] = floor
	}
	return floors
})

// startingEvents are the events of a family that are on its map from the
// start. What another event brings comes later; what one brings again after
// taking it away (a puzzle that starts over) was there before.
func startingEvents(events []uint32) []uint32 {
	later, again := map[uint32]bool{worldTileAll: true}, map[uint32]bool{}
	for _, id := range events {
		gone := map[uint32]bool{id: true}
		for _, e := range worldEvents[id].Effect {
			effect := worldEffects[e]
			for _, other := range paramUints(effectParams(effect)) {
				switch effect.EffectType {
				case worldEffectRemoveEvents:
					gone[other] = true
				case worldEffectSpawnEvents, worldEffectSpawnRelative:
					if gone[other] {
						again[other] = true
					} else {
						later[other] = true
					}
				}
			}
		}
	}
	var start []uint32
	for _, id := range events {
		// the first time, a switch may do more than it does after starting
		// over (24524 and 24520, on the same cell)
		if !later[id] && !(again[id] && slices.ContainsFunc(events, func(other uint32) bool {
			return other != id && !later[other] && !again[other] && worldEvents[other].Name != "" && sameGrid(id, other)
		})) {
			start = append(start, id)
		}
	}
	return withoutReplacements(start)
}

// withoutReplacements is a list of events, by id, without the ones that only
// come in the place of another of them (effect type 39): the Massive Ice Floe
// 82052 is what the Ice Floe 82051 becomes, on the same cell, once its Weather
// Control Device is used, and the currents' 82021 and 82022 become each other.
// What a replacement becomes in turn stays out too when it has no cells of its
// own (82301, 82303 and then 82302), not when it does: the obstacles of 86020
// and the free cells of 86021 change places through 86022 and 86023, and both
// are there from the start.
func withoutReplacements(events []uint32) []uint32 {
	out := map[uint32]bool{}
	for _, id := range events {
		if out[id] {
			continue
		}
		seen := map[uint32]bool{id: true}
		for queue, first := []uint32{id}, true; len(queue) > 0; first = false {
			var next []uint32
			for _, from := range queue {
				for _, to := range replacements()[from] {
					if seen[to] {
						continue
					}
					seen[to] = true
					next = append(next, to)
					if to > id && (first || sameGrid(id, to)) {
						out[to] = true
					}
				}
			}
			queue = next
		}
	}
	return slices.DeleteFunc(slices.Clone(events), func(id uint32) bool { return out[id] })
}

// replacements are the events each one is replaced with.
var replacements = sync.OnceValue(func() map[uint32][]uint32 {
	by := map[uint32][]uint32{}
	for _, effect := range worldEffects {
		if pair := paramUints(effectParams(effect)); effect.EffectType == worldEffectReplace && len(pair) == 2 && !slices.Contains(by[pair[0]], pair[1]) {
			by[pair[0]] = append(by[pair[0]], pair[1])
		}
	}
	return by
})

// isFacility tells whether a map is one of a Research Facility.
func isFacility(random uint32) bool { return random >= 800 && random < 870 }

type worldFacility struct {
	events, start []uint32
	entry         [2]uint32
}

func rawCell(effect worldEffect) *[2]uint32 {
	params := effectParams(effect)
	if len(params) == 0 {
		return nil
	}
	if to := rawInts(params[0]); len(to) == 2 && to[0] >= 0 && to[1] >= 0 {
		return &[2]uint32{uint32(to[0]), uint32(to[1])}
	}
	return nil
}

func sameGrid(a, b uint32) bool {
	return slices.EqualFunc(worldEvents[a].Grid, worldEvents[b].Grid, func(x, y []int32) bool { return slices.Equal(x, y) })
}

// worldFacilityPosts are where the other fleets go on the floors with
// switches: three corners of the room, closed off from the rest on all of
// them (templates 8400 to 8500). They are out of the way there, which the
// tiles of 850 need, and on 841 the devices that turn its currents (24210 to
// 24213) are inside two of those corners, where no fleet could get otherwise.
var worldFacilityPosts = [][2]uint32{{11, 6}, {17, 0}, {17, 6}}

// facilityLanding are the cells n fleets come in on, nil on a map that isn't
// one of those floors.
func facilityLanding(m *worldMap, n int) [][2]uint32 {
	if entries := worldPuzzleEntries[m.RandomID]; n > 0 && len(entries) > 0 {
		n = min(n, len(entries))
		return entries[:n:n]
	}
	floor, ok := worldFacilityEvents()[m.RandomID]
	if !ok || n == 0 {
		return nil
	}
	return append([][2]uint32{floor.entry}, worldFacilityPosts...)[:min(n, 1+len(worldFacilityPosts))]
}

// placeFacility puts on a floor the events it starts with, false for any
// other map.
func placeFacility(m *worldMap, template *worldTemplate) bool {
	floor, ok := worldFacilityEvents()[m.RandomID]
	if !ok {
		return false
	}
	for _, id := range floor.start {
		for _, entry := range worldEvents[id].Grid {
			for _, cell := range gridCells(template, entry) {
				m.addAttachment(newWorldEvent(id, cell[0], cell[1]))
			}
		}
	}
	return true
}

// spawnFacility is the spawn of a floor's events (type 9), false on any other
// map. A switch takes the place of the wrong one of its cell (24421 and
// 24430): they can't both be stepped on, and nothing takes the wrong one away.
// A tile that starts over (25180 to 25210, under the yellow ones) only comes
// where there is nothing, once the one over it is gone and the fleet with it:
// every step brings all of them again.
func (op *worldOp) spawnFacility(ids []uint32) bool {
	if _, ok := worldFacilityFamilies[op.m.RandomID]; !ok {
		return false
	}
	template := worldTemplates[op.m.TemplateID]
	for _, id := range ids {
		if id == worldTileEntry {
			continue
		}
		event := worldEvents[id]
		startsOver := event.Name == "" && event.Obstacle == 0 && len(eventEffects(id, worldEffectMoveFleet)) > 0
		for _, entry := range event.Grid {
			for _, cell := range gridCells(template, entry) {
				if startsOver && (len(op.m.cellAttachments(cell[0], cell[1])) > 0 || fleetAt(cell, op.state.Fleets, nil)) {
					continue
				}
				for _, a := range op.m.cellAttachments(cell[0], cell[1]) {
					if a.Type == worldAttachEvent && a.ID != id && event.Name != "" && worldEvents[a.ID].Name == event.Name && len(a.Effects) == len(worldEvents[a.ID].Effect) {
						op.m.removeAttachment(a)
					}
				}
				if op.m.addAttachment(newWorldEvent(id, cell[0], cell[1])) {
					op.mark(cell)
				}
			}
		}
	}
	return true
}

// facilityTriggers is what the facilities' triggers do (type 21). The tiles of
// 850 are counted. The one a facility's end fires (80099: 890110) brings the
// event that ends its mission (89111: the mission's own trigger, 890111, and
// its reward), which runs at once: the device that armed it is on another map.
func (op *worldOp) facilityTriggers(ids []uint32) {
	for _, t := range ids {
		if t == worldTileTrigger {
			if op.m.TriggerHits == nil {
				op.m.TriggerHits = map[uint32]uint32{}
			}
			op.m.TriggerHits[t]++
			if op.m.TriggerHits[t] >= worldTiles() {
				op.replaceEvents(worldTileShort, worldTileAll)
			}
			continue
		}
		if t < 890100 || t >= 890500 {
			continue
		}
		loadWorldTriggers()
		for _, id := range worldTriggerBound[t] {
			if worldFacilityEnd(id) && !slices.Contains(eventTriggers(id), t) {
				op.runController(id, 0)
			}
		}
	}
}

// The fleets that guard the first facilities come, when the seals are found, on
// the very cell of the device that leads out of them, to NY City (80099 on
// 80003, 80399 on 80308; no effect of the tables takes the device away). They
// take its place: with both there the device goes first, and beating them, what
// the mission asks for, could never be done.
var worldFacilityGuards = map[uint32]uint32{80099: 80003, 80399: 80308}

// dropGuardedExits takes away the devices whose cell a guard has come to.
func (m *worldMap) dropGuardedExits() {
	m.Attachments = slices.DeleteFunc(m.Attachments, func(a *worldAttachment) bool {
		return a.Type == worldAttachEvent && slices.ContainsFunc(m.Attachments, func(guard *worldAttachment) bool {
			return guard.Type == worldAttachEvent && worldFacilityGuards[guard.ID] == a.ID && guard.Row == a.Row && guard.Column == a.Column
		})
	})
}

// worldFacilityEnd tells whether an event is one that ends a facility's
// mission (89111 to 89144).
func worldFacilityEnd(id uint32) bool { return id/100 == 891 }

// worldTiles is how many times the trigger of the tiles fires.
var worldTiles = sync.OnceValue(func() uint32 {
	n := uint32(0)
	for _, id := range worldFacilityEvents()[850].events {
		if id != worldTileEntry && slices.Contains(eventTriggers(id), worldTileTrigger) {
			n++
		}
	}
	return n
})

// facilityReset is types 25 and 31 for the tiles: the count starts over.
func (op *worldOp) facilityReset(ids []uint32) {
	if slices.Contains(ids, worldTileTrigger) {
		delete(op.m.TriggerHits, worldTileTrigger)
	}
}

// facilityOutdated tells whether a stored floor was made before its events
// were known: it has none of them.
func facilityOutdated(m *worldMap) bool {
	floor, ok := worldFacilityEvents()[m.RandomID]
	return ok && !slices.ContainsFunc(m.Attachments, func(a *worldAttachment) bool {
		return a.Type == worldAttachEvent && slices.Contains(floor.events, a.ID)
	})
}

// facilityDoors puts back on a zone the device that leads to the facility of
// a mission that isn't done: going in takes it away, and the fleets may have
// left without finishing. One that was under an island comes out of it.
func (op *worldOp) facilityDoors(zone *worldMap) {
	template := worldTemplates[zone.TemplateID]
	for _, task := range op.state.Tasks {
		config := worldTasks[task.ID]
		if !task.alive() || config.CompleteCondition != worldTaskTrigger || task.Progress >= config.CompleteParameterNum ||
			len(config.FollowingRandom) == 0 || config.FollowingRandom[0] != zone.RandomID || template == nil {
			continue
		}
		for _, id := range config.TaskEvent {
			if id/100 != 890 {
				continue
			}
			if !zone.hasEvent(id) {
				spawnWorldEvent(zone, template, id, op.state.Fleets, op.rng)
			}
			zone.uncover(template, id)
		}
	}
}

// uncover moves an event that a structure of the zone (an island, a reef: what
// a fleet can't stop on) covers, or is to cover once it unfolds, to the nearest
// free cell from which most of the zone can be reached. The device of zone 84
// always goes to (4, 4), that of 21 to (5, 6), and the islands of an Explorable
// zone, anywhere: under one its mission couldn't be done nor the zone secured,
// and on an edge of one it would be seen on top of the island.
func (m *worldMap) uncover(template *worldTemplate, id uint32) {
	at := slices.IndexFunc(m.Attachments, func(a *worldAttachment) bool { return a.Type == worldAttachEvent && a.ID == id })
	if at < 0 {
		return
	}
	ev := m.Attachments[at]
	from := [2]uint32{ev.Row, ev.Column}
	islands := m.islandCells()
	if _, covered := islands[from]; !covered && m.stayPoint(from, nil, nil) && !(m.Unfolding && m.reservedFor(from, nil)) {
		return
	}
	free := slices.DeleteFunc(freeWorldCells(m, template), func(cell [2]uint32) bool {
		_, covered := islands[cell]
		return covered
	})
	slices.SortStableFunc(free, func(a, b [2]uint32) int { return chebyshev(a, from) - chebyshev(b, from) })
	for _, cell := range free {
		if len(m.getsTo(cell)) > len(template.Grids)/3 {
			ev.Row, ev.Column = cell[0], cell[1]
			return
		}
	}
}
