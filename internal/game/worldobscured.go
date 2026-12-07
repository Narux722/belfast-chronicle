package game

// The Obscured Zones by areas.
//
// Wiki JP セイレーン作戦/海域攻略 § 秘密海域の構造: three sizes, 9×9 with one
// area (corrosion 2), 15×15 with 4 (3-4), 21×21 with 9 (5-6); each area holds
// a Siren Rally Point or a gimmick, the small one a Rally Point alone; a Rally
// Point may be ringed by anomalous weather whose control device stands in
// another area. The tables agree: the Obscured maps use 9×9, 15×15 and 21×21
// templates by corrosion (1-2, 3-4, 5-6), the Rally Points' grid is the 9
// area centers ((4|10|16, 4|10|16)), and the area contents the size's
// controller (1000001-1000003) draws from are the four weather Rally Points
// (ice 1000100, wind 1000200, fog 1000300, current 1000400) and the gimmicks
// (1001000 the sealed area, 1001100 the Special Resource Node, 1001200 the
// Rare Resource Supply Crate, 1001300 the ambush; through 1000040-1000043,
// 1002000-1002300, 1002300 the trapped crate).
//
// What each area holds is the tables' (each template's root event 31x0y00
// puts one event per area; each area event, 31x0y01, runs 10000401-403):
//   - the size's controller draws 0 (small), 1 (medium) or 3 (big) of the
//     four weather Rally Points and the four area gimmicks (1001000 the
//     sealed area, 1001100 the Special Resource Node, 1001200 the Rare
//     Resource Supply Crate, 1001300 the ambush), and 0, 1 or 2 of the edge
//     markers 1000040, 1000042, 1000043 (their gimmicks 1002000, 1002200,
//     1002300; 1000041's 1002100 is in no draw);
//   - an area gets a plain Siren Rally Point (1000090) while the zone has
//     fewer than 1, 2 or 3 (10000404); else the next of: the control device
//     of a weather Rally Point drawn (1000103, 1000202, 1000304, 1000402, its
//     grid one cell off the area's center), an edge gimmick, the Guide Beacon
//     (1000006, big zones only), nothing.
// So a small zone has 1 Rally Point; a medium one 2 Rally Points, a device
// or an area gimmick and an edge gimmick; a big one 3 Rally Points, as many
// devices as weather ones, the other draws' gimmicks, 2 edge gimmicks and
// the beacon: 1, 4 and 9 areas. The guide of the EN community says the same
// ("Medium map has 4 rooms: 2 rally points + 0-1 Weather control device",
// "Big map has 9 rooms: 1 light house + 3 rally points + 0-2 Weather control
// devices"), and the wikis' 1, 2, 2, 3, 3 Rally Points. The size's
// controller's type 25 arms its triggers (100000, 100003 and the file
// triggers) as when it runs.

import (
	"math/rand/v2"
	"slices"
)

var (
	obscuredWeatherRallies = []uint32{1000100, 1000200, 1000300, 1000400}
	// the size's controller's draw (38): the weather Rally Points and the
	// area gimmicks; the edge markers' gimmicks
	obscuredDraw        = []uint32{1000100, 1000200, 1000300, 1000400, 1001000, 1001100, 1001200, 1001300}
	obscuredEdge        = []uint32{1002000, 1002200, 1002300}
	obscuredDevices     = map[uint32]uint32{1000100: 1000103, 1000200: 1000202, 1000300: 1000304, 1000400: 1000402}
	obscuredPlainRally  = uint32(1000090)
	obscuredGuideBeacon = uint32(1000006)
	// by size: up to 9, 15 and 21 rows
	obscuredControllers = []uint32{1000001, 1000002, 1000003}
)

// obscuredAreas are the area centers of a template (the Rally Points'
// grid), each moved to the nearest walkable cell within 2 when it isn't.
func obscuredAreas(template *worldTemplate) [][2]uint32 {
	var areas [][2]uint32
	for _, entry := range worldEvents[obscuredWeatherRallies[0]].Grid {
		if len(entry) < 2 || entry[0] < 0 || entry[1] < 0 {
			continue
		}
		center := [2]uint32{uint32(entry[0]), uint32(entry[1])}
		if !template.hasCell(center[0], center[1]) {
			continue
		}
		if cell, ok := nearestWalkable(template, center, 2); ok {
			areas = append(areas, cell)
		}
	}
	return areas
}

func nearestWalkable(template *worldTemplate, center [2]uint32, radius int) ([2]uint32, bool) {
	for d := 0; d <= radius; d++ {
		for dr := -d; dr <= d; dr++ {
			for dc := -d; dc <= d; dc++ {
				r, c := int(center[0])+dr, int(center[1])+dc
				if r < 0 || c < 0 || max(abs(dr), abs(dc)) != d {
					continue
				}
				if template.isWalkable(uint32(r), uint32(c)) {
					return [2]uint32{uint32(r), uint32(c)}, true
				}
			}
		}
	}
	return [2]uint32{}, false
}

// placeObscuredAreas lays an Obscured Zone out by its areas; false when the
// template has none (the older layout goes on then).
func placeObscuredAreas(m *worldMap, template *worldTemplate, rng *rand.Rand) bool {
	areas := obscuredAreas(template)
	if len(areas) == 0 {
		return false
	}
	rng.Shuffle(len(areas), func(i, j int) { areas[i], areas[j] = areas[j], areas[i] })
	// the size: its Rally Points, its draws, its edge gimmicks
	rallies, draws, edges := 1, 0, 0
	switch {
	case len(areas) >= 9:
		rallies, draws, edges = 3, 3, 2
	case len(areas) >= 4:
		rallies, draws, edges = 2, 1, 1
	}
	drawn := slices.Clone(obscuredDraw)
	rng.Shuffle(len(drawn), func(i, j int) { drawn[i], drawn[j] = drawn[j], drawn[i] })
	drawn = drawn[:draws]
	edge := slices.Clone(obscuredEdge)
	rng.Shuffle(len(edge), func(i, j int) { edge[i], edge[j] = edge[j], edge[i] })
	edge = edge[:edges]
	var rallyIDs, devices, gimmicks []uint32
	for _, id := range drawn {
		if device, ok := obscuredDevices[id]; ok {
			rallyIDs = append(rallyIDs, id)
			devices = append(devices, device)
		} else {
			gimmicks = append(gimmicks, id)
		}
	}
	for len(rallyIDs) < rallies {
		rallyIDs = append(rallyIDs, obscuredPlainRally)
	}
	rng.Shuffle(len(rallyIDs), func(i, j int) { rallyIDs[i], rallyIDs[j] = rallyIDs[j], rallyIDs[i] })
	next := 0
	for _, id := range rallyIDs {
		if next >= len(areas) {
			break
		}
		cell := areas[next]
		next++
		rally := newWorldEvent(id, cell[0], cell[1])
		rally.Effects = slices.DeleteFunc(rally.Effects, inertSpawn)
		if !m.addAttachment(rally) {
			continue
		}
		for _, fleet := range obscuredFleetEvents {
			spawnRelative(m, template, rally, fleet, nil, rng)
		}
	}
	// the devices one cell off an area's center
	for _, id := range devices {
		if next >= len(areas) {
			break
		}
		center := areas[next]
		next++
		var cells [][2]uint32
		for dr := -1; dr <= 1; dr++ {
			for dc := -1; dc <= 1; dc++ {
				r, c := int(center[0])+dr, int(center[1])+dc
				if (dr != 0 || dc != 0) && r >= 0 && c >= 0 && template.isWalkable(uint32(r), uint32(c)) && !m.occupied([2]uint32{uint32(r), uint32(c)}, nil) {
					cells = append(cells, [2]uint32{uint32(r), uint32(c)})
				}
			}
		}
		if len(cells) == 0 {
			cells = [][2]uint32{center}
		}
		cell := cells[rng.IntN(len(cells))]
		device := newWorldEvent(id, cell[0], cell[1])
		device.Effects = slices.DeleteFunc(device.Effects, inertSpawn)
		m.addAttachment(device)
	}
	rest := append(gimmicks, edge...)
	if len(areas) >= 9 {
		rest = append(rest, obscuredGuideBeacon)
	}
	for _, id := range rest {
		if next >= len(areas) {
			break
		}
		cell := areas[next]
		next++
		gimmick := newWorldEvent(id, cell[0], cell[1])
		gimmick.Effects = slices.DeleteFunc(gimmick.Effects, inertSpawn)
		m.addAttachment(gimmick)
	}
	// the size's controller arms its triggers (its type 25)
	controller := obscuredControllers[0]
	switch rows := templateRows(template); {
	case rows > 15:
		controller = obscuredControllers[2]
	case rows > 9:
		controller = obscuredControllers[1]
	}
	for _, e := range worldEvents[controller].Effect {
		if effect := worldEffects[e]; effect.EffectType == worldEffectTriggerReset {
			for _, t := range paramUints(effectParams(effect)) {
				m.arm(t)
			}
		}
	}
	return true
}

func templateRows(template *worldTemplate) uint32 {
	rows := uint32(0)
	for _, cell := range template.Grids {
		rows = max(rows, cell.Row+1)
	}
	return rows
}
