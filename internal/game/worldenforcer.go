package game

// The Enforcer practices (maps 44000, 44001 and 44002): what the official
// server puts on them, from the client's tables (world_event_template, the
// families 7022, 7023 and 7024; templates 440000, 440010 and 440020). They
// used to get random enemies and boxes like any danger zone.
//
// At the start, every event of the map's family that no effect brings
// (not a target of a type 9, 10 or 51 effect, not a type 39 replacement),
// one per entry of its grid, the walls on every cell of theirs: walls,
// fleets, chests, the 2 or 3 devices, the blocks and their guards, the
// enclosure and the intro. Not at the start:
//   - X250, which comes once the last device is down, at (0,0); its own
//     effects lift the enclosure (11) and bring the Enforcer (9);
//   - 7023010 and 7024013, twins of 7023000 and 7024003 (same grid, the
//     icon qianghexin2) with no effect bringing them;
//   - 7022101 and 7022102, grid (0,0) and base of nothing: the only enemy
//     rows of the table so, where 7023 and 7024 have real cells (inferred).
// The rule is inferred from the tables and the hints (strong): no capture
// shows when the official server puts X250.

import (
	"math/rand/v2"
	"slices"
)

// worldEnforcerFamilies are the practice maps and their event family.
var worldEnforcerFamilies = map[uint32]uint32{44000: 7022, 44001: 7023, 44002: 7024}

// worldEnforcerEnclosures are each family's enclosure, which X250 lifts.
var worldEnforcerEnclosures = map[uint32]uint32{7022: 7022340, 7023: 7023300, 7024: 7024300}

// worldEnforcerHeld are the family events that don't go on at the start
// besides X250 and the ones an effect brings.
var worldEnforcerHeld = map[uint32]bool{7023010: true, 7024013: true, 7022101: true, 7022102: true}

// enforcerStartEvents are a family's events at the start, in id order.
func enforcerStartEvents(family uint32) []uint32 {
	var ids []uint32
	for id := range worldEvents {
		if id/1000 != family || id%1000 == 250 || worldSpawnedEvents[id] || worldEnforcerHeld[id] {
			continue
		}
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

// enforcerDevices are a family's devices (X200, X210, X220).
func enforcerDevices(family uint32) []uint32 {
	var ids []uint32
	for _, n := range []uint32{200, 210, 220} {
		if _, ok := worldEvents[family*1000+n]; ok {
			ids = append(ids, family*1000+n)
		}
	}
	return ids
}

// placeEnforcerPractice puts a practice map's start (generateWorldMap); false
// for other maps. The map is marked as made with X250 held back.
func placeEnforcerPractice(m *worldMap, template *worldTemplate, randomID uint32, rng *rand.Rand) bool {
	family, ok := worldEnforcerFamilies[randomID]
	if !ok {
		return false
	}
	for _, id := range enforcerStartEvents(family) {
		spawnWorldEvent(m, template, id, nil, rng)
	}
	m.Generation = max(m.Generation, worldStoryGeneration)
	return true
}

// enforcerOutdated tells whether a stored practice map was made before
// its official start (outdated() makes it again).
func enforcerOutdated(m *worldMap) bool {
	_, practice := worldEnforcerFamilies[m.RandomID]
	return practice && m.Generation < worldStoryGeneration
}

// releaseEnforcer puts X250 at (0,0) once the family's devices are all down,
// while the enclosure it lifts is still there (so only once).
func (op *worldOp) releaseEnforcer() {
	family, ok := worldEnforcerFamilies[op.m.RandomID]
	if !ok || op.m.Generation < worldStoryGeneration {
		return
	}
	devices, enclosure, x250 := enforcerDevices(family), worldEnforcerEnclosures[family], family*1000+250
	if _, ok := worldEvents[x250]; !ok || len(devices) == 0 {
		return
	}
	enclosed := false
	for _, a := range op.m.Attachments {
		if a.Type != worldAttachEvent {
			continue
		}
		if a.ID == x250 || slices.Contains(devices, a.ID) {
			return
		}
		enclosed = enclosed || a.ID == enclosure
	}
	if !enclosed {
		return
	}
	if attachment := newWorldEvent(x250, 0, 0); op.m.addAttachment(attachment) {
		op.mark([2]uint32{0, 0})
	}
}
