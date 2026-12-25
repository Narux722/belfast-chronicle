//go:build !core

package game

// Every event's maps at once (local, 2026-11-30):
// with event_rotation.json "all_map_events": true the
// server lists every type 12 activity of the rotation (no "$ maps" choice,
// filterMapEvents) and the client finds each event's maps from its own page:
//
//   - each map activity's config_client.fightLinkActID is its event's map
//     activity (the one its chapters' maps name as on_activity): the main
//     pages' fight button (PreviewTemplatePage) then asks for those maps
//     (SKIP_ACTIVITY_MAP) instead of the last event's (BATTLE_OPERA);
//   - the main event's map activities get config_client.order 0: Campaign's
//     event entrance (ActivityProxy.getEnterReadyActivity, sorted by order,
//     default 1) and the buttons without an event (ChapterProxy
//     getMapsByActivities) lead to it;
//   - the ones from before that entrance (2018 to 2020) get its picture, which every
//     later row has (config_client.entrance_bg): without one the client counts none
//     as an event to enter, and the entrance said "No active event";
//   - the ones whose row doesn't name the event's points get them
//     (config_client.PTID): the client shows by it the points earned, the button of
//     the shop that takes them and the icon of the day's bonus, which until 2023 it
//     showed on every event's map [client of 2021: view/battle/levelscene.lua, ptTotal,
//     actExchangeShopBtn].
//
// A modified client does the rest (the Heart-Linking PT page's
// button, getLastMapForActivity keeping to the event asked for).
//
// The main event: the one with a UR (a limited
// construction with a UR exchange, ship_data_create_exchange); among several,
// the newest (official_start); none, the newest. A rotation entry's
// "main_event" (its name) picks another.

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// allMapEvents is event_rotation.json's "all_map_events".
func allMapEvents() bool {
	_, raw, ok, err := gamedata.ReadRotation()
	if err != nil || !ok {
		return false
	}
	var on bool
	return json.Unmarshal(raw["all_map_events"], &on) == nil && on
}

// urExchanges are the activities with a UR construction exchange
// (ship_data_create_exchange keyed by the construction's activity id).
var urExchanges = sync.OnceValue(func() map[uint32]bool {
	rows, err := gamedata.Table[struct {
		ShipIDs []uint32 `json:"exchange_ship_id"`
	}]("ship_data_create_exchange")
	out := map[uint32]bool{}
	if err != nil {
		return out
	}
	for id, row := range rows {
		for _, ship := range row.ShipIDs {
			if ownableShips[ship].Rarity >= shipRarityUR {
				out[id] = true
			}
		}
	}
	return out
})

// rotationMainEvent is the main event's name of the active rotation, "" for
// none.
func rotationMainEvent() string {
	config, raw, ok, err := gamedata.ReadRotation()
	if err != nil || !ok || config.Active == "" {
		return ""
	}
	rotation, found := config.Find(config.Active)
	if !found {
		return ""
	}
	// an explicit choice in the rotation's entry
	var entries []map[string]json.RawMessage
	if json.Unmarshal(raw["rotations"], &entries) == nil {
		for _, entry := range entries {
			var id, main string
			_ = json.Unmarshal(entry["id"], &id)
			if id == rotation.ID && json.Unmarshal(entry["main_event"], &main) == nil && main != "" {
				return main
			}
		}
	}
	_, mapped := rotationMapEvents()
	withMaps := map[string]bool{}
	for _, event := range mapped {
		withMaps[event.name] = true
	}
	var best gamedata.RotationEvent
	bestUR := false
	for _, event := range rotation.Events {
		if !withMaps[event.Name] {
			continue
		}
		ur := slices.ContainsFunc(event.Activities, func(id uint32) bool { return urExchanges()[id] })
		newer := event.OfficialStart > best.OfficialStart
		if best.Name == "" || (ur && !bestUR) || (ur == bestUR && newer) {
			best, bestUR = event, ur
		}
	}
	return best.Name
}

// clientMapEvents sets the map activities' fightLinkActID, the main event's
// order and every rotation activity's local_event.
func clientMapEvents(set func(table, key, field string, value any), now time.Time) {
	if !allMapEvents() {
		return
	}
	_, events := rotationMapEvents()
	main := rotationMainEvent()
	pictured := eventEntrances()
	links := map[string]uint32{}
	defer func() { clientEventLinks(set, links) }()
	for _, event := range events {
		link := uint32(0)
		for _, id := range event.maps {
			if chapters := gamedata.IDs(activityConfigs[id].ConfigData); len(chapters) > 0 {
				if template := chapterTemplates[chapters[0]]; template != nil && eventMapActivities()[template.mapID] == id {
					link = id
					break
				}
			}
		}
		if link == 0 && len(event.maps) > 0 {
			link = event.maps[0]
		}
		links[event.name] = link
		points := eventMapPoints(event.activities)
		for _, id := range event.maps {
			key := strconv.FormatUint(uint64(id), 10)
			set("activity_template", key, "config_client.fightLinkActID", link)
			if !pictured[id] {
				set("activity_template", key, "config_client.entrance_bg", eventEntrancePicture)
			}
			if points != 0 && !namesPoints(id) {
				set("activity_template", key, "config_client.PTID", points)
			}
			if event.name == main {
				set("activity_template", key, "config_client.order", 0)
			}
		}
	}
}

// eventMapPoints is the PT of an event's maps, a resource: the one its ranking counts,
// which is where the client looks for it (ActivityProxy.GetPTActivityByRes); among
// several, one its shop takes or its points page counts. 0 without one.
func eventMapPoints(activities []uint32) uint32 {
	pts := eventLinkPTs()
	charged, counted := map[uint32]bool{}, map[uint32]bool{}
	for _, id := range activities {
		for _, pt := range pts.shops[id] {
			charged[pt] = true
		}
		counted[pts.pages[id]] = true
	}
	best, value := uint32(0), 0
	for _, id := range activities {
		config := activityConfigs[id]
		if config.Type != activityTypePtRank || config.ConfigID == 0 {
			continue
		}
		var data []uint32 // {drop type, …}, or a number when it is a resource
		if json.Unmarshal(config.ConfigData, &data) == nil && len(data) > 0 && data[0] != dropTypeResource {
			continue
		}
		rank := 1
		if counted[config.ConfigID] {
			rank += 1
		}
		if charged[config.ConfigID] {
			rank += 2
		}
		if rank > value {
			best, value = config.ConfigID, rank
		}
	}
	return best
}

// namesPoints tells a map activity whose row names its points.
func namesPoints(id uint32) bool {
	var client map[string]json.RawMessage
	_ = json.Unmarshal(activityClients()[id], &client) // "" in the ones with nothing to say
	for _, key := range []string{"PT_ACT", "PTID", "ptId"} {
		var point uint32
		if json.Unmarshal(client[key], &point) == nil && point != 0 {
			return true
		}
	}
	return false
}

// eventEntrancePicture is the picture of Campaign's event entrance in the rows that
// have one, the same for all but the encores.
const eventEntrancePicture = "activitybanner/temp10"

// eventEntrances are the activities whose row has the entrance's picture.
func eventEntrances() map[uint32]bool {
	rows, err := gamedata.Table[struct {
		Client json.RawMessage `json:"config_client"` // "" in the ones with nothing to say
	}]("activity_template")
	if err != nil {
		return nil
	}
	entrances := map[uint32]bool{}
	for id, row := range rows {
		var client struct {
			Picture string `json:"entrance_bg"`
		}
		if json.Unmarshal(row.Client, &client) == nil && client.Picture != "" {
			entrances[id] = true
		}
	}
	return entrances
}

// clientEventLinks gives every activity of the active rotation's events
// activity_template.local_event = {map: its event's map activity (0 without
// maps), shop: its event's shop (0 without one), build: its event's limited
// construction (0 without one)}:
// with several events open at once, the client's buttons
// that go "to the event's maps" or "to the event shop" without naming one
// (BATTLE_OPERA, the plazas, a task's ACTIVITY_MAP, an "Exchange" opening the
// first event shop tab) took the main event's maps and the first shop. The
// modified client makes them read this for the event of the page,
// plaza or task the player is on (LOCAL_EVENT_HINT). An event's shop is the
// type 14 shop paid with one of its PT pages' PT, else its only shop. Its
// construction is the one of the lowest pool, the client's own pick among
// several (BuildShipPoolsPage).
//
// That shop, when its tab has no title of its own (config_client.shop_title),
// also gets its event's name, activity_template.local_shop_title: with several
// events open the shop's tabs all read "Event".
func clientEventLinks(set func(table, key, field string, value any), links map[string]uint32) {
	config, _, ok, err := gamedata.ReadRotation()
	if err != nil || !ok || config.Active == "" {
		return
	}
	rotation, found := config.Find(config.Active)
	if !found {
		return
	}
	pts := eventLinkPTs()
	for _, event := range rotation.Events {
		var shops []uint32
		paid := map[uint32]bool{}
		for _, id := range event.Activities {
			if activityConfigs[id].Type == activityTypeEventShop {
				shops = append(shops, id)
			}
			if pt := pts.pages[id]; pt != 0 {
				paid[pt] = true
			}
		}
		shop := uint32(0)
		for _, id := range shops {
			if slices.ContainsFunc(pts.shops[id], func(pt uint32) bool { return paid[pt] }) {
				shop = id
				break
			}
		}
		if shop == 0 && len(shops) == 1 {
			shop = shops[0]
		}
		if title := eventShopTitle(event.Name); title != "" && shop != 0 && !eventLinkPTs().titled[shop] {
			set("activity_template", strconv.FormatUint(uint64(shop), 10), "local_shop_title", title)
		}
		value := map[string]uint32{"map": links[event.Name], "shop": shop, "build": eventConstruction(event.Activities), "lottery": eventLottery(event.Activities)}
		for _, id := range event.Activities {
			if _, known := activityConfigs[id]; known {
				set("activity_template", strconv.FormatUint(uint64(id), 10), "local_event", value)
			}
		}
	}
}

// eventLottery is the draw among an event's activities, 0 without one: what the
// events of 2018 and 2019 had in place of a shop.
func eventLottery(activities []uint32) uint32 {
	for _, id := range activities {
		if activityConfigs[id].Type == activityTypeLottery {
			return id
		}
	}
	return 0
}

// eventConstruction is the limited construction among an event's activities, 0
// without one.
func eventConstruction(activities []uint32) uint32 {
	build := uint32(0)
	for _, id := range activities {
		config, known := activityConfigs[id]
		if known && config.Type == activityTypeBuildShip && (build == 0 || config.ConfigID < activityConfigs[build].ConfigID) {
			build = id
		}
	}
	return build
}

// eventShopTitle is an event's name as a shop's tab title: empty for the
// rotation's groups without a name of their own, which only say what they hold.
func eventShopTitle(name string) string {
	for _, prefix := range []string{"Activities: ", "Rows of ", "Skins/tasks: ", "Systems open today", "Unnamed activities"} {
		if strings.HasPrefix(name, prefix) {
			return ""
		}
	}
	return name
}

// eventLinkPTs are the PT item of each PT page (activity_event_pt pt, by
// activity) and what each event shop charges: its config_client.pt_id and its
// goods' resource_type (activity_shop_template, as the client's
// GetShopActivityByRes finds a page's shop). The War Archives reruns' shops
// (1000002 to 1000122) have no pt_id: by it alone, r15's A Rose on the High
// Tower (1000082 and the villa's 5967) got no shop.
var eventLinkPTs = sync.OnceValue(func() (out struct {
	pages map[uint32]uint32
	shops map[uint32][]uint32
	// the shops whose tab has a title in the client's table
	titled map[uint32]bool
}) {
	out.pages, out.shops, out.titled = map[uint32]uint32{}, map[uint32][]uint32{}, map[uint32]bool{}
	if rows, err := gamedata.Table[struct {
		PT uint32 `json:"pt"`
	}]("activity_event_pt"); err == nil {
		for id, row := range rows {
			out.pages[id] = row.PT
		}
	}
	if rows, err := gamedata.Table[struct {
		Type         uint32          `json:"type"`
		ConfigClient json.RawMessage `json:"config_client"`
	}]("activity_template"); err == nil {
		for id, row := range rows {
			var client struct {
				PT    uint32 `json:"pt_id"`
				Title string `json:"shop_title"`
			}
			if row.Type == activityTypeEventShop && json.Unmarshal(row.ConfigClient, &client) == nil {
				if client.PT != 0 {
					out.shops[id] = append(out.shops[id], client.PT)
				}
				out.titled[id] = client.Title != ""
			}
		}
	}
	if rows, err := gamedata.Table[struct {
		Activity     uint32 `json:"activity"`
		ResourceType uint32 `json:"resource_type"`
	}]("activity_shop_template"); err == nil {
		for _, row := range rows {
			if row.Activity != 0 && row.ResourceType != 0 && !slices.Contains(out.shops[row.Activity], row.ResourceType) {
				out.shops[row.Activity] = append(out.shops[row.Activity], row.ResourceType)
			}
		}
	}
	return out
})
