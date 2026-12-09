package game

// Ship oracles.

import (
	"context"
	"sort"
	"strconv"
	"testing"

	"github.com/ggmolly/belfast/internal/db"
)

// TestOracle_Ships_RetireReward: what retiring ships gives, which the client
// adds itself on receiving the 0 (controller/command/ship/destroyshipscommand.lua
// → view/helper/shipcalchelper.lua CalcDestoryRes):
//   - per ship (model/vo/ship.lua calReturnRes), its type's gold
//     (ship_data_by_type.distory_resource_gold_ratio) and its rarity's items
//     (ship_data_by_star[rarity].destory_item), without the retrofits' +1
//     (calReturnRes uses getConfig("rarity"), not getRarity);
//   - the items together; those of virtual type 20 (Specialized Core) cut to
//     gameset.urpt_chapter_max minus what was already collected (here, none).
func TestOracle_Ships_RetireReward(t *testing.T) {
	stats := tableClient(t, "ship_data_statistics")
	byType := tableClient(t, "ship_data_by_type")
	byStar := tableClient(t, "ship_data_by_star")
	virtual := tableClient(t, "item_virtual_data_statistics")
	gameset := tableClient(t, "gameset")
	limitCap := number(t, gameset["urpt_chapter_max"].(map[string]any)["description"], "2")

	// a retirable ship of each rarity, the lowest id
	byRarity := map[int]uint32{}
	for id, template := range ownableShips {
		if template.unretirable {
			continue
		}
		row, ok := stats[strconv.Itoa(int(id))]
		if !ok {
			continue
		}
		r := int(number(t, row, "rarity"))
		if _, ok := byStar[strconv.Itoa(r)]; !ok {
			continue // enemy ships with rarity 18 (900485…): they are not retired
		}
		if current, ok := byRarity[r]; !ok || id < current {
			byRarity[r] = id
		}
	}
	var templates []uint32
	for _, id := range byRarity {
		templates = append(templates, id)
	}
	sort.Slice(templates, func(i, j int) bool { return templates[i] < templates[j] })
	if len(templates) < 4 {
		t.Fatalf("few rarities: %v", byRarity)
	}

	// client
	gold := 0.0
	items := map[float64]float64{} // id of the item left in the bag -> amount
	for _, id := range templates {
		row := stats[strconv.Itoa(int(id))]
		gold += number(t, byType[strconv.Itoa(int(number(t, row, "type")))], "distory_resource_gold_ratio")
		rarity := strconv.Itoa(int(number(t, row, "rarity")))
		star, ok := byStar[rarity].(map[string]any)
		if !ok {
			t.Fatalf("ship_data_by_star without rarity %s", rarity)
		}
		list, _ := star["destory_item"].(map[string]any)
		for _, e := range list {
			drop := e.(map[string]any)
			kind, item, n := drop["1"].(float64), drop["2"].(float64), drop["3"].(float64)
			if kind == dropTypeVItem {
				v := virtual[strconv.Itoa(int(item))].(map[string]any)
				if v["virtual_type"].(float64) == 20 {
					item = v["link_id"].(float64)
				}
			}
			items[item] += n
		}
	}
	if n, ok := items[float64(itemSpecializedCore)]; ok {
		items[float64(itemSpecializedCore)] = min(n, limitCap)
	}

	// motor
	game := newGame(t)
	c := newTestCommander(t, game.DB, date(2026, 12, 1, 12, 0))
	var ids []uint32
	inTx(t, game, c.ID, func(tx *Tx) error {
		for _, id := range templates {
			ship, err := tx.AddShip(id)
			if err != nil {
				return err
			}
			ids = append(ids, ship.GetId())
		}
		return nil
	})
	ctx := context.Background()
	for _, id := range ids { // AddShip locks them (the layer's auto_lock): to retire them
		if err := game.DB.SetShipLocked(ctx, db.SetShipLockedParams{IsLocked: false, ID: id, CommanderID: c.ID}); err != nil {
			t.Fatal(err)
		}
	}
	bag := func() map[float64]float64 {
		rows, err := game.DB.ListItems(ctx, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		m := map[float64]float64{}
		for _, r := range rows {
			m[float64(r.ItemID)] = float64(r.Count)
		}
		return m
	}
	beforeGold, beforeBag := resources(t, game, c.ID)[ResourceGold], bag()
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.retireShips(ids) })
	if got := float64(resources(t, game, c.ID)[ResourceGold] - beforeGold); got != gold {
		t.Errorf("gold %v, the client %v (ships %v)", got, gold, templates)
	}
	after := bag()
	for item, n := range items {
		if got := after[item] - beforeBag[item]; got != n {
			t.Errorf("item %v: %v, the client %v", item, got, n)
		}
	}
}
