//go:build !core

package game

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// TestLocal_EventShopByItsItemsCoin (layer local_mapeventsall.go): the War
// Archives shops (1000002 to 1000122) have no config_client.pt_id; what they
// charge comes from their items (activity_shop_template), like the client's
// GetShopActivityByRes. With two shops in the group (r09: 1000082 and the
// villa's, 5967), local_event.shop was 0.
func TestLocal_EventShopByItsItemsCoin(t *testing.T) {
	pts := eventLinkPTs()
	for shop, coin := range map[uint32]uint32{1000082: 221011, 1000002: 221001, 5967: 66005, 50330: 607, 5245: 399} {
		if !slices.Contains(pts.shops[shop], coin) {
			t.Errorf("shop %d: charges %v, %d is missing", shop, pts.shops[shop], coin)
		}
	}
	if pts.pages[1000081] != 221011 {
		t.Errorf("page 1000081: PT %d", pts.pages[1000081])
	}
}

// TestLocal_Rotation_EveryPointsPageHasASource: whatever a points page of a
// rotation counts, something open in that rotation gives it: a boss, a
// mission, a shop, its raid boss or the page that feeds it. Six of them stayed
// at 0 with the folder's own configuration.
func TestLocal_Rotation_EveryPointsPageHasASource(t *testing.T) {
	official(t)
	withValue(t, &npcTrustSettings, npcTrustFile{})
	resources, err := gamedata.Table[struct {
		ItemID uint32 `json:"itemid"`
	}]("player_resource")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for _, rotation := range rotationIDs(t) {
		t.Run(rotation, func(t *testing.T) {
			openRotation(t, rotation)
			given := map[[2]uint32]bool{}
			give := func(drops [][]uint32) {
				for _, drop := range drops {
					if len(drop) >= 3 && drop[2] > 0 {
						given[[2]uint32{drop[0], drop[1]}] = true
					}
				}
			}
			for _, template := range chapterTemplates {
				for _, expedition := range template.bosses {
					for _, drop := range slices.Concat(eventPTBattleDrops(template, expedition, true, now), companionTrustDrops(template, expedition, true, companionFleet{}, now)) {
						given[[2]uint32{drop.GetType(), drop.GetId()}] = true
					}
				}
			}
			for expedition := range eventPTTables() {
				for _, drop := range eventPTTableDrops(expedition, 1, now) {
					given[[2]uint32{drop.GetType(), drop.GetId()}] = true
				}
			}
			for _, config := range openActivities(now) {
				for _, task := range checkIDs(config.ConfigData) {
					give(taskConfigs[task].awards)
				}
			}
			for _, goods := range eventPages().goods {
				if _, open := openActivity(goods.Activity, now); open {
					give([][]uint32{{goods.CommodityType, goods.CommodityID, goods.Num}})
				}
			}
			for _, config := range openActivities(now) {
				row, ok := eventPages().pts[config.ConfigID]
				if config.Type != activityTypePTBuff || !ok || row.Type != 1 {
					continue
				}
				if boss := eventPtConfigs[config.ConfigID].LinkID; boss != 0 {
					if _, open := openActivity(boss, now); open {
						continue // the raid boss gives it (activitybosses.go)
					}
				}
				var client struct {
					Feeds uint32 `json:"task_act_id"`
				}
				_ = json.Unmarshal(activityClients()[config.ID], &client)
				if _, open := openActivity(client.Feeds, now); open {
					continue // its page turns one point into the other
				}
				item := resources[row.Pt].ItemID
				if !given[[2]uint32{dropTypeResource, row.Pt}] && !given[[2]uint32{dropTypeItem, item}] && !given[[2]uint32{dropTypeVItem, item}] {
					t.Errorf("page %d counts resource %d (item %d), which nothing open gives", config.ID, row.Pt, item)
				}
			}
		})
	}
}
