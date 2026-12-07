package game

// Event PT and currency from the event's maps (local, 2026-11-29).
//
// An event's PT (the PT page's target, often also its shop's currency: r04's
// Snowrealm shop costs resource 638, the PT of its page 50463) comes from
// its maps' battles, a drop the official server adds: no table holds how
// much (the expeditions' award_display never lists it). Two pieces:
//
//   - which PT a chapter gives, read as the client does
//     (Activity:GetConfigClientPTDrop, LevelScene:IsActShopActive): the
//     map's expedition_data_by_map on_activity, its config_client PT_ACT
//     (a PT activity: its activity_event_pt pt), PTID or ptId (a resource).
//     An event whose map activity names none (r04's Heart-Linking Harmony,
//     5301) takes the PT of an open PT page (74/174, a resource PT) of the
//     same event: the nearest activity id within eventPTNearby;
//   - how much: data/EN/server/event_pt.json,
//
//	{"enabled": true, "base": 20, "boss_multiplier": 3, "multiplier": 3}
//
//     a won battle in a chapter of an open event gives base x its tier (its
//     place among the chapters giving that PT, A1 first, EX last) x
//     multiplier, the boss boss_multiplier times that.
//
// Also the official per-enemy drops (expedition_activity_template, the
// client's table): the enemy's event PT and second currencies (r04's SP
// boss gives Bunbun UR Vouchers), scaled by table_multiplier; the larger
// amount wins when the formula gives the same resource.
//
// And the page's count (H4/E5): a resource PT's page shows data1, which
// nothing raised. Now every grant of a resource that is an open PT page's
// (battles, missions, mail) adds to that page's data1, and the page is
// pushed (SC_11201) so the client shows it at once.

import (
	"encoding/json"
	"slices"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// eventPTNearby is how far an event's PT page's id may be from its map
// activity's to be taken as its (the ids of one event are consecutive)
const eventPTNearby = 30

// eventMapActivities are the maps' on_activity (expedition_data_by_map).
var eventMapActivities = sync.OnceValue(func() map[uint32]uint32 {
	rows, err := gamedata.Table[struct {
		OnActivity uint32 `json:"on_activity"`
	}]("expedition_data_by_map")
	maps := map[uint32]uint32{}
	if err != nil {
		return maps
	}
	for id, row := range rows {
		if row.OnActivity != 0 {
			maps[id] = row.OnActivity
		}
	}
	return maps
})

// activityClients are activity_template's config_client by id (activityConfig
// doesn't keep it).
var activityClients = sync.OnceValue(func() map[uint32]json.RawMessage {
	rows, err := gamedata.Table[struct {
		ConfigClient json.RawMessage `json:"config_client"`
	}]("activity_template")
	clients := map[uint32]json.RawMessage{}
	if err != nil {
		return clients
	}
	for id, row := range rows {
		clients[id] = row.ConfigClient
	}
	return clients
})

// eventPTBattleDrops is a won battle's event PT: the official per-enemy
// drops of the expedition beaten (eventPTTableDrops). The local layer adds
// its PT per map and can scale the drops.
func eventPTBattleDrops(template *chapterTemplate, expedition uint32, boss bool, now time.Time) []*protobuf.DROPINFO {
	return battleEventPTExt(template, expedition, boss, now, eventPTTableDrops(expedition, 1, now)) // motor: an extension point (motor_ext.go)
}

// eventPTTables are the official per-enemy drops by expedition
// (expedition_activity_template pt_drop_display, the client's table: what the
// pre-combat screen lists while the row's activity runs). Rows hold
// {activity, resource, count} (old events) or {activity, drop type, id,
// count}.
var eventPTTables = sync.OnceValue(func() map[uint32][][]uint32 {
	rows, err := gamedata.Table[struct {
		PTDropDisplay json.RawMessage `json:"pt_drop_display"`
	}]("expedition_activity_template")
	tables := map[uint32][][]uint32{}
	if err != nil {
		return tables
	}
	for id, row := range rows {
		var entries [][]uint32
		if json.Unmarshal(row.PTDropDisplay, &entries) != nil {
			continue
		}
		for _, entry := range entries {
			if len(entry) == 3 || len(entry) == 4 {
				tables[id] = append(tables[id], entry)
			}
		}
	}
	// the rotations' events the client has no entries for (wiki
	// EN/JP/CN, medio, each event's source in the file), by activity:
	// the client's entry for that activity wins. By expedition was too coarse:
	// the 2024 fireworks rows the client pruned ([[5185,
	// 391]] on 63 campaign bosses) share those expeditions with Shinano's trust
	// [51021, 707, n], so they never paid.
	for id, entries := range eventPTDropsWithoutClient() {
		client := tables[id]
		for _, entry := range entries {
			if !slices.ContainsFunc(client, func(e []uint32) bool { return e[0] == entry[0] }) {
				tables[id] = append(tables[id], entry)
			}
		}
	}
	return tables
})

// eventPTDropsFile holds the boss PT of the rotations' events whose
// expeditions have no pt_drop_display in the client 9.3.397, in that
// column's format; the client's table wins where it has a row.
const eventPTDropsFile = "event_pt_drops.json"

// eventPTDropsWithoutClient reads server/event_pt_drops.json (engine data,
// no switch), by expedition.
func eventPTDropsWithoutClient() map[uint32][][]uint32 {
	drops := map[uint32][][]uint32{}
	raw, err := gamedata.ServerFile(eventPTDropsFile)
	if err != nil || raw == nil {
		if err != nil {
			logger.WithFields("EventPT").Warn(eventPTDropsFile + ": " + err.Error())
		}
		return drops
	}
	var file struct {
		Events []struct {
			Drops map[uint32][][]uint32 `json:"drops"`
		} `json:"events"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		logger.WithFields("EventPT").Warn(eventPTDropsFile + ": " + err.Error())
		return drops
	}
	for _, event := range file.Events {
		for id, entries := range event.Drops {
			for _, entry := range entries {
				if len(entry) == 3 || len(entry) == 4 {
					drops[id] = append(drops[id], entry)
				}
			}
		}
	}
	return drops
}

// eventPTTableDrops are an expedition's official per-enemy drops whose
// activity is open, each count times scale (r04's Sea of Stars SP boss:
// 15 Bunbun UR Vouchers, 800 Data Fragments, 18 PT of its story page).
func eventPTTableDrops(expedition uint32, scale float64, now time.Time) []*protobuf.DROPINFO {
	if scale <= 0 {
		return nil
	}
	var drops []*protobuf.DROPINFO
	for _, entry := range eventPTTables()[expedition] {
		if drop := eventPTEntryDrop(entry, scale, now); drop != nil {
			drops = append(drops, drop)
		}
	}
	return drops
}

// eventPTEntryDrop is one pt_drop_display entry's drop, count times scale,
// or nil while its activity is closed.
func eventPTEntryDrop(entry []uint32, scale float64, now time.Time) *protobuf.DROPINFO {
	if _, open := openActivity(entry[0], now); !open {
		return nil
	}
	kind, id, count := uint32(dropTypeResource), entry[1], entry[2]
	if len(entry) == 4 {
		kind, id, count = entry[1], entry[2], entry[3]
	}
	if amount := uint32(float64(count)*scale + 0.5); amount > 0 {
		return dropInfo(kind, id, amount)
	}
	return nil
}

var errFrameClaimed error = refusal{"avatar frame claimed already", resultFailed}

// resourcePlaceholders are the items that only stand for a player_resource
// (its itemid, in item_virtual_data_statistics, not a bag item): an event's
// missions give their PT as one (Heart-Linking's [2, 59571, 300] is
// resource 407), which the bag can't hold and the PT page and shop never
// saw. Local (2026-11-29): configDrops gives them as their resource.
var resourcePlaceholders = sync.OnceValue(func() map[uint32]uint32 {
	resources, err := gamedata.Table[struct {
		ItemID uint32 `json:"itemid"`
	}]("player_resource")
	placeholders := map[uint32]uint32{}
	if err != nil {
		return placeholders
	}
	items, err := gamedata.Table[struct{}]("item_data_statistics")
	if err != nil {
		return placeholders
	}
	for id, row := range resources {
		if row.ItemID == 0 {
			continue
		}
		if _, real := items[row.ItemID]; real {
			continue
		}
		if current, ok := placeholders[row.ItemID]; !ok || id < current {
			placeholders[row.ItemID] = id
		}
	}
	return placeholders
})

// PT pages that count battles (local, 2026-11-30):
// activity_event_pt rows with no resource (pt 0) whose
// data1 the server counts: type 4 the battles won ("Endless Drama in the
// Sleepless City" 50477, "Sortie and secure victory", 10 to 150), type 3 the
// enemies sunk (100 to 1500). Nothing counted them: the page stayed at 0.
const (
	ptCountEnemies = 3
	ptCountWins    = 4
)

