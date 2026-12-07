package game

// Map operation effects and effect 35 conditions the official server runs
// that the client's tables use and the engine didn't know:
//   - effect 15 [terrain type]: the map loses all its terrain of that type
//     (land_list): the Ocean Current Control Device's currents (823801), the
//     Arbiter's poison (70100430...), a device's fog (416031);
//   - effect 34 [buff]: a buff on the acting fleet (GROUPINFOUPDATE
//     buff_list): Restricted Movement 307 (world_SLGbuff_data) from the
//     Cute Seal 80001 and 371032;
//   - condition {"completerandom", X}: zone X is secured (clean_chapter),
//     so the story's last teleport goes to its Safe Zone (1000+X) rather
//     than to the Explorable X (203307: 1022 or 22);
//   - condition {"activerandom", X}: map X (a Safe Zone) is already one of
//     the world's maps (chapter_list), the research facilities' way out
//     (620871: 1066 or 66).
// The two conditions are read from where their branches lead (no source
// says more); they used to be false, so the fleets always ended on the
// Explorable zone.

import "slices"

const (
	worldEffectClearTerrain = 15
	worldEffectFleetBuff    = 34
)

// clearTerrain takes every land of the types off the map.
func (op *worldOp) clearTerrain(types []uint32) {
	for _, land := range slices.Clone(op.m.Lands) {
		if !slices.Contains(types, land.Type) {
			continue
		}
		cell := [2]uint32{land.Row, land.Column}
		op.m.Lands = slices.DeleteFunc(op.m.Lands, func(l worldLand) bool { return l.Row == cell[0] && l.Column == cell[1] })
		if !slices.Contains(op.lands, cell) {
			op.lands = append(op.lands, cell)
		}
	}
}

// fleetBuff adds one floor of each buff to the acting fleet.
func (op *worldOp) fleetBuff(ids []uint32) {
	if op.fleet == nil {
		return
	}
	for _, id := range ids {
		op.applyFleetBuff(op.fleet, id) // its floors, rounds and moves (worldtraps.go)
	}
}

// extraCondition tells whether a completerandom or activerandom condition
// holds.
func (op *worldOp) extraCondition(kind string, arg uint32) bool {
	switch kind {
	case "completerandom":
		return slices.Contains(op.state.CleanChapters, arg)
	case "activerandom":
		return slices.ContainsFunc(op.state.Maps, func(m worldMapID) bool { return m.RandomID == arg })
	}
	return false
}
