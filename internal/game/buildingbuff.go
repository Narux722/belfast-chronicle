package game

// The event's buildings (activity type 67, BUILDING_BUFF), like
// 30412's four buildings raised with the event's material.
//
// What the client fixes [client: controller/command/activity/
// activityoperationcommand.lua, BUILDING_BUFF; model/vo/activityvos/
// buildingbuffactivity.lua; model/vo/drop.lua AddItemCase virtual_type 12;
// activity_event_building]:
//   - data1KeyValueList[1] is the material each item holds,
//     data1KeyValueList[2] each building's level (1 when absent): the
//     client indexes both lists, so the server always sends them;
//   - the material (virtual_type 12, 59164 for 30412) adds to list 1 of the
//     open building activity (getActivityByType) while it runs;
//   - CS_11202 cmd 1, arg1 a building of config_data: on result 0 the client
//     raises its level by one and takes material[level] (each [8, item, n]
//     from list 1; an activity drop type from its activity's list 1). A
//     building is at most #buff levels.
// The server refuses a building not of the page, one at its top level, or
// without the material. The buffs (benefit_buff_template 13-24) have
// benefit_condition ["activity", 4532, ...], an activity 9.3.397 doesn't
// have, so the client never shows them active (activitybuff.lua); the
// server gives no effect either (as the client).

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	activityTypeBuildingBuff  = 67 // ACTIVITY_TYPE_BUILDING_BUFF
	buildingLevelList         = 2  // data1KeyValueList[2]: building -> level
	vitemTypeBuildingMaterial = 12
)

var (
	errBuildingNotOfPage = refusal{"building not of this page", resultFailed}
	errBuildingTop       = refusal{"building at its top level", resultFailed}
)

// activity_event_building row
type buildingConfig struct {
	Material upgradeCosts `json:"material"`
	Buff     []uint32     `json:"buff"`
}

// upgradeCosts are what each level of a building costs, [kind, item, amount]. The
// Base Camp's row (27) has other numbers there, the upgrades of its four areas each
// of its levels takes ([0, 4, 8, 12]): it isn't upgraded itself, and has none.
type upgradeCosts [][][]uint32

func (costs *upgradeCosts) UnmarshalJSON(raw []byte) error {
	var levels [][][]uint32
	if json.Unmarshal(raw, &levels) == nil {
		*costs = levels
	}
	return nil
}

var buildingConfigs = sync.OnceValue(func() map[uint32]buildingConfig {
	rows, err := gamedata.Table[buildingConfig]("activity_event_building")
	if err != nil {
		return map[uint32]buildingConfig{}
	}
	return rows
})

// buildingMaterials are the virtual_type 12 items, with the page each is of
// (link_id).
var buildingMaterials = sync.OnceValue(func() map[uint32]uint32 {
	items := map[uint32]uint32{}
	rows, err := gamedata.Table[struct {
		VirtualType uint32 `json:"virtual_type"`
		LinkID      uint32 `json:"link_id"`
	}]("item_virtual_data_statistics")
	if err != nil {
		return items
	}
	for id, row := range rows {
		if row.VirtualType == vitemTypeBuildingMaterial {
			items[id] = row.LinkID
		}
	}
	return items
})

func isBuildingMaterial(id uint32) bool {
	_, ok := buildingMaterials()[id]
	return ok
}

// buildingMaterialPage is the page a material goes to: its own if it is open, else
// the one that is, the first by id, as the client looks for it (getActivityByType).
// With two towns open at once each keeps its own materials.
func buildingMaterialPage(id uint32, now time.Time) (activityConfig, bool) {
	return runningOfType(buildingMaterials()[id], activityTypeBuildingBuff, now)
}

// addBuildingMaterial adds a building material to its open building
// activity; with none open it is kept as a virtual item (the client drops it).
func (tx *Tx) addBuildingMaterial(id, count uint32, now time.Time) error {
	if config, open := buildingMaterialPage(id, now); open {
		return tx.addActivityItem(config.ID, id, count)
	}
	return tx.AddVirtualItem(id, count)
}

// materialResources are the building materials that have a resource of their own, by
// resource. DATE A LANE's missions pay the "Fraxinus AL Improvement Data" as one ([1,
// 589, 1]), and its upgrades take the item it shows (65742) from their activity, where
// the client counts it [client: BossRushDALUpgradeView.RES_ID,
// BuildingBuffActivity:GetMaterialCount]: kept as a resource, no upgrade was ever
// affordable.
var materialResources = sync.OnceValue(func() map[uint32]uint32 {
	materials := map[uint32]uint32{}
	rows, err := gamedata.Table[struct {
		ItemID uint32 `json:"itemid"`
	}]("player_resource")
	if err != nil {
		return materials
	}
	for id, row := range rows {
		if isBuildingMaterial(row.ItemID) {
			materials[id] = row.ItemID
		}
	}
	return materials
})

// addMaterialResource adds a building material paid as its resource, and tells the
// client the page that has it: the client only adds the resource.
func (tx *Tx) addMaterialResource(resource, count uint32, now time.Time) error {
	material := materialResources()[resource]
	if err := tx.addBuildingMaterial(material, count, now); err != nil {
		return err
	}
	config, open := buildingMaterialPage(material, now)
	if !open {
		return nil
	}
	state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
	if err != nil {
		return err
	}
	return tx.tellActivity(config, state, now)
}

// settleTownMaterials takes to their page the materials another town that was open at
// the same time got, at login.
func (tx *Tx) settleTownMaterials(now time.Time) error {
	var towns []activityConfig
	for _, config := range openActivities(now) {
		if config.Type == activityTypeBuildingBuff {
			towns = append(towns, config)
		}
	}
	if len(towns) < 2 {
		return nil
	}
	for _, town := range towns {
		held, err := tx.ActivityKeyList(tx.ctx, tx.commanderID, town.ID, virtualBagList)
		if err != nil {
			return err
		}
		for id, count := range held {
			page, open := buildingMaterialPage(id, now)
			if !isBuildingMaterial(id) || !open || page.ID == town.ID || count == 0 {
				continue
			}
			if err := tx.spendActivityItem(town.ID, id, count); err != nil {
				return err
			}
			if err := tx.addActivityItem(page.ID, id, count); err != nil {
				return err
			}
		}
	}
	return nil
}

// settleMaterialResources gives the building page that is open the materials that were
// kept as a resource, at login.
func (tx *Tx) settleMaterialResources(now time.Time) error {
	open := false
	for _, config := range openActivities(now) {
		open = open || config.Type == activityTypeBuildingBuff
	}
	if !open {
		return nil
	}
	held, err := tx.ListResources(tx.ctx, tx.commanderID)
	if err != nil {
		return err
	}
	for _, row := range held {
		if materialResources()[row.ResourceID] == 0 || row.Amount == 0 {
			continue
		}
		if err := tx.SpendResource(row.ResourceID, row.Amount); err != nil {
			return err
		}
		if err := tx.addBuildingMaterial(materialResources()[row.ResourceID], row.Amount, now); err != nil {
			return err
		}
	}
	return nil
}

// buildingBuffOperation is the building page's CS_11202: cmd 1 raises a
// building.
func (game *Game) buildingBuffOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	err := error(errActivityUnhandled)
	if req.GetCmd() == 1 {
		err = game.tx(ctx, client, func(tx *Tx) error {
			return tx.raiseBuilding(config, req.GetArg1())
		})
	}
	if refused(err) {
		return game.refuseActivityOperation(client, req, config, true, err)
	}
	if err != nil {
		return err
	}
	return client.Send(&protobuf.SC_11203{Result: result(nil)})
}

// raiseBuilding raises a building one level, taking its material.
func (tx *Tx) raiseBuilding(config activityConfig, building uint32) error {
	if !containsID(config.ConfigData, building) {
		return errBuildingNotOfPage
	}
	row, ok := buildingConfigs()[building]
	if !ok {
		return errBuildingNotOfPage
	}
	lists, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
	if err != nil {
		return err
	}
	level := uint32(1)
	for _, entry := range lists[config.ID][buildingLevelList] {
		if entry.GetKey() == building && entry.GetValue() > 0 {
			level = entry.GetValue()
		}
	}
	if int(level) >= len(row.Buff) || int(level) > len(row.Material) {
		return errBuildingTop
	}
	for _, cost := range row.Material[level-1] {
		if len(cost) < 3 {
			continue
		}
		owner := config.ID
		if cost[0] > dropTypeUseActivityDrop {
			owner = activityDropTypes[cost[0]].ActivityID
		}
		if err := tx.spendActivityItem(owner, cost[1], cost[2]); err != nil {
			return err
		}
	}
	return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, buildingLevelList, building, level+1)
}

// containsID tells whether a config_data id list holds id.
func containsID(raw []byte, id uint32) bool {
	for _, v := range gamedata.IDs(raw) {
		if v == id {
			return true
		}
	}
	return false
}
