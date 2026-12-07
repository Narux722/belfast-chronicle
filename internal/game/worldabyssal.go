package game

// The Abyssal Zones' structures (templates 140004-140006). Besides the
// boss's spawner and the corner fleets (placeAbyssalZone), world_event_data
// has the zone's layout on fixed cells, events of the family 4100 that no
// effect brings, so the server puts them: the walls (4100100-4100106: the
// outer border, the trap pillars, the inner ring 4100211 lifts as the fleet
// arrives, the corner walls the scanners lift and the gate the blockade
// device opens), the Siren Blockade Devices (4100200, its dialogue
// W400000; 4100210 and the arrival device 4100211, which picks the zone's
// weather) and the corner scanners (4100220, 4100221: "Scanning complete.
// The blockade has been lifted"). The wiki (CN 深渊海域, EN "Abyssal"):
// fleets hidden in the fog of the corners lift the Low Resolve. They used to
// be left out, the zone open and without its devices. Not put: the
// Enforcers' variants no difficulty branch brings (X1 and X5 of 4100051-
// 4100095), dead rows.

import (
	"math/rand/v2"
	"slices"
)

// abyssalStructureEvents are the family's events put at the start besides
// abyssalRootEvents, in id order.
func abyssalStructureEvents() []uint32 {
	var ids []uint32
	for id := range worldEvents {
		if id/1000 != 4100 || worldSpawnedEvents[id] || slices.Contains(abyssalRootEvents, id) {
			continue
		}
		if n := id % 1000; n >= 51 && n <= 99 {
			continue // the Enforcers
		}
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

// placeAbyssalStructures puts an Abyssal Zone's structures on their cells:
// a wall (obstacle 3) on every cell of its rectangles (4100104 closes a
// corner's column, 4100103 rings the centre), the others on one cell of
// each entry.
func placeAbyssalStructures(m *worldMap, template *worldTemplate, rng *rand.Rand) {
	for _, id := range abyssalStructureEvents() {
		if worldEvents[id].Obstacle != 3 {
			spawnWorldEvent(m, template, id, nil, rng)
			continue
		}
		for _, entry := range worldEvents[id].Grid {
			for _, cell := range gridCells(template, entry) {
				m.addAttachment(newWorldEvent(id, cell[0], cell[1]))
			}
		}
	}
}
