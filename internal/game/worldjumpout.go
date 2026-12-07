package game

// The maps a way out (OpReqJumpOut) starts over: world_chapter_template_reset
// reset_map, the template's own map and, for the two-map research
// facilities (840/841, 843/844, 846/847, 849/850), both; its tip says "The
// position of the Sirens will be reset". A map that resets on leaving
// anyway (WorldMap:NeedClear) is cleared by switchMap already; the others
// are forgotten here, the next entry makes them again. They used to stay as
// they were left.

import (
	"slices"

	"github.com/ggmolly/belfast/internal/db"
)

// resetJumpedMaps forgets the maps of resetMap after a way out from the map
// left, but the one the fleets are on now.
func (op *worldOp) resetJumpedMaps(left uint32, resetMap []uint32) error {
	for _, id := range resetMap {
		if id == op.m.RandomID || slices.Contains(op.cleared, id) {
			continue
		}
		op.state.Maps = slices.DeleteFunc(op.state.Maps, func(m worldMapID) bool { return m.RandomID == id })
		if id == left {
			op.cleared = append(op.cleared, id)
			continue
		}
		if err := op.tx.DeleteWorldMap(op.tx.ctx, db.DeleteWorldMapParams{CommanderID: op.tx.commanderID, RandomID: id}); err != nil {
			return err
		}
		op.state.countRemake(id)
	}
	return nil
}
