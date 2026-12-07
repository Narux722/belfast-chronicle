package game

// The atlas's port marks (SC_33001 / SC_33102 port_list and
// new_flag_port_list, WorldAtlas:SetPortMarkList): a port of the player's
// camp whose shop has goods left, and one whose offer is new since it was
// last opened (CS_33401 takes the new mark off). Besides the marks the
// offers and purchases leave, a port whose shop refreshed since it was
// last opened (or that was never opened) has a fresh offer, so it gets
// both. They used to come only from the last visit: a refreshed port kept
// no mark until visited. What counts as "new" is read from the client
// taking the mark off on opening (no source says more).

import (
	"maps"
	"slices"
)

// portMarkLists are port_list and new_flag_port_list now.
func (state *worldState) portMarkLists() (marks, fresh []uint32) {
	marks, fresh = slices.Clone(state.PortMarks), slices.Clone(state.NewPortMarks)
	if !state.activated() {
		return marks, fresh
	}
	now := uint32(serverNow().Unix())
	for _, id := range slices.Sorted(maps.Keys(worldPortPools)) {
		if config, ok := worldPorts[id]; !ok || config.PortCamp != state.Camp {
			continue
		}
		if port := state.port(id); port != nil && port.NextRefresh > now {
			continue
		}
		if !slices.Contains(marks, id) {
			marks = append(marks, id)
		}
		if !slices.Contains(fresh, id) {
			fresh = append(fresh, id)
		}
	}
	return marks, fresh
}
