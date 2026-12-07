package game

// A META ship collected from a build when one of its group is owned already
// (GetShipCommand): the client doesn't put it in the dock and gives its
// crystals or, with the owned one at its last Somatic Activation, 10 Crystal
// Fragments (MetaCharacterConst.addReMetaTransItem, metaDuplicateDrop). The
// build's SC_12026 still lists the ship, which the client converts; the
// server gives the same items and keeps no copy. Collected builds used to
// skip metaDuplicateDrop, so the copies stayed in the dock (two Pamiat'
// Merkuria META on 2026-12-04).

import (
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// collectBuiltShip gives a finished build's ship, a META copy as its items.
func (tx *Tx) collectBuiltShip(templateID uint32) (*protobuf.SHIPINFO, error) {
	crystal, dup, err := tx.metaDuplicateDrop(templateID)
	if err != nil {
		return nil, err
	}
	ship, err := tx.AddShip(templateID)
	if err != nil || !dup {
		return ship, err
	}
	if err := tx.DeleteShip(tx.ctx, db.DeleteShipParams{ID: ship.GetId(), CommanderID: tx.commanderID}); err != nil {
		return nil, err
	}
	return ship, tx.AddItem(crystal.GetId(), crystal.GetNumber())
}
