package game

// Weather and fog sources left behind by their device. A Promoted Pawn can
// leave a weather source (5100) or a fog source (5200, 5207), each with
// infection 1, which only its device takes away: the Weather Control Device
// (5101, a type 39 [5100, 5102]) or the Sea Fog Control Device (5202, a
// type 51 [[5200, 5203], [5207, 5203]]). The server used to apply 39 to
// strongholds and the Arbiter only and had no 51, so a zone whose device was
// used (its destroyed form, 5103 or 5204, on the map) kept the source and
// could never be secured. A stored map in that state is fixed when loaded:
// the source turns into what the device leaves (5102, 5203), as if the
// replacement had run.

import "slices"

// worldWeatherRepairs: the destroyed device, and the sources it replaces
// with what.
var worldWeatherRepairs = []struct {
	destroyed uint32
	from      []uint32
	to        uint32
}{
	{destroyed: 5103, from: []uint32{5100}, to: 5102},
	{destroyed: 5204, from: []uint32{5200, 5207}, to: 5203},
}

// repairWeatherSources turns the sources whose device was used into what it
// leaves; it tells whether it changed anything.
func repairWeatherSources(m *worldMap) bool {
	changed := false
	for _, repair := range worldWeatherRepairs {
		if _, ok := worldEvents[repair.to]; !ok {
			continue
		}
		used := false
		for _, a := range m.Attachments {
			if a.Type == worldAttachEvent && a.ID == repair.destroyed {
				used = true
				break
			}
		}
		if !used {
			continue
		}
		for _, a := range append([]*worldAttachment(nil), m.Attachments...) {
			if a.Type != worldAttachEvent || !slices.Contains(repair.from, a.ID) {
				continue
			}
			m.removeAttachment(a)
			m.addAttachment(newWorldEvent(repair.to, a.Row, a.Column))
			changed = true
		}
	}
	return changed
}
