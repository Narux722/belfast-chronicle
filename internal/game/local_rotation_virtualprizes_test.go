//go:build !core

package game

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// TestLocal_Rotation_VirtualPrizesCount: in every rotation, each virtual item
// (type 8) that a mission, a points page, a login page or a shop gives reaches
// something the rotation opens, by the client's own rule for its kind
// (model/vo/drop.lua, AddItemCase [DROP_TYPE_VITEM]). A rotation joins parts of
// several runs of an event, and one may pay what only another takes.
func TestLocal_Rotation_VirtualPrizesCount(t *testing.T) {
	type virtualItem struct {
		Name  string          `json:"name"`
		Kind  uint32          `json:"virtual_type"`
		Link  uint32          `json:"link_id"`
		Album json.RawMessage `json:"album_config"`
	}
	items, err := gamedata.Table[virtualItem]("item_virtual_data_statistics")
	if err != nil {
		t.Fatal(err)
	}
	points, err := gamedata.Table[struct {
		Currency uint32          `json:"pt"`
		Drops    json.RawMessage `json:"drop_client"`
	}]("activity_event_pt")
	if err != nil {
		t.Fatal(err)
	}
	logins, err := gamedata.Table[struct {
		Drops json.RawMessage `json:"front_drops"`
	}]("activity_7_day_sign")
	if err != nil {
		t.Fatal(err)
	}
	goods, err := gamedata.Table[struct {
		Type     uint32 `json:"commodity_type"`
		ID       uint32 `json:"commodity_id"`
		Currency uint32 `json:"resource_type"`
		Category uint32 `json:"resource_category"`
	}]("activity_shop_template")
	if err != nil {
		t.Fatal(err)
	}
	// the kinds that go to an activity of a type, whichever it is
	byType := map[uint32][]uint32{
		2: {activityTypeVote}, 4: {activityTypeColoring}, 9: {activityTypeMonopoly}, 11: {activityTypeRedPackets}, 12: {activityTypeBuildingBuff},
		25: {activityTypeFirework}, 26: {activityTypeCruise}, 27: {activityTypeFrontierTown}, 28: {activityTypeFrontierTown}, 102: {activityTypeCityRebuild},
	}
	// the ones that go to the activity the item names
	linked := []uint32{13, 15, 17, 21, 22, 24, 30, 101, 103}
	// and the ones with nothing to open: the world boss, the Handover...
	free := []uint32{7, 14, 20, 23, 31, 32, 33, 34, 104}
	// the ticket banners of four runs the rotations of before 2022-07 leave out
	leftOut := []uint32{4457, 4571, 4631, 4723}
	list := func(raw json.RawMessage) (drops [][]uint32) {
		_ = json.Unmarshal(raw, &drops)
		return drops
	}
	for _, rotation := range rotationIDs(t) {
		t.Run(rotation, func(t *testing.T) {
			openRotation(t, rotation)
			opened := map[uint32]bool{}
			types := map[uint32]bool{}
			taken := map[uint32]bool{} // the resources a shop or a page takes
			type prize struct {
				page, from uint32
				drop       []uint32
			}
			var prizes []prize
			for _, config := range openActivities(time.Now()) {
				opened[config.ID], types[config.Type] = true, true
				add := func(from uint32, drops [][]uint32) {
					for _, drop := range drops {
						if len(drop) >= 3 && drop[0] == dropTypeVItem {
							prizes = append(prizes, prize{config.ID, from, drop})
						}
					}
				}
				switch config.Type {
				case activityTypeEventShop:
					for _, id := range gamedata.IDs(config.ConfigData) {
						row, ok := goods[id]
						if ok {
							add(id, [][]uint32{{row.Type, row.ID, 1}})
						}
						if ok && row.Category == dropTypeResource {
							taken[row.Currency] = true
						}
					}
					continue
				case activityTypePTBuff, activityTypePTBuffMark2:
					add(config.ConfigID, list(points[config.ConfigID].Drops))
					taken[points[config.ConfigID].Currency] = true
				case activityType7DaysLogin:
					add(config.ConfigID, list(logins[config.ConfigID].Drops))
				}
				for _, id := range gamedata.IDs(config.ConfigData) {
					if task, ok := taskConfigs[id]; ok {
						add(id, task.awards)
					}
				}
			}
			for _, one := range prizes {
				id := one.drop[1]
				item := items[id]
				var album []uint32
				_ = json.Unmarshal(item.Album, &album)
				kind, resource := placeholderDrop(dropTypeVItem, id)
				ok := false
				switch {
				case mysteryPlaceholder(id), id == vitemRandomManjuu, len(album) > 0, slices.Contains(free, item.Kind):
					ok = true
				case kind == dropTypeResource:
					ok = taken[resource]
				case kind != dropTypeVItem:
					ok = true
				case item.Kind >= 99 && item.Kind <= 100: // the client does nothing with them: keepsakes, and the castle's die the server tells
					ok = item.Link == 0 || opened[item.Link]
				case slices.Contains(linked, item.Kind), item.Kind == 1 && item.Link != 0:
					ok = opened[item.Link]
				case item.Kind == 0: // a bag's
					ok = types[activityTypeVirtualBag] || types[activityTypeHolidayVilla] || types[activityTypeCityRebuild]
				default:
					ok = slices.ContainsFunc(byType[item.Kind], func(kind uint32) bool { return types[kind] })
				}
				if !ok && !slices.Contains(leftOut, item.Link) {
					t.Errorf("%d gives %d (%s) with %d, kind %d and link %d: nothing the rotation opens takes it", one.page, id, item.Name, one.from, item.Kind, item.Link)
				}
			}
			t.Logf("%d virtual prizes in %d activities", len(prizes), len(opened))
		})
	}
}
