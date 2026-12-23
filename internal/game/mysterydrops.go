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
// turned into what they stand for at login, and so are the ones that aren't
// items of the bag at all (placeholderDrop, eventpt.go), once they are of use.
//
// What is kept and what the answer says must be the same, since the client adds
// what it is told. A prize that is one other thing (a permit, a coin, a color)
// becomes it in grantDrops, on the DROPINFO the answer carries (holdPrize), so
// no claim can forget it. One that is drawn may be several, which only the
// claim's own list can say: the bag tells of any that gets there (strayPrize),
// and the package's tests fail on it.
//
// Some prizes pay them as a virtual item (type 8: the Omen pages' [8, 54049,
// 2], the points' milestones, a gear skin box). The client adds one of those
// to the open event bag (ActivityProxy:addVitemById) and, without one, its
// claim fails halfway: no prize shown and the page left as it was. They are
// drawn too, and the ones counted before are turned at login.

import (
	"fmt"
	"time"

	"google.golang.org/protobuf/proto"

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
	return len(dropPools[id]) > 0 || len(dropSets[id]) > 0 || id == vitemResearchT2Design && len(researchT2Designs) > 0
}

// holdPrize makes a prize paid as an item that isn't one of the bag what it is;
// one that waits for its event stays as it came.
func holdPrize(entry *protobuf.DROPINFO, now time.Time) {
	kind, id := placeholderDrop(entry.GetType(), entry.GetId())
	if kind == entry.GetType() || waitsForItsEvent(kind, id, now) {
		return
	}
	entry.Type, entry.Id = proto.Uint32(kind), proto.Uint32(id)
}

// ofNoUseInTheBag tells whether an id isn't an item of the bag (the client has
// no item_data_statistics row for it): it is another thing, or it is drawn. The
// ones that wait for their event are meant to be there.
func ofNoUseInTheBag(id uint32, now time.Time) bool {
	kind, held := placeholderDrop(dropTypeItem, id)
	return !itemExists(id) && !waitsForItsEvent(kind, held, now)
}

// strayPrize tells of an item that got to the bag where it does nothing: some
// claim gave it without turning it into what it stands for. The next login does,
// if it is one of the known ones.
var strayPrize = func(itemID, count uint32) {
	logger.WithFields("MysteryDrops", logger.FieldValue("item", itemID), logger.FieldValue("count", count)).Warn("kept in the bag, which can't show it: its claim didn't turn it into what it stands for")
}

// waitsForItsEvent tells whether a virtual item is of no use now and will be
// when its event is on again: a permit that expired with it, the extra rolls of
// a closed board and the dice of a closed castle.
func waitsForItsEvent(kind, id uint32, now time.Time) bool {
	if kind != dropTypeVItem {
		return false
	}
	if permit := chapterTicketItems[id]; permit.kind != 0 {
		return chapterTicketExpiry(permit.dropArg, now) < now.Unix()
	}
	if event := diceEvent(id); event != 0 {
		_, open := openActivity(event, now)
		return !open
	}
	return false
}

// diceEvent is the event a virtual item is the rolls of, a board or a castle; 0
// for any other.
func diceEvent(id uint32) uint32 {
	if board := boardDice()[id]; board != 0 {
		return board
	}
	return castleDice()[id]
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
		kind, id := placeholderDrop(dropTypeItem, row.ItemID)
		if row.Count == 0 || kind == dropTypeItem && !mysteryPlaceholder(id) || waitsForItsEvent(kind, id, time.Now()) {
			continue
		}
		drops := resolveContent(nil, kind, id, row.Count)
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
		// a red envelope kept aside goes to the ones that run now
		envelope := redPacketItems()[row.ItemID] != 0
		if envelope {
			_, envelope = runningOfType(redPacketItems()[row.ItemID], activityTypeRedPackets, time.Now())
		}
		// and Sweet Memories, to the delegation that runs, which had nobody chosen
		if delegation := loveLetterExpItems()[row.ItemID]; delegation != 0 {
			_, envelope = openActivity(delegation, time.Now())
		}
		// and the rolls kept while their board or their castle was closed
		if event := diceEvent(row.ItemID); event != 0 {
			_, envelope = openActivity(event, time.Now())
		}
		// a currency that was counted by its face, which nothing reads
		currency := currencyFaces()[row.ItemID]
		if row.Amount == 0 || !envelope && !currency && !mysteryPlaceholder(row.ItemID) {
			continue
		}
		if _, err := tx.Queries.SpendVirtualItem(tx.ctx, db.SpendVirtualItemParams{CommanderID: tx.commanderID, ItemID: row.ItemID, Count: row.Amount}); err != nil {
			return converted, err
		}
		var drops []*protobuf.DROPINFO
		switch {
		case currency:
			kind, id := placeholderDrop(dropTypeVItem, keptCurrencyExt(row.ItemID)) // motor: an extension point (motor_ext.go)
			drops = []*protobuf.DROPINFO{dropInfo(kind, id, row.Amount)}
		case envelope:
			drops = []*protobuf.DROPINFO{dropInfo(dropTypeVItem, row.ItemID, row.Amount)}
		default:
			drops = resolveContent(nil, dropTypeItem, row.ItemID, row.Amount)
		}
		if err := tx.grantDrops(drops); err != nil {
			return converted, err
		}
		converted += row.Amount
	}
	if converted > 0 {
		logger.WithFields("MysteryDrops", logger.FieldValue("commander", tx.commanderID)).Info(fmt.Sprintf("%d mystery items in the bag turned into what they stand for", converted))
	}
	return converted, nil
}
