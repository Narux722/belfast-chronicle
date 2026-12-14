package game

// The Weather Anomaly Node of a zone with currents, whirlwinds or ice (9000,
// which others place): what "Perform Reconnaissance N time(s) in anomalous
// zones" counts.
//
// Its first effect runs by itself when the map is entered (the weather around
// it), and the last one is the hold that keeps on the map what nobody runs by
// standing on it (effective_num 5, more fleets than there are). So the client
// asks for nothing when a fleet gets there, and what happens is the server's:
// the reconnaissance is done, and the node goes.
//
//   - It counts by standing on it, not by entering the zone [JP wiki, the
//     explored zones: the cell the scanner shows as a special sea reaction has
//     to be stepped on; CN wiki: stepping on it once gives +1 adaptability].
//   - It goes away. No source says so; it is what the client needs: of all the
//     events that end in a hold, this is the only one its automatic search goes
//     to (auto_pri 2), which the JP wiki confirms, and nothing in the search
//     remembers having been there. With two of them, which the CN wiki gives as
//     normal in the higher seas, it would go from one to the other for good.

import "slices"

// reconnoitre is a fleet stopping on cell.
func (op *worldOp) reconnoitre(cell [2]uint32) {
	for _, ev := range op.m.cellAttachments(cell[0], cell[1]) {
		if ev.Type != worldAttachEvent || len(ev.Effects) != 1 || !worldReconNode(ev.ID) {
			continue
		}
		op.happened.Events = append(op.happened.Events, ev.ID)
		op.happened.Effects = append(op.happened.Effects, ev.Effects[0])
		op.m.removeAttachment(ev)
	}
}

// worldReconNode tells whether an event is one of those nodes: what counts
// for that achievement and ends in a hold.
func worldReconNode(id uint32) bool {
	anchor, ok := worldEventTriggers[id]
	effects := worldEvents[id].Effect
	return ok && slices.Contains(worldTriggerAnchors[anchor].targets, worldReconTarget) && worldHold(effects[len(effects)-1])
}

// worldHold tells whether an effect is one that only keeps its event on the
// map: it asks for more fleets than a map can have.
func worldHold(effect uint32) bool { return worldEffects[effect].EffectiveNum > worldMostFleets }

// worldMostFleets is how many fleets a map can have besides the submarines'
// (world_stage_template.fleet_num).
const worldMostFleets = 4
