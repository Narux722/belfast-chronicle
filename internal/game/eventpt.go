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
	"sort"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/db"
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

// eventPTOfActivity is the PT resource a map activity's battles give (its
// PT_ACT's PT, its PTID or its ptId), 0 for none. Read from the activity's
// config_client as Activity:GetConfigClientPTDrop does.
func eventPTOfActivity(activity uint32) (resource uint32) {
	var client map[string]json.RawMessage
	if json.Unmarshal(activityClients()[activity], &client) != nil {
		return 0
	}
	read := func(key string) uint32 {
		var v uint32
		if raw, ok := client[key]; ok {
			_ = json.Unmarshal(raw, &v)
		}
		return v
	}
	if act := read("PT_ACT"); act != 0 {
		if pt, ok := activityConfigs[act]; ok {
			if tables := eventPages(); tables != nil {
				if row, ok := tables.pts[pt.ConfigID]; ok && !ptIsItem(row) {
					return row.Pt
				}
			}
		}
		return 0
	}
	if id := read("PTID"); id != 0 {
		return id
	}
	return read("ptId")
}

// eventPTNearbyPage is the resource PT of the open PT page linked to an
// event's map activity (its linkActID), else the nearest one (the events
// whose maps name no PT).
func eventPTNearbyPage(activity uint32, now time.Time) uint32 {
	tables := eventPages()
	if tables == nil {
		return 0
	}
	best, bestDistance := uint32(0), uint32(eventPTNearby+1)
	for _, config := range openActivities(now) {
		if config.Type != activityTypePTBuff && config.Type != activityTypePTBuffMark2 {
			continue
		}
		row, ok := tables.pts[config.ConfigID]
		if !ok || row.Type != 1 || row.Pt == 0 {
			continue
		}
		// a page naming the map activity (config_client linkActID) is its
		var client struct {
			LinkActID uint32 `json:"linkActID"`
		}
		if json.Unmarshal(activityClients()[config.ID], &client) == nil && client.LinkActID == activity {
			return row.Pt
		}
		distance := max(config.ID, activity) - min(config.ID, activity)
		if distance < bestDistance {
			best, bestDistance = row.Pt, distance
		}
	}
	return best
}

// chapterPT is the PT resource a chapter's battles give now and its tier,
// 0 when none (not an event map, or its event closed).
func chapterPT(template *chapterTemplate, now time.Time) (uint32, uint32) {
	if template == nil {
		return 0, 0
	}
	activity, ok := eventMapActivities()[template.mapID]
	if !ok {
		return 0, 0
	}
	if _, open := openActivity(activity, now); !open {
		return 0, 0
	}
	resource := eventPTOfActivity(activity)
	if resource == 0 {
		resource = eventPTNearbyPage(activity, now)
	}
	if resource == 0 {
		return 0, 0
	}
	return resource, chapterPTTier(template.id, resource, now)
}

// chapterPTTier is a chapter's place (1-based) among the chapters of open
// events giving the same PT, by id.
func chapterPTTier(chapterID, resource uint32, now time.Time) uint32 {
	var ids []uint32
	for id, template := range chapterTemplates {
		activity, ok := eventMapActivities()[template.mapID]
		if !ok {
			continue
		}
		if _, open := openActivity(activity, now); !open {
			continue
		}
		pt := eventPTOfActivity(activity)
		if pt == 0 {
			pt = eventPTNearbyPage(activity, now)
		}
		if pt == resource {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	if i := slices.Index(ids, chapterID); i >= 0 {
		return uint32(i + 1)
	}
	return 1
}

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
	// EN/JP/CN, medium, each event's source in the file), by activity:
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

// creditResourcePT adds a resource just granted to the data1 of the open PT
// pages counting it (resource PT, activity_event_pt type 1) and pushes them.
func (tx *Tx) creditResourcePT(resource, amount uint32) error {
	tables := eventPages()
	if tables == nil || amount == 0 {
		return nil
	}
	now := time.Now()
	var keyValues map[uint32]map[uint32][]*protobuf.KEYVALUE_P11
	paged := false // a page counts it: the rankings read its total
	for _, config := range openActivities(now) {
		if config.Type != activityTypePTBuff && config.Type != activityTypePTBuffMark2 {
			continue
		}
		row, ok := tables.pts[config.ConfigID]
		if !ok || row.Type != 1 || row.Pt != resource {
			continue
		}
		paged = true
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		state.Data1 += amount
		if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
			return err
		}
		if keyValues == nil {
			if keyValues, err = activityKeyValues(tx.ctx, tx.Queries, tx.commanderID); err != nil {
				return err
			}
		}
		stop := uint32(0)
		if !config.Time.End.IsZero() {
			stop = uint32(config.Time.End.Unix())
		}
		info := activityInfo(config, state, stop, nil)
		if err := eventPageInfo(tx.ctx, tx.Queries, tx.commanderID, config, state, info, keyValues); err != nil {
			return err
		}
		// after the reply: the client adds the resource's change to the
		// page itself (PlayerResChangeCommand) when it reads the reply's
		// drops; pushed before, that came on top of the server's total and
		// counted twice (Heart-Linking Harmony 5308: 1200 shown, 900 stored)
		tx.pushAfterReply(&protobuf.SC_11201{ActivityInfo: info})
	}
	// the PT rankings of that resource: their data1 is the page's total
	// (ptRankEarned), which the "Collect a total of N PT" missions read
	for _, config := range openActivities(now) {
		if config.Type != activityTypePtRank || config.ConfigID != resource {
			continue
		}
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		// no page counts this PT (Sea of Stars: its ranking counts 607, its
		// page 610): the ranking keeps its own total (local, 2026-11-30)
		if !paged {
			state.Data1 += amount
			if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
				return err
			}
		}
		if keyValues == nil {
			if keyValues, err = activityKeyValues(tx.ctx, tx.Queries, tx.commanderID); err != nil {
				return err
			}
		}
		stop := uint32(0)
		if !config.Time.End.IsZero() {
			stop = uint32(config.Time.End.Unix())
		}
		// data1 the page's total, as in the login's list (localActivityInfo,
		// ptRankEarned): the maps show it as "Total" (LevelScene ptTotal,
		// PTRankActivity:GetTotalPtCount); eventPageInfo doesn't fill this
		// type and the push brought the ranking's own 0
		info := activityInfo(config, state, stop, nil)
		if err := localActivityInfo(tx.ctx, tx.Queries, tx.commanderID, config, state, info, keyValues, now); err != nil {
			return err
		}
		// after the reply too: PlayerResChangeCommand means to add the
		// change to the rankings as well (it compares the Drop itself with
		// DROP_TYPE_RESOURCE, so it never does); the server's total lands last
		tx.pushAfterReply(&protobuf.SC_11201{ActivityInfo: info})
	}
	return nil
}

var errFrameClaimed error = refusal{"avatar frame claimed already", resultFailed}

// claimAvatarFrame is a PT_OTHER page's claim (FrameReTemplatePage, cmd 1):
// its avatar frame (icon_frame) once, data2 1, when its points (data1,
// its claimed task_level / task_ship tasks', avatarframetasks.go) reach its
// target. The local layer can take them as reached.
func (tx *Tx) claimAvatarFrame(config activityConfig, cmd uint32) ([]*protobuf.DROPINFO, error) {
	if cmd != 1 {
		return nil, errEventPageCmd
	}
	frame, ok := eventPages().frames[config.ConfigID]
	if !ok || frame.IconFrame == 0 {
		return nil, errEventPageData
	}
	state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
	if err != nil {
		return nil, err
	}
	if state.Data2 >= 1 {
		return nil, errFrameClaimed
	}
	if framePointsExt(state.Data1, frame.Target) < frame.Target { // motor: an extension point (motor_ext.go)
		return nil, errPtNotReached
	}
	state.Data2 = 1
	if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
		return nil, err
	}
	drops := []*protobuf.DROPINFO{dropInfo(dropTypeIconFrame, frame.IconFrame, 1)}
	return drops, tx.grantDrops(drops)
}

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

// placeholderDrop is a drop's kind and id with a resource placeholder item
// given as its resource, and an event's build ticket given as an item (192
// missions: Snowrealm's "Sortie and obtain 15 victories" pays [2, 65873, 1])
// as the ticket it is (type 8, virtual_type 22): its build activity's data1,
// which the build page counts (Drop CountCase, DROP_TYPE_VITEM 22). As a bag
// item the ticket was never usable.
func placeholderDrop(kind, id uint32) (uint32, uint32) {
	if kind == dropTypeItem && buildTickets[id] != 0 {
		return dropTypeVItem, id
	}
	// motor: an activity's keys given as an item (32 missions: Sails and
	// Spooks II's pay [2, 65720, 1], the Halloween Pages' [2, 65037, 1]; both
	// skin story pages, type 117) as the virtual item they only are
	// (virtual_type 101, link_id the activity): its data1, which the page
	// counts (Drop AddItemCase 101); as a bag item it was never counted
	// [client: model/vo/drop.lua; item_virtual_data_statistics 65720]
	if kind == dropTypeItem && islandDraw.tickets[id] != 0 && !itemExists(id) {
		return dropTypeVItem, id
	}
	// motor: a castle's die paid as an item of its id (the kills' page of "A Bump in the Rainy Night": drop_client [2, 59496, 1]) is the virtual item (castle.go)
	if kind == dropTypeItem && castleDice()[id] != 0 {
		return dropTypeVItem, id
	}
	// motor: a dojo's Teachings paid as an item of its id (The Ninja Scrolls' missions: [2, 59507, 100]) are the virtual item (train.go)
	if kind == dropTypeItem && trainPoints()[id] != 0 {
		return dropTypeVItem, id
	}
	if kind == dropTypeItem {
		if resource, ok := resourcePlaceholders()[id]; ok {
			return dropTypeResource, resource
		}
	}
	return kind, id
}

// PT pages that count battles (local, 2026-11-30):
// activity_event_pt rows with no resource (pt 0) whose
// data1 the server counts: type 4 the battles won ("Endless Drama in the
// Sleepless City" 50477, "Sortie and secure victory", 10 to 150), type 3 the
// enemies sunk (100 to 1500). Nothing counted them: the page stayed at 0.
const (
	ptCountEnemies = 3
	ptCountWins    = 4
)

// creditBattlePT counts a won chapter battle, kills enemies sunk, on the
// open PT pages that count battles, and pushes them after the reply.
func (tx *Tx) creditBattlePT(kills uint32, now time.Time) error {
	tables := eventPages()
	if tables == nil {
		return nil
	}
	var keyValues map[uint32]map[uint32][]*protobuf.KEYVALUE_P11
	for _, config := range openActivities(now) {
		if config.Type != activityTypePTBuff && config.Type != activityTypePTBuffMark2 {
			continue
		}
		row, ok := tables.pts[config.ConfigID]
		if !ok || row.Pt != 0 {
			continue
		}
		amount := uint32(0)
		switch row.Type {
		case ptCountWins:
			amount = 1
		case ptCountEnemies:
			amount = kills
		}
		if amount == 0 {
			continue
		}
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		state.Data1 += amount
		if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
			return err
		}
		if keyValues == nil {
			if keyValues, err = activityKeyValues(tx.ctx, tx.Queries, tx.commanderID); err != nil {
				return err
			}
		}
		stop := uint32(0)
		if !config.Time.End.IsZero() {
			stop = uint32(config.Time.End.Unix())
		}
		info := activityInfo(config, state, stop, nil)
		if err := eventPageInfo(tx.ctx, tx.Queries, tx.commanderID, config, state, info, keyValues); err != nil {
			return err
		}
		tx.pushAfterReply(&protobuf.SC_11201{ActivityInfo: info})
	}
	return nil
}
