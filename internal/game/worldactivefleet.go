package game

// The active fleet after a reload: WorldProxy makes group_list[1] the
// active fleet, so the one the player switched to (OpReqSwitchFleet, kept
// in worldState.ActiveFleet) goes first. It used to go back to the first
// fleet on every reconnection.

// activeFirst are the fleets with the active one first, the others in
// their order.
func activeFirst(fleets []*worldFleet, active uint32) []*worldFleet {
	ordered := make([]*worldFleet, 0, len(fleets))
	for _, fleet := range fleets {
		if fleet.ID == active && !fleet.Submarine {
			ordered = append(ordered, fleet)
		}
	}
	for _, fleet := range fleets {
		if fleet.ID != active || fleet.Submarine {
			ordered = append(ordered, fleet)
		}
	}
	return ordered
}
