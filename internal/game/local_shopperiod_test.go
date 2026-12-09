//go:build !core

package game

import "testing"

// TestLocal_Rotation_PurchasesOfPacksNoAreOfSlot: what is bought in the shop
// belongs to the commander, not to the rotation. On leaving a rotation it is
// neither saved apart nor removed, so a bought pack stays bought in another
// rotation and on coming back.
func TestLocal_Rotation_PurchasesOfPacksNoAreOfSlot(t *testing.T) {
	for _, theTable := range rotationSlotTables {
		switch theTable.table {
		case "commander_shop_purchases", "commander_shop_group_purchases":
			t.Errorf("%s is among the tables saved per rotation: a purchase would be lost on changing", theTable.table)
		}
	}
}
