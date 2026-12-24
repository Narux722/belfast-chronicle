package game

// A retrofit item given again. The events that gave one and ran again give a
// keepsake to whoever has it already ("Commanders who already own the retrofit
// item or Eldridge (Retrofit) will instead receive a commemorative item", EN
// notice of 2025-08-28, Voltage Rising; "Day 7 Redux", EN wiki, Rhythm in Depot).
// The item is of no use twice: the retrofit takes one, and the depot holds one
// (item_data_statistics max_num 1).
//
// Having it is having the item, or a ship with the retrofit that takes it
// (transform_data_template use_item).

import (
	"slices"
	"sync"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// retrofitKeepsakes are the keepsakes, by the retrofit item.
var retrofitKeepsakes = map[uint32]uint32{
	59853: 59857, // Wattage Amplifier - Display Version, of Eldridge's
	59856: 59859, // Urgent To-Dos (Commemorative), of Essex's
}

// keepsakeTransforms are the retrofits that take each of those items.
var keepsakeTransforms = sync.OnceValue(func() map[uint32][]uint32 {
	uses := map[uint32][]uint32{}
	for id, config := range transforms {
		for _, level := range config.UseItem {
			for _, cost := range level {
				if len(cost) == 2 && retrofitKeepsakes[cost[0]] != 0 {
					uses[cost[0]] = append(uses[cost[0]], id)
				}
			}
		}
	}
	return uses
})

// keepsakeInstead makes a retrofit item the commander has already its keepsake.
func (tx *Tx) keepsakeInstead(entry *protobuf.DROPINFO) error {
	keepsake := retrofitKeepsakes[entry.GetId()]
	if entry.GetType() != dropTypeItem || keepsake == 0 {
		return nil
	}
	items, err := tx.ListItems(tx.ctx, tx.commanderID)
	if err != nil {
		return err
	}
	done, err := tx.ListShipTransformsByCommander(tx.ctx, tx.commanderID)
	if err != nil {
		return err
	}
	held := slices.ContainsFunc(items, func(row db.ListItemsRow) bool { return row.ItemID == entry.GetId() })
	if held || slices.ContainsFunc(done, func(row db.ShipTransform) bool {
		return row.Level > 0 && slices.Contains(keepsakeTransforms()[entry.GetId()], row.TransformID)
	}) {
		entry.Id = proto.Uint32(keepsake)
	}
	return nil
}
