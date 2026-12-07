package game

// The server-side triggers of Operation Siren (effect types 21, 25, 26 and
// 31) where the tables tie them to events: the Obscured Zones, the Siren
// Communication Device and the drifting resources.
//
// The client has no code for these types (WorldMapAttachment knows none of
// them) and no client or data history ships the server's trigger table.
// What is read here comes from the tables themselves [inferido]:
//   - 25 [T] arms trigger T. The event that "waits" on T (has 26 [T] among
//     its effects) is what T brings: a Siren Rally Point arms 100011-100014
//     and the Ice Floe / Weather / Sea Fog / Ocean Current Control Device
//     (1000103, 1000202, 1000304, 1000402) waits on it; the edge controllers
//     1000040-1000043 arm 100031-100034, waited on by the area gimmicks
//     1002000-1002300 (1002300, the trapped crate). A trigger nothing fires
//     (no 21 [T] in the tables) brings its event at once: the device "appears
//     in some area" (wiki JP セイレーン作戦/海域攻略 § 秘密海域).
//   - 21 [T] fires T: when T is armed, the event that waits on it comes. The
//     Rally Points fire 100003-100005 when destroyed; the size's controller
//     arms 100003, whose event 1000030 arms 100004, whose event 1000031 brings
//     1000020: one Mk. II DEFMOD fleet (1000021-1000025, "Siren capital
//     fleet") when the second Rally Point falls (wiki JP: an elite Siren
//     then, from corrosion 5).
//   - 26 [T] and 31 [T] disarm T (the event it brought has come; the zone's
//     Transference Device waits on and closes all of them).
//   - The Siren Communication Device arms 1000-1002 and disarms them when a
//     fleet stands on it: while armed, every second move of the player's
//     fleets brings Siren reinforcements, for 5 turns (wiki JP セイレーン
//     通信装置; wiki EN: "every other turn, up to a limit", "deactivate after
//     a certain number of enemy fleet spawns"). The tables give the device
//     four states (5701-5704) and three unreferenced events that move it on,
//     one per trigger (5706: 5701 → 5702, 5707: 5702 → 5703, 5708: 5703 →
//     5704): 5702 and 5703 call one of their own "Pawn" fleets as they show
//     (5710-5712, no loot), 5704 a last one with loot (5717-5719), closes the
//     triggers and shuts the device down (5705). The second move brings 5706,
//     the fourth 5707, the fifth 5708.
//   - A trigger with a goal brings its event when fired that many times: the
//     drifting resources (5900 arms 1020, each of its five Resource Nodes
//     fires it) sink after three are taken (wiki EN Operation Siren: "After
//     recovering 3, the rest are lost"; wiki JP アイコン一覧: "どれかを3つ踏むと
//     消滅する"; wiki CN: "打捞3个后剩余两个消失").
// A map-wide controller an event brings (unnamed, every effect automatic:
// 1000030, 1000031, 1000020) runs on the server at once, as the client
// would ask for each of its effects.

import (
	"slices"
	"sync"
)

const (
	worldCommDeviceArm   = 5700 // the event that arms the device's triggers
	worldCommDevice      = 5701 // Siren Communication Device
	worldCommTurns       = 5
	worldTriggerWaitMost = 2 // an event waiting on more triggers closes a zone (its exits)
)

var worldCommTriggers = []uint32{1000, 1001, 1002}

// worldCommStates are the events that move the Communication Device on, by
// the move of the player's fleets that brings them.
var worldCommStates = map[uint32]uint32{2: 5706, 4: 5707, worldCommTurns: 5708}

// worldTriggerGoals are the triggers fired more than once before they bring
// their event, run on any map.
var worldTriggerGoals = map[uint32]uint32{1020: 3}

var (
	worldTriggerOnce  sync.Once
	worldTriggerBound map[uint32][]uint32 // trigger → the events that wait on it
	worldTriggerFired map[uint32]bool     // a type 21 fires the trigger
)

func loadWorldTriggers() {
	worldTriggerOnce.Do(func() {
		worldTriggerBound = map[uint32][]uint32{}
		worldTriggerFired = map[uint32]bool{}
		ids := make([]uint32, 0, len(worldEvents))
		for id := range worldEvents {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		for _, id := range ids {
			var waits []uint32
			for _, e := range worldEvents[id].Effect {
				effect := worldEffects[e]
				switch effect.EffectType {
				case worldEffectTriggerWait:
					waits = append(waits, paramUints(effectParams(effect))...)
				case worldEffectTrigger:
					for _, t := range paramUints(effectParams(effect)) {
						worldTriggerFired[t] = true
					}
				}
			}
			if len(waits) == 0 || len(waits) > worldTriggerWaitMost {
				continue
			}
			for _, t := range waits {
				worldTriggerBound[t] = append(worldTriggerBound[t], id)
			}
		}
	})
}

// triggersHere tells whether the map runs these triggers: an Obscured
// Zone's, or the Communication Device's anywhere.
func (op *worldOp) triggersHere(ids []uint32) bool {
	if worldZones[op.m.RandomID] == worldZoneObscured {
		return true
	}
	return slices.ContainsFunc(ids, func(t uint32) bool { return slices.Contains(worldCommTriggers, t) || worldTriggerGoals[t] > 0 })
}

func (m *worldMap) armed(t uint32) bool { return slices.Contains(m.Armed, t) }

func (m *worldMap) arm(t uint32) {
	if !m.armed(t) {
		m.Armed = append(m.Armed, t)
	}
}

func (m *worldMap) disarm(t uint32) {
	m.Armed = slices.DeleteFunc(m.Armed, func(x uint32) bool { return x == t })
}

// triggerEffect is a type 25, 26 or 31 effect of ev.
func (op *worldOp) triggerEffect(kind uint32, ev *worldAttachment, ids []uint32) {
	if !op.triggersHere(ids) {
		return
	}
	loadWorldTriggers()
	for _, t := range ids {
		if kind != worldEffectTriggerReset {
			op.m.disarm(t)
			delete(op.m.TriggerHits, t)
			continue
		}
		op.m.arm(t)
		if slices.Contains(worldCommTriggers, t) {
			op.m.CommMoves = 0
			continue
		}
		if !worldTriggerFired[t] && worldTriggerGoals[t] == 0 {
			op.bringTriggered(ev, t)
		}
	}
}

// fireTriggers is a type 21 effect of ev: the armed triggers bring their
// events.
func (op *worldOp) fireTriggers(ev *worldAttachment, ids []uint32) {
	if !op.triggersHere(ids) {
		return
	}
	loadWorldTriggers()
	// the triggers armed when it fires: what one brings arms the next
	// (1000030 arms 100004) for a later effect, not for this one
	armed := slices.Clone(op.m.Armed)
	for _, t := range ids {
		if !slices.Contains(armed, t) {
			continue
		}
		if goal := worldTriggerGoals[t]; goal > 1 {
			if op.m.TriggerHits == nil {
				op.m.TriggerHits = map[uint32]uint32{}
			}
			op.m.TriggerHits[t]++
			if op.m.TriggerHits[t] < goal {
				continue
			}
			delete(op.m.TriggerHits, t)
		}
		op.bringTriggered(ev, t)
	}
}

// bringTriggered brings the event that waits on t (the first of them not on
// the map nor ev itself) and disarms t.
func (op *worldOp) bringTriggered(ev *worldAttachment, t uint32) {
	for _, id := range worldTriggerBound[t] {
		if id == ev.ID || op.m.hasEvent(id) {
			continue
		}
		op.m.disarm(t)
		// what a trigger with a goal brings (5903: the resources sink) acts
		// on the whole map at once
		if worldController(id) || worldTriggerGoals[t] > 0 {
			op.runController(id, 0)
		} else {
			op.placeInArea(ev, id)
		}
		return
	}
}

// worldController tells whether an event is a map-wide controller: unnamed,
// each of its effects automatic, its grid more than one cell (the whole map,
// its edges; an area's gimmick, 1002000..., is one cell placed in an area).
func worldController(id uint32) bool {
	config, ok := worldEvents[id]
	if !ok || config.Name != "" || len(config.Effect) == 0 || len(config.EventOp) > 0 {
		return false
	}
	cells := 0
	for _, entry := range config.Grid {
		if len(entry) == 4 {
			cells += int(abs32(entry[2]-entry[0])+1) * int(abs32(entry[3]-entry[1])+1)
		} else {
			cells++
		}
	}
	if cells <= 1 {
		return false
	}
	return !slices.ContainsFunc(config.Effect, func(e uint32) bool { return worldEffects[e].AutoActivate == 0 })
}

func abs32(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

// runController runs a controller's effects on the server, as the client
// would ask for them: branches (35, 36) go on with the effect they pick, a
// controller it spawns runs too, the rest as any event's.
func (op *worldOp) runController(id uint32, depth int) {
	if depth > 4 {
		return
	}
	ctrl := newWorldEvent(id, 0, 0)
	queue := slices.Clone(worldEvents[id].Effect)
	for steps := 0; len(queue) > 0 && steps < 64; steps++ {
		e := queue[0]
		queue = queue[1:]
		effect, ok := worldEffects[e]
		if !ok {
			continue
		}
		switch effect.EffectType {
		case worldEffectCondition, worldEffectRandom:
			if next := op.resolveOnce(effect, effectParams(effect), ctrl); next != 0 {
				queue = append([]uint32{next}, queue...)
			}
			continue
		case worldEffectSpawnEvents, worldEffectSpawnRelative:
			var rest []uint32
			for _, spawned := range paramUints(effectParams(effect)) {
				if spawned == worldObscuredElite && !obscuredBig(op.m) {
					continue // the elite Siren comes on the big zones only (worldreinforce.go)
				}
				if worldController(spawned) {
					op.runController(spawned, depth+1)
				} else {
					rest = append(rest, spawned)
				}
			}
			op.spawnEvents(ctrl, rest, effect.EffectType == worldEffectSpawnRelative)
			continue
		case worldEffectTip:
			continue
		}
		_ = op.runEffect(ctrl, e, 0)
	}
}

// placeInArea puts an event a trigger brought in another area of the map
// than ev's: a free walkable cell 2-3 cells from another area's center, else
// any free one as far from ev as the map allows (4, 3, then 2 cells: a small
// zone has a single area).
func (op *worldOp) placeInArea(ev *worldAttachment, id uint32) {
	template := worldTemplates[op.m.TemplateID]
	if template == nil {
		return
	}
	from := [2]uint32{ev.Row, ev.Column}
	var near [][2]uint32
	far := map[int][][2]uint32{}
	areas := obscuredAreas(template)
	for _, cell := range freeWorldCells(op.m, template) {
		d := chebyshev(cell, from)
		if fleetAt(cell, op.state.Fleets, nil) || d < 2 {
			continue
		}
		far[min(d, 4)] = append(far[min(d, 4)], cell)
		if d >= 4 && slices.ContainsFunc(areas, func(center [2]uint32) bool {
			dc := chebyshev(cell, center)
			return dc >= 2 && dc <= 3 && chebyshev(center, from) > 3
		}) {
			near = append(near, cell)
		}
	}
	pool := near
	for d := 4; len(pool) == 0 && d >= 2; d-- {
		pool = far[d]
	}
	if len(pool) == 0 {
		return
	}
	cell := pool[op.rng.IntN(len(pool))]
	added := newWorldEvent(id, cell[0], cell[1])
	added.Effects = slices.DeleteFunc(added.Effects, inertSpawn)
	if op.m.addAttachment(added) {
		op.mark(cell)
	}
}

// commMove is a move of the player's fleets while the Communication
// Device's triggers are armed: the second, the fourth and the fifth move the
// device to its next state, whose own effects call the reinforcements (the
// client asks for them as the new device shows); the fifth shuts it down.
func (op *worldOp) commMove() {
	if !slices.ContainsFunc(worldCommTriggers, op.m.armed) || noWorldReinforcementsExt() { // motor: an extension point (motor_ext.go)
		return
	}
	op.m.CommMoves++
	if state, ok := worldCommStates[op.m.CommMoves]; ok {
		op.runController(state, 0)
	}
	if op.m.CommMoves >= worldCommTurns {
		for _, t := range worldCommTriggers {
			op.m.disarm(t)
		}
	}
}

func (m *worldMap) eventByID(id uint32) *worldAttachment {
	for _, a := range m.Attachments {
		if a.Type == worldAttachEvent && a.ID == id {
			return a
		}
	}
	return nil
}
