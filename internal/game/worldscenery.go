package game

// Scenery (effect type 47): the islands of the Explorable zones (events
// 510-559, enemyicon 4) run 47 [[[rows], [columns], event]] and then 505,
// which leaves the exit-only blockers 501-509 (obstacle 6, no icon) around
// them. 47 turns its event into a scenery attachment (TypeArtifact, 10) on
// each cell the offsets name from the event's own: the client draws it
// (WorldMapAttachment GetArtifaceInfo: floor(enemyicon / 2) == 2, and the
// map's NewArtifact) and it isn't alive, so it doesn't block by itself. It
// used to be ignored: the island went away and its blockers stayed, open sea
// a fleet couldn't enter ("Unable to reach target location"). In the
// client 9.3.397 every 47 is one cell, the event itself (610: [[[0], [0],
// 510]]).

import "encoding/json"

// worldEffectScenery is effect type 47.
const worldEffectScenery = 47

// placeScenery puts the scenery of a type 47 effect run by ev.
func (op *worldOp) placeScenery(ev *worldAttachment, params []json.RawMessage) {
	for _, raw := range params {
		var entry []json.RawMessage
		if json.Unmarshal(raw, &entry) != nil || len(entry) != 3 {
			continue
		}
		var rows, columns []int
		if json.Unmarshal(entry[0], &rows) != nil || json.Unmarshal(entry[1], &columns) != nil {
			continue
		}
		id := rawUint(entry[2])
		if _, ok := worldEvents[id]; !ok {
			continue
		}
		for _, dr := range rows {
			for _, dc := range columns {
				row, column := int(ev.Row)+dr, int(ev.Column)+dc
				if row < 0 || column < 0 {
					continue
				}
				scenery := &worldAttachment{Row: uint32(row), Column: uint32(column), Type: worldAttachArtifact, ID: id}
				if op.m.addAttachment(scenery) {
					op.mark([2]uint32{uint32(row), uint32(column)})
				}
			}
		}
	}
}
