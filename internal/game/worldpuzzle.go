package game

// The Research Facilities of one floor that are puzzles of pieces (820, 823,
// 826, 860 and 866): a room whose currents, towers, corrosion, pillars or ice
// the fleet that goes in has to get across, with an Energy Matrix to bring back
// to its platform. Their events are all in the tables, but not what makes them
// go: some of them run again after each of the player's actions, or after some,
// armed by a trigger (effect type 25) and stopped by another (26, 31) that
// nothing in the client waits on.
//
// What each one is comes from the events' own texts and from recordings of the
// official game, where the rest was measured on the image: where the fleets
// come in, with three of them out of the way, and how the ice is counted. The
// text says "the ice floes will reform every 6 actions"; in the recording the
// outer ones are back after the third order to move and the inner ones after
// the sixth, an order being one whatever the cells it goes over.

import "slices"

// worldPuzzleEntries are where the fleets come in: the one that goes across,
// and the others.
var worldPuzzleEntries = map[uint32][][2]uint32{
	820: {{0, 1}, {8, 5}, {8, 11}, {0, 12}},
	823: {{10, 1}, {12, 0}, {12, 2}, {12, 4}},
	826: {{2, 3}, {0, 0}, {0, 1}, {1, 0}},
	860: {{12, 0}, {14, 0}, {14, 2}, {14, 4}},
	866: {{10, 5}, {12, 0}, {12, 2}, {12, 4}},
}

// worldPuzzleStarts are the events there from the start on the ones whose
// tables don't tell them from the ones that come later (startingEvents does for
// 820 and 860):
//   - 823: the towers are out of order (82381, 82382) until the device that
//     stops the currents is used (82380), which puts in their place the ones
//     that work; the first matrix is there like the ones after it (82371);
//   - 826: what its own start over puts again (82601: 82630, 82631, 82632,
//     82640, 82660 and 82621);
//   - 866: the ice that comes back (86615 to 86627) is the clocks'.
var worldPuzzleStarts = map[uint32][]uint32{
	823: {82350, 82371, 82372, 82380, 82381, 82382, 82385, 82386, 82398},
	826: {82621, 82622, 82630, 82631, 82632, 82640, 82660, 82698},
	866: {86600, 86605, 86610, 86620, 86630, 86631, 86640, 86641, 86698},
}

// worldPuzzleClocks are the triggers that bring an event again and again while
// they are armed, every so many of the player's actions.
var worldPuzzleClocks = map[uint32]struct{ event, every uint32 }{
	823001: {82301, 1}, // the towers turn
	826001: {82611, 1}, // the corrosion gets out of its three sources
	826002: {82612, 1}, // and goes on
	866000: {86615, 3}, // the outer ice of the first device
	866001: {86617, 6}, // the inner one, and the device can be used again
	866010: {86625, 3},
	866011: {86627, 6},
}

// The corrosion of 826: a source, one that has spread and one that will.
const (
	worldCorrosionSource = 82601
	worldCorrosionSpread = 82602
	worldCorrosionNext   = 82603
)

func isPuzzle(random uint32) bool { return len(worldPuzzleEntries[random]) > 0 }

// puzzleStart puts on a puzzle the events it starts with: an event that only
// says something and goes (86600, with four cells to choose from) once.
func puzzleStart(m *worldMap, template *worldTemplate, family []uint32) {
	start := worldPuzzleStarts[m.RandomID]
	if start == nil {
		start = startingEvents(family)
	}
	for _, id := range start {
		for _, entry := range worldEvents[id].Grid {
			placed := false
			for _, cell := range gridCells(template, entry) {
				placed = m.addAttachment(newWorldEvent(id, cell[0], cell[1])) || placed
			}
			if placed && storyAutomatic(id) {
				break
			}
		}
	}
}

// puzzleClock arms a puzzle's clocks (type 25) or stops them (26, 31).
func (op *worldOp) puzzleClock(kind uint32, ids []uint32) {
	for _, t := range ids {
		if _, ok := worldPuzzleClocks[t]; !ok {
			continue
		}
		delete(op.m.TriggerHits, t)
		if op.m.disarm(t); kind == worldEffectTriggerReset {
			op.m.arm(t)
		}
	}
}

// puzzleRound is the turn after the player's: the clocks that are armed count
// it, and the ones that are due bring their event.
func (op *worldOp) puzzleRound() {
	if !isPuzzle(op.m.RandomID) {
		return
	}
	for _, t := range slices.Clone(op.m.Armed) {
		clock, ok := worldPuzzleClocks[t]
		if !ok {
			continue
		}
		if op.m.TriggerHits == nil {
			op.m.TriggerHits = map[uint32]uint32{}
		}
		if op.m.TriggerHits[t]++; op.m.TriggerHits[t] < clock.every {
			continue
		}
		op.m.TriggerHits[t] = 0
		op.bringClocked(clock.event)
	}
}

// bringClocked puts the event of a clock on the first of its cells that is
// free: it runs by itself, and goes.
func (op *worldOp) bringClocked(id uint32) {
	for _, a := range slices.Clone(op.m.Attachments) {
		if a.Type == worldAttachEvent && a.ID == id {
			op.m.removeAttachment(a)
			op.mark([2]uint32{a.Row, a.Column})
		}
	}
	for _, entry := range worldEvents[id].Grid {
		for _, cell := range gridCells(worldTemplates[op.m.TemplateID], entry) {
			if !fleetAt(cell, op.state.Fleets, nil) && op.m.addAttachment(newWorldEvent(id, cell[0], cell[1])) {
				op.mark(cell)
				return
			}
		}
	}
}

// spawnPuzzle is the spawn of a puzzle's events (types 9 and 10), false on any
// other map. An event named as many times as it has cells goes to all of them,
// whoever is there (what a tower sees, the fleet that didn't hide); what is
// moved or spreads, only where it fits.
func (op *worldOp) spawnPuzzle(ev *worldAttachment, ids []uint32, relative bool) bool {
	if !isPuzzle(op.m.RandomID) {
		return false
	}
	template := worldTemplates[op.m.TemplateID]
	for _, id := range slices.Compact(slices.Sorted(slices.Values(ids))) {
		left := len(slices.DeleteFunc(slices.Clone(ids), func(other uint32) bool { return other != id }))
		for _, entry := range worldEvents[id].Grid {
			if left == 0 {
				break
			}
			if !relative {
				for _, cell := range gridCells(template, entry) {
					if op.m.addAttachment(newWorldEvent(id, cell[0], cell[1])) {
						op.mark(cell)
					}
				}
				left--
				continue
			}
			if len(entry) < 2 || int32(ev.Row)+entry[0] < 0 || int32(ev.Column)+entry[1] < 0 {
				continue
			}
			left--
			from, cell := [2]uint32{ev.Row, ev.Column}, [2]uint32{uint32(int32(ev.Row) + entry[0]), uint32(int32(ev.Column) + entry[1])}
			if !template.isWalkable(cell[0], cell[1]) || op.m.barred(cell) || id == worldCorrosionNext && !op.m.corrodes(from, cell) {
				continue
			}
			if op.m.addAttachment(newWorldEvent(id, cell[0], cell[1])) {
				op.mark(cell)
			}
		}
	}
	return true
}

// barred tells whether something nobody gets over is on a cell.
func (m *worldMap) barred(cell [2]uint32) bool {
	return slices.ContainsFunc(m.cellAttachments(cell[0], cell[1]), func(a *worldAttachment) bool {
		return a.Type == worldAttachEvent && a.alive() && !a.allows(worldObstaclePass) && !a.allows(worldObstacleArrive)
	})
}

// corrodes tells whether the corrosion gets from a cell to the next one:
// "contact with obstacles or opposing ocean currents will halt the spread of
// corrosion", and where it already is it doesn't come again.
func (m *worldMap) corrodes(from, to [2]uint32) bool {
	if slices.ContainsFunc(m.cellAttachments(to[0], to[1]), func(a *worldAttachment) bool {
		return a.Type == worldAttachEvent && (a.ID == worldCorrosionSource || a.ID == worldCorrosionSpread || a.ID == worldCorrosionNext)
	}) {
		return false
	}
	land, ok := m.land(to)
	return !ok || land.Type != worldTerrainStream ||
		int32(from[0])-int32(to[0]) != land.DirRow || int32(from[1])-int32(to[1]) != land.DirColumn
}
