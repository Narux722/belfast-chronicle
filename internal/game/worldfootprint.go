package game

// The cells a structure of a Siren zone takes (motor, 2026-12-07).
// A zone's controller spreads "spot"
// events over rectangles of the template (10110001 in [5,5,10,10], 10110003
// in [2,2,13,13]...) and each spot unfolds by itself once the map shows
// (autoactivate): a big, medium or small island (101100012/13/14, type 36
// among 510-559), each island its scenery (47) and the exit-only blockers
// around it (501-509: a 3x3 ring for a 4x4 island), or a cluster of
// currents with a rock and the hidden Adaptive Tuning reward next to them
// (9320/9420: the EN wiki's "On normal maps there will be a hidden Adaptive
// Tuning reward nearby, which can be revealed using Scan Mode"). Which cell
// of the rectangle the official server picks no table says; the tables
// tell what it can't be: the client keeps one event per cell, a zone is
// secured only once every event with an infection is gone (WorldMap
// CheckMapPressing), so every "Pawn" and resource node must be reachable,
// and a hidden reward under an island's art would be drawn over (seen on
// the minimap only). The spots used to be placed by their own cell alone:
// the islands unfolded over what stood around them, walling in "Pawns" and
// nodes and covering the hidden rewards.
//
// Now a spot whose structure takes cells goes where all of them (the union
// of what its random branches can become) are on the map, walkable and
// free, keeping the open sea in one piece when it can; those cells stay
// reserved (worldMap.Reserved) for the structure's own pieces, and nothing
// else spawns on them.

import (
	"encoding/json"
	"maps"
	"math/rand/v2"
	"slices"
	"sync"
)

// worldReserve is a cell kept for the structure anchored at another cell;
// Wall when the structure more likely than not puts a wall there.
type worldReserve struct {
	Row          uint32 `json:"row"`
	Column       uint32 `json:"column"`
	AnchorRow    uint32 `json:"anchor_row"`
	AnchorColumn uint32 `json:"anchor_column"`
	Wall         bool   `json:"wall,omitempty"`
}

// worldFoot is what a structure unfolds into around its own cell: every
// offset something of it may take (Taken) and the ones a wall (an event a
// fleet can neither pass nor stop on: an island's blocker, a rock) more
// likely than not stands on (Walls), by the weights of its random branches.
type worldFoot struct {
	Taken [][2]int
	Walls [][2]int
}

var (
	worldFootprintMu    sync.Mutex
	worldFootprintCache = map[uint32]worldFoot{}
)

// worldFootprint is what event id unfolds into by itself around its own
// cell: the events its automatic effects spawn relative to it (10, one cell
// of each grid rectangle; through the branches 36, 38 and 53; and what those
// events unfold into in turn), its scenery (47) and its terrain (23). The
// event's own cell counts when something unfolds on it (a 1x1 island is its
// own blocker: a row of them walls the sea off too). Empty for an event that
// unfolds into nothing.
func worldFootprint(id uint32) worldFoot {
	worldFootprintMu.Lock()
	defer worldFootprintMu.Unlock()
	if foot, ok := worldFootprintCache[id]; ok {
		return foot
	}
	acc := footAccumulator{taken: map[[2]int]bool{}, wall: map[[2]int]float64{}}
	acc.event(id, [2]int{}, 1, map[uint32]bool{}, 0)
	var foot worldFoot
	for offset := range acc.taken {
		foot.Taken = append(foot.Taken, offset)
		if acc.wall[offset] >= 0.5 {
			foot.Walls = append(foot.Walls, offset)
		}
	}
	byPos := func(a, b [2]int) int {
		if a[0] != b[0] {
			return a[0] - b[0]
		}
		return a[1] - b[1]
	}
	slices.SortFunc(foot.Taken, byPos)
	slices.SortFunc(foot.Walls, byPos)
	worldFootprintCache[id] = foot
	return foot
}

// footAccumulator gathers a footprint: the offsets taken and the chance of
// a wall on each.
type footAccumulator struct {
	taken map[[2]int]bool
	wall  map[[2]int]float64
}

// event adds what event id, at offset at with chance p, unfolds into by
// itself: its effects in order until one that waits for a fleet.
func (acc footAccumulator) event(id uint32, at [2]int, p float64, seen map[uint32]bool, depth int) {
	if depth > 8 || worldScripted(id) {
		return
	}
	for _, effect := range worldEvents[id].Effect {
		if worldEffects[effect].AutoActivate == 0 {
			return
		}
		acc.effect(effect, at, p, seen, depth+1)
	}
}

func (acc footAccumulator) effect(id uint32, at [2]int, p float64, seen map[uint32]bool, depth int) {
	effect, ok := worldEffects[id]
	if !ok || depth > 8 || seen[id] {
		return
	}
	seen[id] = true
	defer delete(seen, id)
	params := effectParams(effect)
	switch effect.EffectType {
	case worldEffectSpawnRelative:
		for _, spawned := range paramUints(params) {
			config := worldEvents[spawned]
			wall := worldObstacleMasks[config.Obstacle]&(worldObstaclePass|worldObstacleArrive) == 0
			for _, entry := range config.Grid {
				if len(entry) == 2 {
					entry = []int32{entry[0], entry[1], entry[0], entry[1]}
				}
				if len(entry) != 4 {
					continue
				}
				// one cell of the rectangle (spawnRelative)
				n := float64((max(entry[0], entry[2]) - min(entry[0], entry[2]) + 1) * (max(entry[1], entry[3]) - min(entry[1], entry[3]) + 1))
				for dr := min(entry[0], entry[2]); dr <= max(entry[0], entry[2]); dr++ {
					for dc := min(entry[1], entry[3]); dc <= max(entry[1], entry[3]); dc++ {
						cell := [2]int{at[0] + int(dr), at[1] + int(dc)}
						acc.taken[cell] = true
						if wall {
							acc.wall[cell] += p / n
						}
						acc.event(spawned, cell, p/n, seen, depth+1)
					}
				}
			}
		}
	case worldEffectRandom:
		var options [][2]float64
		total := 0.0
		for _, raw := range params {
			var option []float64
			if json.Unmarshal(raw, &option) == nil && len(option) == 2 && option[1] > 0 {
				options = append(options, [2]float64{option[0], option[1]})
				total += option[1]
			}
		}
		for _, option := range options {
			if option[0] > 0 {
				acc.effect(uint32(option[0]), at, p*option[1]/total, seen, depth+1)
			}
		}
	case worldEffectChoose:
		// [n, [effects]]: n of them
		if len(params) == 2 {
			var list []uint32
			if n := rawUint(params[0]); json.Unmarshal(params[1], &list) == nil && len(list) > 0 {
				share := float64(min(int(n), len(list))) / float64(len(list))
				for _, next := range list {
					acc.effect(next, at, p*share, seen, depth+1)
				}
			}
		}
	case worldEffectSequence:
		for _, next := range paramUints(params) {
			acc.effect(next, at, p, seen, depth+1)
		}
	case worldEffectScenery, worldEffectTerrain:
		// [[rows], [columns], ...] offsets; the flat [row, column, ...]
		// terrain names absolute cells
		for _, raw := range params {
			var entry []json.RawMessage
			if json.Unmarshal(raw, &entry) != nil || len(entry) < 3 {
				continue
			}
			var rows, columns []int
			if json.Unmarshal(entry[0], &rows) != nil || json.Unmarshal(entry[1], &columns) != nil {
				continue
			}
			for _, dr := range rows {
				for _, dc := range columns {
					acc.taken[[2]int{at[0] + dr, at[1] + dc}] = true
				}
			}
		}
	}
}

// reservedFor tells whether cell is kept for a structure anchored elsewhere
// than anchor (nil: anywhere).
func (m *worldMap) reservedFor(cell [2]uint32, anchor *[2]uint32) bool {
	for _, r := range m.Reserved {
		if r.Row == cell[0] && r.Column == cell[1] && (anchor == nil || [2]uint32{r.AnchorRow, r.AnchorColumn} != *anchor) {
			return true
		}
	}
	return false
}

// reserve keeps the cells of foot around anchor for its structure.
func (m *worldMap) reserve(anchor [2]uint32, foot worldFoot) {
	for _, offset := range foot.Taken {
		r, c := int(anchor[0])+offset[0], int(anchor[1])+offset[1]
		if r < 0 || c < 0 {
			continue
		}
		cell := [2]uint32{uint32(r), uint32(c)}
		if !m.reservedFor(cell, nil) {
			m.Reserved = append(m.Reserved, worldReserve{Row: cell[0], Column: cell[1], AnchorRow: anchor[0], AnchorColumn: anchor[1],
				Wall: slices.Contains(foot.Walls, offset)})
		}
	}
}

// seaPieces counts the pieces of open sea: the walkable cells nothing walls
// (no wall of an event, no reserved wall, none of walls), four-connected.
// "Pawns" and nodes are cleared and then passed: they don't wall. A
// structure that adds a piece walls part of the zone off.
func (m *worldMap) seaPieces(template *worldTemplate, walls [][2]uint32) int {
	blocked := map[[2]uint32]bool{}
	for _, cell := range walls {
		blocked[cell] = true
	}
	for _, r := range m.Reserved {
		if r.Wall {
			blocked[[2]uint32{r.Row, r.Column}] = true
		}
	}
	for _, a := range m.Attachments {
		if a.alive() && !a.allows(worldObstaclePass) && !a.allows(worldObstacleArrive) {
			blocked[[2]uint32{a.Row, a.Column}] = true
		}
	}
	open := map[[2]uint32]bool{}
	for _, grid := range template.Grids {
		cell := [2]uint32{grid.Row, grid.Column}
		if grid.Walkable && !blocked[cell] {
			open[cell] = true
		}
	}
	seen := map[[2]uint32]bool{}
	pieces := 0
	for _, grid := range template.Grids {
		start := [2]uint32{grid.Row, grid.Column}
		if !open[start] || seen[start] {
			continue
		}
		pieces++
		seen[start] = true
		queue := [][2]uint32{start}
		for len(queue) > 0 {
			cell := queue[0]
			queue = queue[1:]
			for _, step := range worldSteps {
				next, ok := worldNeighbour(cell, step)
				if ok && open[next] && !seen[next] {
					seen[next] = true
					queue = append(queue, next)
				}
			}
		}
	}
	return pieces
}

// footprintCell picks, among cells, where an event whose structure takes
// foot goes: best, every cell of the structure on the map, walkable, free
// and not kept for another one, and no piece of open sea cut off; in a
// crowded zone where none is, the cell whose structure runs into the fewest
// cells (off the map, rock, taken or kept), the sea kept whole first. False
// when its own cell is nowhere free (the caller falls back to spawnCell).
func footprintCell(m *worldMap, template *worldTemplate, cells [][2]uint32, foot worldFoot, fleets []*worldFleet, rng *rand.Rand) ([2]uint32, bool) {
	const split = 1000 // a structure that cuts the sea in two goes after any that doesn't
	before := m.seaPieces(template, nil)
	best, picks := -1, [][2]uint32(nil)
	for _, cell := range cells {
		if !template.isWalkable(cell[0], cell[1]) || m.occupied(cell, fleets) || m.reservedFor(cell, nil) {
			continue
		}
		score := 0
		var walls [][2]uint32
		for _, offset := range foot.Taken {
			r, c := int(cell[0])+offset[0], int(cell[1])+offset[1]
			at := [2]uint32{uint32(max(r, 0)), uint32(max(c, 0))}
			if r < 0 || c < 0 || !template.hasCell(at[0], at[1]) || !template.isWalkable(at[0], at[1]) ||
				(offset != [2]int{} && (m.occupied(at, fleets) || m.reservedFor(at, nil))) {
				score++
				continue
			}
			if slices.Contains(foot.Walls, offset) {
				walls = append(walls, at)
			}
		}
		if pieces := m.seaPieces(template, walls); pieces > before {
			score += split * (pieces - before)
		}
		switch {
		case best < 0 || score < best:
			best, picks = score, [][2]uint32{cell}
		case score == best:
			picks = append(picks, cell)
		}
	}
	if len(picks) == 0 {
		return [2]uint32{}, false
	}
	return picks[rng.IntN(len(picks))], true
}

// spawnAnchor is the cell an event spawned relative to ev is anchored on
// (ev's), nil for an event spawned at absolute cells.
func spawnAnchor(ev *worldAttachment, relative bool) *[2]uint32 {
	if !relative || ev == nil {
		return nil
	}
	return &[2]uint32{ev.Row, ev.Column}
}

// offPort is cells without those around the map's port, which are the port's
// own: the client puts an attachment on each (WorldMap:SetupPort), and an event
// that appears out of sight on top of one never gets to its screen (the cell's
// notices overwrite each other, BaseDispatcher:DispatchEvent), so that a camera
// sent to it stops the game. When there is no other, the nearest free one: in a
// recording of the official game, the second event of "Chapter 5-4 Teatime",
// (6, 3) in its table and next to the port on (7, 3), is on (5, 3).
func offPort(m *worldMap, template *worldTemplate, cells [][2]uint32) [][2]uint32 {
	if template.port == 0 || len(cells) == 0 {
		return cells
	}
	onPort := func(c [2]uint32) bool { return template.isPortCell(c[0], c[1]) }
	if rest := slices.DeleteFunc(slices.Clone(cells), onPort); len(rest) > 0 {
		return rest
	}
	for _, near := range m.nearestFree(cells[0], 9) {
		if !onPort(near) {
			return [][2]uint32{near}
		}
	}
	return cells
}

// placeCell is where event id spawns among cells: a structure by its
// footprint (its cells then reserved), anything else by spawnCell, the cells
// kept for a structure only for that structure's own pieces (anchor: the
// cell of the event spawning id relative to itself, nil for none).
func placeCell(m *worldMap, template *worldTemplate, id uint32, cells [][2]uint32, fleets []*worldFleet, rng *rand.Rand, anchor *[2]uint32) [2]uint32 {
	cells = offPort(m, template, cells)
	if foot := worldFootprint(id); len(foot.Taken) > 0 && anchor == nil {
		if cell, ok := footprintCell(m, template, cells, foot, fleets, rng); ok {
			m.reserve(cell, foot)
			return cell
		}
	}
	free := slices.DeleteFunc(slices.Clone(cells), func(c [2]uint32) bool { return m.reservedFor(c, anchor) })
	if len(free) > 0 {
		cell := spawnCell(m, template, free, fleets, rng)
		if template.isWalkable(cell[0], cell[1]) && !m.occupied(cell, fleets) {
			return cell
		}
	}
	return spawnCell(m, template, cells, fleets, rng)
}

// unfoldRepair runs once, when a new Explorable zone's or Safe Zone's
// content has unfolded (no event left with an automatic next effect): what a
// fleet must reach (a "Pawn", a node, a box, the hidden reward) and a crowded
// zone still walled off, or that ended under an island's art, moves to the
// nearest free cell the fleets reach (the client gets both cells' update).
// Only then: what a promoted "Pawn" leaves later (an anomalous weather zone
// around its control device) is walled off on purpose.
func (op *worldOp) unfoldRepair() {
	m := op.m
	template := worldTemplates[m.TemplateID]
	if !m.Unfolding || template == nil {
		return
	}
	for _, a := range m.Attachments {
		if a.Type == worldAttachEvent && len(a.Effects) > 0 && worldEffects[a.Effects[0]].AutoActivate > 0 {
			return
		}
	}
	m.Unfolding = false
	var starts [][2]uint32
	for _, fleet := range op.state.Fleets {
		if !fleet.Submarine {
			starts = append(starts, fleetCell(fleet))
		}
	}
	if len(starts) == 0 {
		starts = worldStartCells(m, 1)
	}
	// what is beaten or taken on the way opens it; a current doesn't: a "Pawn"
	// between three islets and one couldn't be reached, nor its zone secured
	getsTo := func() map[[2]uint32]bool {
		reach := map[[2]uint32]bool{}
		for _, start := range starts {
			maps.Copy(reach, m.getsTo(start))
		}
		return reach
	}
	reach := getsTo()
	islands := m.islandCells()
	var gaps [][2]uint32
	free := func(cell [2]uint32) bool {
		_, covered := islands[cell]
		return reach[cell] && !m.carries(cell) && !covered && !m.reservedFor(cell, nil) && !m.occupied(cell, op.state.Fleets) && !slices.Contains(starts, cell)
	}
	for _, a := range m.Attachments {
		cell := [2]uint32{a.Row, a.Column}
		target := a.alive() && (a.Type != worldAttachEvent || a.allows(worldObstacleArrive))
		rock, covered := islands[cell]
		if !target || a.Type == worldAttachArtifact || (reach[cell] && !covered) {
			continue
		}
		best, bestDistance := [2]uint32{}, -1
		for to := range reach {
			if !free(to) {
				continue
			}
			d := abs(int(to[0])-int(cell[0])) + abs(int(to[1])-int(cell[1]))
			if bestDistance < 0 || d < bestDistance || d == bestDistance && (to[0] < best[0] || to[0] == best[0] && to[1] < best[1]) {
				best, bestDistance = to, d
			}
		}
		if bestDistance < 0 {
			continue
		}
		a.Row, a.Column = best[0], best[1]
		if rock != 0 {
			gaps = append(gaps, cell)
		}
		op.mark(cell)
		op.mark(best)
	}
	// the rock each thing kept out of its island goes in, or the fleets would
	// sail over the drawing: where it closes the way to nothing
	for _, cell := range gaps {
		if m.occupied(cell, op.state.Fleets) || slices.Contains(starts, cell) {
			continue
		}
		before := len(getsTo())
		rock := newWorldEvent(islands[cell], cell[0], cell[1])
		if m.addAttachment(rock) && len(getsTo()) < before-1 {
			m.Attachments = slices.DeleteFunc(m.Attachments, func(a *worldAttachment) bool { return a == rock })
		}
	}
}

// islandCells are the cells the map's islands are drawn over, with the rock
// each island puts there (0: none, the island's own cell). An island's rock
// doesn't go where something is already (spawnEvents), so that a cell of these
// may be open sea: a fleet can stop on it, and what stands there is seen on
// top of the island.
func (m *worldMap) islandCells() map[[2]uint32]uint32 {
	cells := map[[2]uint32]uint32{}
	for _, a := range m.Attachments {
		if a.Type != worldAttachArtifact {
			continue
		}
		if own := [2]uint32{a.Row, a.Column}; cells[own] == 0 {
			cells[own] = 0
		}
		for _, id := range worldEvents[a.ID].Effect {
			if worldEffects[id].EffectType != worldEffectSpawnRelative {
				continue
			}
			for _, rock := range paramUints(effectParams(worldEffects[id])) {
				if worldObstacleMasks[worldEvents[rock].Obstacle]&worldObstacleArrive != 0 {
					continue
				}
				for _, entry := range worldEvents[rock].Grid {
					if len(entry) < 2 {
						continue
					}
					if r, c := int(a.Row)+int(entry[0]), int(a.Column)+int(entry[1]); r >= 0 && c >= 0 {
						cells[[2]uint32{uint32(r), uint32(c)}] = rock
					}
				}
			}
		}
	}
	return cells
}

// carries tells whether a cell's terrain takes a fleet somewhere else: no path
// goes through one (WorldMapCell.TerrainObstacleConfig), the fleet goes as far
// as it and then where it is taken.
func (m *worldMap) carries(cell [2]uint32) bool {
	land, ok := m.land(cell)
	return ok && (land.Type == worldTerrainStream || land.Type == worldTerrainIce || land.Type == worldTerrainWind)
}
