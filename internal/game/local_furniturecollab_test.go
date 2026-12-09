//go:build !core

package game

import (
	"testing"
	"time"
)

// TestLocal_FurnitureOfCollaboration: with table_overrides.json (time
// "always" and collaboration_furniture_time empty) the collaboration
// furniture is sold, like the rest (before, the collaboration date no longer
// equaled time and Furniture:inTime / price refused them: "Unable to
// purchase this decoration at this time", 765 Production).
func TestLocal_FurnitureOfCollaboration(t *testing.T) {
	goods, ok := furnitureShop[236]
	if !ok {
		t.Skip("no row 236 of furniture_shop_template")
	}
	if _, ok := goods.price(ResourceGem, time.Now()); !ok && goods.GemPrice > 0 {
		t.Errorf("collaboration furniture 236 is not sold: collaboration %s, time %s", goods.CollaborationTime, goods.RawTime)
	}
	if _, ok := goods.price(ResourceDormMoney, time.Now()); !ok && goods.DormIconPrice > 0 {
		t.Errorf("collaboration furniture 236 is not sold with dorm coins")
	}
}
