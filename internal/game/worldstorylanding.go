package game

// Where the fleets come in on the maps that choose it: the story's, the Research
// Facilities (worldfacility.go), the Strongholds (worldstrongholdallied.go) and
// the Abyssal Zones. The client picks the cell of the map's edge that faces the
// zone they come from (WorldMap:CalcTransportPos), without looking at what is
// there: it may be a wall, or a part of the map closed until a later stage opens
// it. The official server doesn't use it: each story map has cells of its own
// for the fleets, which no client table has.
// worldStoryEntries are the ones that can be seen in recordings of the official
// game (public videos of the first time in the map, the cells counted from its
// islands and edges).
//
// For the others, the rule is the least that lets the story go on: the cell the
// client picked, or the nearest one to it from which the fleets get to what the
// story asks for now. Map 225 ("Chapter 3-6 One Fell Swoop") is reached from
// zone 91, where 3-5 ends, by (0, 5), a wall, next to a corner closed until a
// later stage.

import (
	"cmp"
	"slices"
)

// worldStoryEntries are the cells of each fleet on the story maps where they
// are known: 203 from zone 44 (the client picks (7, 0)), 204 from 22 ((0, 9), a
// rock), 205 from 24 ((2, 0)), 206 from 33 ((10, 3)), 215 from 111 ((0, 3)),
// 220, where an effect takes them, and the whole of chapter 5 (260-267).
var worldStoryEntries = map[uint32][][2]uint32{
	203: {{1, 0}, {0, 1}},
	204: {{0, 7}, {0, 6}},
	205: {{3, 0}, {4, 0}},
	206: {{10, 4}, {10, 3}},
	215: {{2, 10}, {2, 11}, {3, 10}, {3, 11}},
	220: {{11, 6}, {12, 6}, {11, 7}, {12, 7}},
	260: {{5, 0}, {4, 0}, {4, 1}, {5, 1}},
	261: {{13, 1}, {13, 0}, {12, 1}, {12, 0}},
	262: {{16, 5}, {17, 6}, {16, 6}, {17, 5}},
	263: {{2, 8}, {1, 7}, {2, 7}, {1, 8}},
	264: {{26, 9}, {25, 9}, {26, 7}, {25, 7}},
	265: {{11, 4}, {12, 4}, {11, 6}, {12, 6}},
	266: {{12, 7}, {11, 7}, {12, 6}, {11, 6}},
	267: {{3, 2}, {2, 2}, {2, 1}, {3, 1}},
}

// storyMoves tells whether an event carries a story map on: it spawns or
// takes away others, fires a trigger, hands a task out, moves the progress or
// the fleets. The rest is loot, scenery and guards.
func storyMoves(event uint32) bool {
	return slices.ContainsFunc(worldEvents[event].Effect, func(id uint32) bool {
		switch worldEffects[id].EffectType {
		case worldEffectSpawnEvents, worldEffectSpawnRelative, worldEffectRemoveEvents, worldEffectTrigger,
			worldEffectAcceptTask, worldEffectProgress, worldEffectTeleport, worldEffectCondition:
			return true
		}
		return false
	})
}

// storyAims are the cells a fleet has to get to now: those of the events on
// the map, and of the ones the map's own events are about to spawn, that carry
// the story on.
func storyAims(m *worldMap, template *worldTemplate) [][2]uint32 {
	var aims [][2]uint32
	add := func(event uint32, cells ...[2]uint32) {
		// motor: one a fleet can come onto (WorldConst.ObstacleConfig: 2 lets it
		// come, go and pass, 3 is a wall), as the one by the prologue's wall
		if worldObstacleMasks[worldEvents[event].Obstacle]&worldObstacleArrive != 0 && storyMoves(event) {
			aims = append(aims, cells...)
		}
	}
	for _, a := range m.Attachments {
		if a.Type != worldAttachEvent || !a.alive() || len(a.Effects) == 0 {
			continue
		}
		add(a.ID, [2]uint32{a.Row, a.Column})
		if !storyAutomatic(a.ID) {
			continue
		}
		for _, id := range a.Effects {
			if worldEffects[id].EffectType != worldEffectSpawnEvents {
				continue
			}
			for _, spawned := range paramUints(effectParams(worldEffects[id])) {
				for _, entry := range worldEvents[spawned].Grid {
					add(spawned, gridCells(template, entry)...)
				}
			}
		}
	}
	return aims
}

// getsTo are the cells a fleet gets to from one, as it is now: walking, and
// carried by currents, ice and whirlwinds, which no path goes through
// (WorldMapCell.TerrainObstacleConfig). What it can stop on, it can leave.
func (m *worldMap) getsTo(from [2]uint32) map[[2]uint32]bool {
	seen, queue := map[[2]uint32]bool{from: true}, [][2]uint32{from}
	for len(queue) > 0 {
		cell := queue[0]
		queue = queue[1:]
		for _, step := range worldSteps {
			next, ok := worldNeighbour(cell, step)
			if !ok || !m.walkable(next, nil, nil) || !m.stayPoint(next, nil, nil) && !m.cellAllows(next, worldObstaclePass) {
				continue
			}
			if !m.cellAllows(next, worldObstaclePass) {
				path := m.slide(cell, [][2]uint32{next}, nil, nil)
				if land, ok := m.land(next); ok && land.Type == worldTerrainWind {
					path = append(path, m.windPath(land, nil, nil)...)
				}
				if len(path) > 1 {
					seen[next] = true // what is on it is touched on the way
					next = path[len(path)-1]
				}
			}
			if !seen[next] {
				seen[next] = true
				queue = append(queue, next)
			}
		}
	}
	return seen
}

// storyLanding are the cells n fleets come in on, with the one the client
// picked (nil: none), on a story map; nil on any other, or when what the story
// asks for is out of everybody's reach.
func storyLanding(m *worldMap, picked *[2]uint32, n int) [][2]uint32 {
	template := worldTemplates[m.TemplateID]
	if template != nil && worldZones[m.RandomID] == worldZoneAbyssal {
		return abyssalLanding(m, n)
	}
	if cells := strongholdStartCells(m, n); cells != nil {
		return cells // two and two by its allied nodes, and not on the edge
	}
	if template == nil || n == 0 || len(worldEventFamily(m.RandomID)) == 0 {
		return nil
	}
	if cells := facilityLanding(m, n); cells != nil { // worldfacility.go
		return cells
	}
	if entry := worldStoryEntries[m.RandomID]; len(entry) > 0 {
		cells := slices.DeleteFunc(slices.Clone(entry), func(c [2]uint32) bool { return !m.stayPoint(c, nil, nil) })
		if len(cells) > 0 {
			for _, free := range m.nearestFree(cells[0], n+len(cells)) { // more fleets than the story had then
				if !slices.Contains(cells, free) {
					cells = append(cells, free)
				}
			}
			return cells[:min(n, len(cells))]
		}
	}
	aims := storyAims(m, template)
	if len(aims) == 0 {
		return nil
	}
	want := worldStartCells(m, 1)
	if picked != nil {
		want = [][2]uint32{*picked}
	}
	if len(want) == 0 {
		return nil
	}
	type landing struct {
		cell        [2]uint32
		reach, away int
	}
	var landings []landing
	for _, grid := range template.Grids {
		cell := [2]uint32{grid.Row, grid.Column}
		if !grid.Walkable || !m.stayPoint(cell, nil, nil) || cell != want[0] && len(m.cellAttachments(cell[0], cell[1])) > 0 {
			continue
		}
		seen, reach := m.getsTo(cell), 0
		for _, aim := range aims {
			if seen[aim] {
				reach++
			}
		}
		landings = append(landings, landing{cell, reach, chebyshev(cell, want[0])})
	}
	if len(landings) == 0 {
		return nil
	}
	// the nearest cell from which something of the story is reached, not the
	// one that reaches the most: a story map may begin behind a wall that its
	// first event takes away (map 202, the prologue's Exercise Area: the fleets
	// come in west of the wall, by the event that opens it)
	slices.SortStableFunc(landings, func(a, b landing) int {
		return cmp.Or(cmp.Compare(min(b.reach, 1), min(a.reach, 1)), cmp.Compare(a.away, b.away), cmp.Compare(b.reach, a.reach))
	})
	if landings[0].reach == 0 {
		return nil
	}
	// the other fleets next to the first, in the same part of the map
	first := landings[0].cell
	region := m.getsTo(first)
	landings = slices.DeleteFunc(landings, func(l landing) bool { return !region[l.cell] })
	slices.SortStableFunc(landings, func(a, b landing) int {
		return cmp.Compare(chebyshev(a.cell, first), chebyshev(b.cell, first))
	})
	var cells [][2]uint32
	for _, l := range landings[:min(n, len(landings))] {
		cells = append(cells, l.cell)
	}
	return cells
}

// worldAbyssalEntry is where the fleets come in on an Abyssal Zone, before its
// gate, in a recording of the official game: the client picks a cell of the edge
// that faces the zone they come from, which is in one of the corners its walls
// close off, and no fleet gets out of there.
var worldAbyssalEntry = [][2]uint32{{16, 5}, {16, 6}, {16, 7}, {15, 6}}

func abyssalLanding(m *worldMap, n int) [][2]uint32 {
	cells := slices.DeleteFunc(slices.Clone(worldAbyssalEntry), func(c [2]uint32) bool { return !m.stayPoint(c, nil, nil) })
	if len(cells) == 0 {
		return nil
	}
	return cells[:min(n, len(cells))]
}

// cornerCells are the n nearest cells to the map's first corner a fleet can
// stop on, walking from it down, up, right and left, if from there it gets to
// most of the map.
func (m *worldMap) cornerCells(template *worldTemplate, n int) [][2]uint32 {
	corner := [2]uint32{}
	seen, queue := map[[2]uint32]bool{corner: true}, [][2]uint32{corner}
	var cells [][2]uint32
	for len(queue) > 0 && len(cells) < n {
		cell := queue[0]
		queue = queue[1:]
		if cell != corner && template.isWalkable(cell[0], cell[1]) && len(m.cellAttachments(cell[0], cell[1])) == 0 && m.stayPoint(cell, nil, nil) &&
			!template.isPortCell(cell[0], cell[1]) {
			cells = append(cells, cell)
		}
		for _, step := range worldSteps {
			if next, ok := worldNeighbour(cell, step); ok && !seen[next] && template.hasCell(next[0], next[1]) {
				seen[next] = true
				queue = append(queue, next)
			}
		}
	}
	if len(cells) < n || len(m.getsTo(cells[0])) < len(template.Grids)/2 {
		return nil
	}
	return cells
}
