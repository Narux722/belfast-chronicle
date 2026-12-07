package game

// A Safe Zone cleared again. The client starts a zone over on leaving only
// when its NeedClear holds (World WorldMap:NeedClear: is_sairen with no
// infection, the clear flag, or is_clear); a Safe Zone has neither is_sairen
// nor is_clear, so only the clear flag, which the closing event (family +
// 401, effect 45: "Enemy signals have completely disappeared") sets. The
// server put that event only when the zone was secured the first time and
// started the zone over with a rule of its own (a Safe Zone with no
// infection), which the client doesn't know: from the third visit of the
// month the server charged the entry the client didn't show. Now the closing
// event comes each time a secured Safe Zone is left with no infection
// (wiki EN, Operation Siren § Secured: "Clearing a Secured zone and leaving
// will reset it").

import "slices"

// reclearSafeZone puts the closing event on a secured Safe Zone with no
// infection left, once.
func (op *worldOp) reclearSafeZone() {
	if op.m == nil || worldZones[op.m.RandomID] != worldZoneSafe || op.m.Clear || op.m.infection() > 0 {
		return
	}
	if !slices.Contains(op.state.CleanChapters, op.m.RandomID) {
		return // the first time is the securing's (pressing)
	}
	op.securedEvents()
}
