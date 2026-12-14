package game

// "Mystery" placeholders in rewards (local). Tasks award virtual items that
// stand for something the official server draws when it gives them: the
// Mystery Gear Parts (54012-54018: one of the parts their display_icon
// lists, dropPools), Mystery Skill Books (54005-54007) and Mystery Tech
// Packs (54032: a Mystery dropPacks entry). Upstream gave them as they are:
// they sat in the bag as items without a use, never opened. Here they are
// resolved (resolveContent, the packs' content code) before they are given
// and shown: configDrops draws those of every reward it lists (the missions,
// the 7-day sign-ins, the level rewards, the minigames...), and the claims
// that add up several prizes of their own call resolveMysteryDrops (the
// points' milestones, the passes, the sign-in calendars, the votes, the
// Ninjutsu Dojo, the boss rushes). Those already in a commander's bag are
// turned into what they stand for at login.
//
// Some prizes pay them as a virtual item (type 8: the Omen pages' [8, 54049,
// 2], the points' milestones, a gear skin box). The client adds one of those
// to the open event bag (ActivityProxy:addVitemById) and, without one, its
// claim fails halfway: no prize shown and the page left as it was. They are
// drawn too, and the ones counted before are turned at login.

import (
	"fmt"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// resolveMysteryDrops is drops with every placeholder drawn, real or virtual.
func resolveMysteryDrops(drops []*protobuf.DROPINFO) []*protobuf.DROPINFO {
	var out []*protobuf.DROPINFO
	for _, drop := range drops {
		kind := drop.GetType()
		if kind == dropTypeVItem && mysteryPlaceholder(drop.GetId()) {
			kind = dropTypeItem
		}
		out = resolveContent(out, kind, drop.GetId(), drop.GetNumber())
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
	virtual, err := tx.AdminListVirtualItems(tx.ctx, tx.commanderID)
	if err != nil {
		return converted, err
	}
	for _, row := range virtual {
		if row.Amount == 0 || !mysteryPlaceholder(row.ItemID) {
			continue
		}
		if _, err := tx.Queries.SpendVirtualItem(tx.ctx, db.SpendVirtualItemParams{CommanderID: tx.commanderID, ItemID: row.ItemID, Count: row.Amount}); err != nil {
			return converted, err
		}
		if err := tx.grantDrops(resolveContent(nil, dropTypeItem, row.ItemID, row.Amount)); err != nil {
			return converted, err
		}
		converted += row.Amount
	}
	if converted > 0 {
		logger.WithFields("MysteryDrops", logger.FieldValue("commander", tx.commanderID)).Info(fmt.Sprintf("%d mystery items in the bag turned into what they stand for", converted))
	}
	return converted, nil
}
