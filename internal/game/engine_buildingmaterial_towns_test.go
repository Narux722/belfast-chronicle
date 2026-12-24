package game

import (
	"testing"
	"time"
)

// TestEngine_BuildingMaterial_EachTownItsOwn: with two towns open at once a material goes
// to the one it is of (link_id), and at the next login the ones the other got before.
func TestEngine_BuildingMaterial_EachTownItsOwn(t *testing.T) {
	towns := map[uint32]uint32{30412: 59164, 30707: 59177}
	for page, item := range towns {
		openTestActivity(t, page, activityTypeBuildingBuff)
		if buildingMaterials()[item] != page {
			t.Fatalf("the material %d is of %d, want %d", item, buildingMaterials()[item], page)
		}
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	check := func(when string, want uint32) {
		t.Helper()
		lists, err := activityKeyValues(t.Context(), game.DB.Queries, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		for page := range towns {
			for _, entry := range lists[page][virtualBagList] {
				if entry.GetValue() != 0 && (entry.GetKey() != towns[page] || entry.GetValue() != want) {
					t.Errorf("%s: %d has %d of %d, want %d of %d", when, page, entry.GetValue(), entry.GetKey(), want, towns[page])
				}
			}
			if len(lists[page][virtualBagList]) == 0 {
				t.Errorf("%s: %d has none", when, page)
			}
		}
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops(configDrops([][]uint32{{dropTypeVItem, 59164, 5}, {dropTypeVItem, 59177, 5}}))
	})
	check("paid", 5)
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.addActivityItem(30412, 59177, 7) })
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.addActivityItem(30707, 59164, 7) })
	for range 2 {
		inTx(t, game, c.ID, func(tx *Tx) error { return tx.settleTownMaterials(time.Now()) })
		check("after the login", 12)
	}
}
