package game

// The gear one may own only so many of: equip_data_limit
// caps an equipment group (J-class Crown 3660 and Angel's Feather 91260: 2
// each), counting the depot and what ships wear (CheckEquipLimit, m02.lua:
// EquipmentProxy and BayProxy:GetEquipCountInShips). What a reward brings
// over the cap turns into its restore_id's drop_data_restore resource
// (800 Core Data each), as the mail's warning shows
// (MailReDropWindow.GetRestoreNumByTargetId).

import (
	"sync"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

type equipLimit struct {
	max          uint32
	restoreItem  uint32 // drop_data_restore resource_type: an item
	restoreCount uint32 // its resource_num, a copy
}

// equipLimits are the caps by equipment group; equipGroups the group of
// each equipment (equip_data_template), for the capped groups only.
var equipLimits = sync.OnceValues(func() (map[uint32]equipLimit, map[uint32]uint32) {
	limits, groups := map[uint32]equipLimit{}, map[uint32]uint32{}
	rows, err := gamedata.Table[struct {
		Max       uint32 `json:"max"`
		RestoreID uint32 `json:"restore_id"`
	}]("equip_data_limit")
	if err != nil {
		return limits, groups
	}
	restores, _ := gamedata.Table[dropRestore]("drop_data_restore")
	for group, row := range rows {
		restore := restores[row.RestoreID]
		limits[group] = equipLimit{max: row.Max, restoreItem: restore.ResourceType, restoreCount: restore.ResourceNum}
	}
	templates, err := gamedata.Table[struct {
		Group uint32 `json:"group"`
	}]("equip_data_template")
	if err == nil {
		for id, row := range templates {
			if _, capped := limits[row.Group]; capped {
				groups[id] = row.Group
			}
		}
	}
	return limits, groups
})

// limitedOneByOne gives the copies of a capped equipment that could fit an
// entry each, for a claim that adds up several: the ones that do are answered
// as the equipment and the others as their restore item.
func limitedOneByOne(drops []*protobuf.DROPINFO) []*protobuf.DROPINFO {
	limits, groups := equipLimits()
	var out []*protobuf.DROPINFO
	for _, drop := range drops {
		group, capped := groups[drop.GetId()]
		if drop.GetType() != dropTypeEquip || !capped {
			out = append(out, drop)
			continue
		}
		alone := min(drop.GetNumber(), limits[group].max)
		for range alone {
			out = append(out, dropInfo(dropTypeEquip, drop.GetId(), 1))
		}
		if rest := drop.GetNumber() - alone; rest > 0 {
			out = append(out, dropInfo(dropTypeEquip, drop.GetId(), rest))
		}
	}
	return out
}

// grantLimitedEquip gives count of a capped equipment up to its group's cap
// and the rest as its restore item; entry, the drop shown, says what came
// (the equipment, or the restore item when none fit). false for an
// equipment without a cap.
func (tx *Tx) grantLimitedEquip(entry *protobuf.DROPINFO, id, count uint32) (bool, error) {
	limits, groups := equipLimits()
	group, capped := groups[id]
	if !capped {
		return false, nil
	}
	limit := limits[group]
	owned := uint32(0)
	depot, err := tx.ListEquipments(tx.ctx, tx.commanderID)
	if err != nil {
		return true, err
	}
	for _, row := range depot {
		if groups[row.EquipID] == group {
			owned += row.Count
		}
	}
	worn, err := tx.ListShipEquipmentsByCommander(tx.ctx, tx.commanderID)
	if err != nil {
		return true, err
	}
	for _, row := range worn {
		if groups[row.EquipID] == group {
			owned++
		}
	}
	keep := min(count, limit.max-min(owned, limit.max))
	if keep > 0 {
		if err := tx.AddEquipment(id, keep); err != nil {
			return true, err
		}
	}
	if over := count - keep; over > 0 && limit.restoreItem != 0 {
		if err := tx.AddItem(limit.restoreItem, over*limit.restoreCount); err != nil {
			return true, err
		}
		if keep == 0 {
			entry.Type, entry.Id, entry.Number = proto.Uint32(dropTypeItem), proto.Uint32(limit.restoreItem), proto.Uint32(over*limit.restoreCount)
		} else {
			entry.Number = proto.Uint32(keep)
		}
	}
	return true, nil
}
