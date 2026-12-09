package game

// The Obscured Zones' Siren reinforcements.
//
// While a Siren Rally Point stands, reinforcements come every 5 turns, and
// destroying a Rally Point brings a wave too and starts the 5 turns over
// (wiki JP セイレーン作戦/海域攻略 § 秘密海域: "5ターン毎に増援が出現する",
// "集結地点を破壊した時にも増援が出現するが、この時に上記の5ターンカウントが
// リセットされる"; wiki EN Operation Siren § Hidden: "Siren Rally Points
// spawning continuous reinforcements"). A wave is the tables' own: the
// controller 1000010's effect 10000101 (35: unless 20 of the
// "Mass-Produced Reinforcement Fleet" 1000011-1000013 are on the map
// already, 10000102: 9 [1000011, 1000012, 1000013], one of each at a cell
// of its grid). What the official server runs it with (the trigger effects
// 21/25/26/31 and their server-side table) is in no client; the turn is the
// player's, counted at the enemy's round that follows it (OpReqRound).
//
// On a big zone (9 areas, corrosion 5 and 6) the second Rally Point
// destroyed brings the elite Siren and the 5 turns go on (wiki JP: "2つ目の
// 集結地点を破壊した時にエリートセイレーンが出現する。この時は増援までのターン数
// はリセットされない"; the guide of the EN community: "In big maps (9 rooms)
// clearing 2 rally points will spawn a humanoid siren"): the elite comes
// only there.

import "slices"

const (
	worldReinforceEvery      = 5
	worldReinforceController = 1000010
	worldReinforceWave       = 10000101
	// the promoted wave (1000014: "Detecting powerful Siren reinforcements",
	// two of the Promoted Mass-Produced Reinforcement Fleets 1000015-1000017,
	// up to 30): once the first Rally Point is down [inferred, from the
	// tables]: that one brings 1000030, which says "Powerful hostile
	// reinforcements are approaching" and moves the zone from 100000 to
	// 100001, triggers nothing fires nor waits on: the zone's phase, which
	// only the server reads (wiki EN: reinforcements are medium fleets or
	// fleets with two modifiers, as 1000015-1000017's slg_buffnum)
	worldReinforcePromoted = 1000014
	worldPhasePromoted     = 100001
	// the elite Siren's controller (1000021-1000025, Mk. II DEFMOD), which
	// 1000031 brings with the second Rally Point down
	worldObscuredElite = 1000020
)

// obscuredBig tells whether m is a big Obscured Zone (9 areas).
func obscuredBig(m *worldMap) bool {
	template := worldTemplates[m.TemplateID]
	return template != nil && len(obscuredAreas(template)) >= 9
}

// obscuredRallies is how many Siren Rally Points stand on an Obscured Zone.
func obscuredRallies(m *worldMap) uint32 {
	n := uint32(0)
	for _, a := range m.Attachments {
		if a.Type == worldAttachEvent && worldEvents[a.ID].Name == worldRallyName {
			n++
		}
	}
	return n
}

func (op *worldOp) obscuredReinforced() bool {
	return worldZones[op.m.RandomID] == worldZoneObscured && !noWorldReinforcementsExt() // motor: an extension point (motor_ext.go)
}

// reinforceRound is the enemy's round on an Obscured Zone: the fifth since
// the last wave brings one.
func (op *worldOp) reinforceRound() {
	if !op.obscuredReinforced() || obscuredRallies(op.m) == 0 {
		return
	}
	op.m.ReinforceRounds++
	if op.m.ReinforceRounds >= worldReinforceEvery {
		op.reinforce()
	}
}

// reinforceRallyDown is the end of an operation on an Obscured Zone: a Siren
// Rally Point destroyed since the last count brings a wave (unless it was
// the last one: the zone is cleared then).
func (op *worldOp) reinforceRallyDown() {
	if worldZones[op.m.RandomID] != worldZoneObscured {
		return
	}
	n := obscuredRallies(op.m)
	// a big zone's second Rally Point down brings the elite instead, and the
	// count goes on
	second := obscuredBig(op.m) && op.m.Rallies >= 2 && n == op.m.Rallies-1 && n == 1
	if n < op.m.Rallies && n > 0 && op.obscuredReinforced() && !second {
		op.reinforce()
	}
	op.m.Rallies = n
}

// reinforce sends a wave and starts the count over.
func (op *worldOp) reinforce() {
	op.m.ReinforceRounds = 0
	op.m.ReinforceWaves++
	if op.m.armed(worldPhasePromoted) {
		op.runController(worldReinforcePromoted, 0) // worldtriggers.go
		return
	}
	effect, ok := worldEffects[worldReinforceWave]
	if !ok {
		return
	}
	controller := newWorldEvent(worldReinforceController, 0, 0)
	if next := op.resolveOnce(effect, effectParams(effect), controller); next != 0 {
		if err := op.runEffect(controller, next, 0); err != nil {
			return
		}
		// the server's own: not an effect the player's fleet set off
		op.happened.Effects = slices.DeleteFunc(op.happened.Effects, func(id uint32) bool { return id == next })
	}
}
