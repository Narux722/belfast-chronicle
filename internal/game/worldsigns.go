package game

// Signs covered by an event of their family (NY City's "Reserve
// Supplies"). A sign is an event with is_guide 1, obstacle 3 and the marker
// effect 410121 alone: a wall the fleet stops beside (WorldMapCell:CanArrive
// needs every attachment on the cell to let it in; OpTriggerSign runs the
// sign's effects from the next cell). NY City's supplies 20274-20276 come on
// the very cells of the signs 20271-20273 (same grids) and no effect removes
// those signs, so the supplies could never be picked up. An event of the same
// family (id/100) on a sign's cell takes its place: the client's tables pair
// them cell for cell, like other events that turn into another on their own
// cell (520 into 505, 9310 into 9311). Inferred from the tables, no capture;
// kept narrow to signs of the same family. A stored map with both on one cell
// is fixed when loaded.

import "slices"

// worldSign tells whether an event is a sign.
func worldSign(id uint32) bool {
	event, ok := worldEvents[id]
	return ok && event.IsGuide == 1 && event.Obstacle == 3 && slices.Equal(event.Effect, []uint32{410121})
}

// dropCoveredSigns removes the signs that share their cell with another
// event of their family; it tells whether it removed any.
func dropCoveredSigns(m *worldMap) bool {
	covered := map[[3]uint32]bool{}
	for _, a := range m.Attachments {
		if a.Type == worldAttachEvent && !worldSign(a.ID) {
			covered[[3]uint32{a.Row, a.Column, a.ID / 100}] = true
		}
	}
	before := len(m.Attachments)
	m.Attachments = slices.DeleteFunc(m.Attachments, func(a *worldAttachment) bool {
		return a.Type == worldAttachEvent && worldSign(a.ID) && covered[[3]uint32{a.Row, a.Column, a.ID / 100}]
	})
	return len(m.Attachments) != before
}
