package game

// META ship duplicates (local, 2026-12-01):
// a commander has one ship of each META group. The Sync Point ladder
// (ship_strengthen_meta award_display) lists the ship at several steps; the
// official server keeps the first and the client turns the others into the
// META's crystals as it adds them (Drop.DropTrans: Player.metaShip2Res,
// ship_transform exclusive_item, or common_item once the crystals held are
// enough for every remaining Somatic Activation). Belfast added a new ship
// every time: five Saratoga META, whose upgrades looked lost because the META
// Lab picks the group's ship in hash order (BayProxy:getMetaShipByGroupId).
//
// metaDuplicateDrops is that conversion on the server: the drop that stands
// for the duplicate, nil when the ship isn't a META one the commander has.

import (
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// ship_transform row: what a duplicate of a META group turns into
type metaTransform struct {
	ExclusiveItem [][]uint32 `json:"exclusive_item"`
	CommonItem    [][]uint32 `json:"common_item"`
}

var metaTransforms map[uint32]metaTransform

func loadMetaTransforms() error {
	rows, err := gamedata.Table[metaTransform]("ship_transform")
	if err != nil {
		metaTransforms = nil
		return nil // optional table (client-only data, added locally)
	}
	metaTransforms = rows
	return nil
}

// metaCrystalsLeft is how many of its crystals the commander's META ship of
// group still lacks for its last Somatic Activation, the crystals in the bag
// taken off, never below 0 (MetaCharacter:getSpecialMaterialInfoToMaxStar's
// count minus BagProxy's count of its item1); owned is false when no ship of
// the group is in the dock.
func (tx *Tx) metaCrystalsLeft(group uint32) (left uint32, owned bool, err error) {
	ships, err := tx.ListShipsByCommander(tx.ctx, tx.commanderID)
	if err != nil {
		return 0, false, err
	}
	template := uint32(0)
	for _, ship := range ships {
		if _, meta := metaBreakouts[ship.TemplateID]; meta && ship.TemplateID/10 == group {
			template = ship.TemplateID
			break
		}
	}
	if template == 0 {
		return 0, false, nil
	}
	need, item := uint32(0), metaBreakouts[template].Item1
	for step, guard := metaBreakouts[template], 0; step.BreakoutID != 0 && guard < 20; step, guard = metaBreakouts[step.BreakoutID], guard+1 {
		need += step.Item1Num
	}
	if need == 0 || item == 0 {
		return 0, true, nil
	}
	items, err := tx.ListItems(tx.ctx, tx.commanderID)
	if err != nil {
		return 0, true, err
	}
	for _, row := range items {
		if row.ItemID == item {
			return need - min(need, uint32(row.Count)), true, nil
		}
	}
	return need, true, nil
}

// metaDuplicateDrop is what a META ship drop turns into when the commander
// owns a ship of its group (nil, false otherwise).
func (tx *Tx) metaDuplicateDrop(templateID uint32) (*protobuf.DROPINFO, bool, error) {
	if _, meta := metaBreakouts[templateID]; !meta {
		return nil, false, nil
	}
	group := templateID / 10
	transform, ok := metaTransforms[group]
	if !ok || len(transform.ExclusiveItem) == 0 {
		return nil, false, nil
	}
	ships, err := tx.ListShipsByCommander(tx.ctx, tx.commanderID)
	if err != nil {
		return nil, false, err
	}
	owned := uint32(0)
	for _, ship := range ships {
		if _, meta := metaBreakouts[ship.TemplateID]; meta && ship.TemplateID/10 == group {
			owned = ship.TemplateID
			break
		}
	}
	if owned == 0 {
		return nil, false, nil
	}
	// the crystals the owned ship still needs to reach its last template
	need, item := uint32(0), uint32(0)
	for step, guard := metaBreakouts[owned], 0; step.BreakoutID != 0 && guard < 20; step, guard = metaBreakouts[step.BreakoutID], guard+1 {
		need += step.Item1Num
		item = step.Item1
	}
	entry := transform.ExclusiveItem[0]
	// at its last Somatic Activation the owned ship needs nothing more:
	// 0 <= the crystals held, the common item (Player.metaShip2Res)
	if need == 0 && len(transform.CommonItem) > 0 {
		entry = transform.CommonItem[0]
	} else if item != 0 && len(transform.CommonItem) > 0 {
		items, err := tx.ListItems(tx.ctx, tx.commanderID)
		if err != nil {
			return nil, false, err
		}
		held := uint32(0)
		for _, row := range items {
			if row.ItemID == item {
				held = uint32(row.Count)
			}
		}
		if need <= held {
			entry = transform.CommonItem[0]
		}
	}
	if len(entry) < 3 {
		return nil, false, nil
	}
	return dropInfo(entry[0], entry[1], entry[2]), true, nil
}
