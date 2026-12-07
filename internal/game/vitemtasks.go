package game

// motor: the hand-in of one item of an activity's bag (task sub type 1006,
// VITEM; types 6 and 16), anywhere but the frontier town's ingots
// (frontierGoldTask).

import (
	"context"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
)

// vitemTask is what a sub type 1006 task (VITEM, the hand-in of one item of an
// activity's bag; types 6 and 16) hands in: target_id is the
// activity_drop_type of the bag, target_id_2 the item and target_num how
// many. ryza: the item is an Atelier material (DROP_TYPE_RYZA_DROP, kept as
// AtelierMaterials). [cliente: model/vo/task/activitytask.lua
// isActivitySubmit / getProgress: the activity's getVitemNumber(target_id_2);
// controller/command/task/submitactivetaskcommand.lua updateTaskBagData:
// subVitemNumber(target_id_2, target_num) on the claim]. The frontier town's
// ingots (frontierGoldTask) are worked out apart. Without it the hand-ins of
// the island camp's hot springs (18800-18804) and the Atelier's never counted
// (auditoría estática A, A1).
func vitemTask(config taskConfig) (ryza bool, activityID, item, count uint32, ok bool) {
	if config.SubType != taskSubVitem || (config.Type != 6 && config.Type != 16) {
		return false, 0, 0, 0, false
	}
	kinds, items := gamedata.IDs(config.TargetID), gamedata.IDs(config.TargetID2)
	if len(kinds) == 0 || len(items) == 0 {
		return false, 0, 0, 0, false
	}
	if kinds[0] == dropTypeRyza {
		return true, 0, items[0], config.TargetNum, true
	}
	activityID, ok = activityItemDrop(kinds[0])
	return false, activityID, items[0], config.TargetNum, ok
}

// vitemTaskProgress is a sub type 1006 task's progress: how many of its item
// the bag holds, up to target_num.
func vitemTaskProgress(ctx context.Context, queries *db.Queries, commanderID uint32, config taskConfig) (uint32, bool, error) {
	ryza, activityID, item, count, ok := vitemTask(config)
	if !ok {
		return 0, false, nil
	}
	held := uint32(0)
	if ryza {
		rows, err := queries.ListAtelierItems(ctx, commanderID)
		if err != nil {
			return 0, true, err
		}
		for _, row := range rows {
			if row.ItemID == item {
				held = row.Count
			}
		}
	} else {
		all, err := activityKeyValues(ctx, queries, commanderID)
		if err != nil {
			return 0, true, err
		}
		for _, entry := range all[activityID][virtualBagList] {
			if entry.GetKey() == item {
				held = entry.GetValue()
			}
		}
	}
	return min(held, count), true, nil
}

// spendVitemTask takes a sub type 1006 task's items from its bag at the
// claim; the activity whose bag changed (0 for the Atelier's or none).
func (tx *Tx) spendVitemTask(config taskConfig) (uint32, error) {
	ryza, activityID, item, count, ok := vitemTask(config)
	if !ok || count == 0 {
		return 0, nil
	}
	if ryza {
		n, err := tx.SpendAtelierItem(tx.ctx, db.SpendAtelierItemParams{CommanderID: tx.commanderID, ItemID: item, Count: count})
		if err == nil && n == 0 {
			err = ErrNotEnough
		}
		return 0, err
	}
	return activityID, tx.spendActivityItem(activityID, item, count)
}
