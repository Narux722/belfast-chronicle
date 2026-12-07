package game

// The File Zones (world_chapter_random 20020-20022), where the file
// missions bought with a Classified Files Mission Logger lead (worldshop.go).
// Their templates have no controller event: their content is the event
// families 301-305, 311-315 and 321 of world_event_data, one per template
// in the same order (20020's five templates 200000-200040 → 301-305,
// 20021's 200100-200140 → 311-315, 20022's 200200 → 321): five, five and
// one on both sides, and each family's cells fit its template. The pairing
// is read from that numbering; no table names it. At the start go the
// family's events no effect brings: the walls, the Siren spawners (an
// enemy from three or five, effect 36) and, in 321, its fixed fleets,
// towers and floor locks. Not at the start:
//   - X100, a wall of wrecks on family 301's spawner cells in every family
//     (copied: in 302 it falls outside the template and would wall the
//     fleets in);
//   - 321010, family 301's spawner on exactly the cells of 321's own fleets
//     (321050-321052, whose trigger the 20022 missions wait on).
// Defeating the zone's Siren fleets gives the file missions' triggers
// (2501000-2501002). They used to get random enemies and boxes, so no file
// mission could be done. The wiki (EN "File Zones"): each File Zone grants
// one collection file; the missions' names say which ("File Mission 141-1"
// is the file 14101, "132-5 132-6" two), given on submit.

import (
	"math/rand/v2"
	"slices"
)

// worldFileZoneHeld are the family events that don't go on at the start.
var worldFileZoneHeld = map[uint32]bool{321010: true}

// worldFileZoneFamily is the event family of a File Zone map on
// templateID, 0 for other maps.
func worldFileZoneFamily(randomID, templateID uint32) uint32 {
	if randomID < 20020 || randomID > 20022 || templateID < 200000 {
		return 0
	}
	family := 300 + (templateID-200000)/100*10 + templateID%100/10 + 1
	if _, ok := worldEvents[family*1000]; !ok {
		return 0
	}
	return family
}

// fileZoneStartEvents are a File Zone family's events at the start, in id
// order.
func fileZoneStartEvents(family uint32) []uint32 {
	var ids []uint32
	for id := range worldEvents {
		if id/1000 == family && id%1000 != 100 && !worldSpawnedEvents[id] && !worldFileZoneHeld[id] {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

// placeFileZone puts a File Zone's start (generateWorldMap); false for
// other maps.
func placeFileZone(m *worldMap, template *worldTemplate, randomID uint32, rng *rand.Rand) bool {
	family := worldFileZoneFamily(randomID, m.TemplateID)
	if family == 0 {
		return false
	}
	for _, id := range fileZoneStartEvents(family) {
		spawnWorldEvent(m, template, id, nil, rng)
	}
	m.Generation = max(m.Generation, worldStoryGeneration)
	return true
}

