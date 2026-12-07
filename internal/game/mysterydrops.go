package game

// "Mystery" placeholders in rewards (local). Tasks award virtual items that
// stand for something the official server draws when it gives them: the
// Mystery Gear Parts (54012-54018: one of the parts their display_icon
// lists, dropPools), Mystery Skill Books (54005-54007) and Mystery Tech
// Packs (54032: a Mystery dropPacks entry). Upstream gave them as they are:
// they sat in the bag as items without a use, never opened. Here task
// rewards are resolved (resolveContent, the packs' content code) before
// they are given and shown, and those already in a commander's bag are
// turned into what they stand for at login.

import (
	"fmt"

	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// resolveMysteryDrops is drops with every placeholder drawn.
func resolveMysteryDrops(drops []*protobuf.DROPINFO) []*protobuf.DROPINFO {
	var out []*protobuf.DROPINFO
	for _, drop := range drops {
		out = resolveContent(out, drop.GetType(), drop.GetId(), drop.GetNumber())
	}
	return out
}

// mysteryPlaceholder tells whether id is a placeholder resolveContent draws.
func mysteryPlaceholder(id uint32) bool {
	if _, real := itemUses[id]; real {
		return false
	}
	if _, ok := dropPacks[id]; ok {
		return true
	}
	return len(dropPools[id]) > 0
}

// convertMysteryItems turns the placeholders in the commander's bag into what
// they stand for. It returns how many were turned.
func (tx *Tx) convertMysteryItems() (uint32, error) {
	rows, err := tx.ListItems(tx.ctx, tx.commanderID)
	if err != nil {
		return 0, err
	}
	converted := uint32(0)
	for _, row := range rows {
		if row.Count == 0 || !mysteryPlaceholder(row.ItemID) {
			continue
		}
		drops := resolveContent(nil, dropTypeItem, row.ItemID, row.Count)
		if err := tx.SpendItem(row.ItemID, row.Count); err != nil {
			return converted, err
		}
		if err := tx.grantDrops(drops); err != nil {
			return converted, err
		}
		converted += row.Count
	}
	if converted > 0 {
		logger.WithFields("MysteryDrops", logger.FieldValue("commander", tx.commanderID)).Info(fmt.Sprintf("%d mystery items in the bag turned into what they stand for", converted))
	}
	return converted, nil
}
