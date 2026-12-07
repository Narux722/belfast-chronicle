package game

// Zones that start over (is_clear: the Obscured, Abyssal and File Zones,
// deleted when left) used to come back the same within the month: the map's
// seed is the commander's, the activation's and the map's, so the same
// layout was drawn again. Each start over now counts, and the count goes into
// the seed (a map never started over keeps its seed, and its layout).

// countRemake notes that map randomID was deleted to start over.
func (state *worldState) countRemake(randomID uint32) {
	if state.MapRemakes == nil {
		state.MapRemakes = map[uint32]uint32{}
	}
	state.MapRemakes[randomID]++
}

// remakeSalt is what a map's starts over add to its seed: 0 for none.
func (state *worldState) remakeSalt(randomID uint32) uint64 {
	n := state.MapRemakes[randomID]
	if n == 0 {
		return 0
	}
	return uint64(n) * 0x9e3779b97f4a7c15
}
