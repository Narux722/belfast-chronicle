package game

// Event PT and currency from the event's maps.
//
// An event's PT (the PT page's target, often also its shop's currency: Snowrealm
// Peregrination's shop costs resource 638, the PT of its page 50463) comes from
// its maps' battles. The official per-enemy drops
// (expedition_activity_template, the client's table): the enemy's event PT
// and second currencies (Light-Chasing Sea of Stars' SP boss gives Bunbun UR Vouchers).
//
// And the page's count: a resource PT's page shows data1, which nothing
// raised. Now every grant of a resource that is an open PT page's (battles,
// missions, mail) adds to that page's data1, and the page is pushed
// (SC_11201) so the client shows it at once.

import (
	"encoding/json"
	"slices"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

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
// activity is open, each count times scale (Light-Chasing Sea of Stars' SP boss:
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
	paged := false // a page counts it: the rankings read its total
	for _, config := range openActivities(now) {
		if !isPTPage(config.Type) {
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
		// after the reply: the client adds the resource's change to the
		// page itself (PlayerResChangeCommand) when it reads the reply's
		// drops; pushed before, that came on top of the server's total and
		// counted twice (Heart-Linking Harmony 5308: 1200 shown, 900 stored)
		if err := tx.tellActivity(config, state, now); err != nil {
			return err
		}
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
		// page 610): the ranking keeps its own total
		if !paged {
			state.Data1 += amount
			if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
				return err
			}
		}
		// after the reply too: PlayerResChangeCommand means to add the
		// change to the rankings as well (it compares the Drop itself with
		// DROP_TYPE_RESOURCE, so it never does); the server's total lands last
		if err := tx.tellActivity(config, state, now); err != nil {
			return err
		}
	}
	return nil
}

// ptCountSpent is the activity_event_pt type of the pages that count what is spent of a
// resource and not what comes in: "Use 500 Oil" (30164, Iris of Light and Dark; 30180,
// 30242, 30243 and 30267), oil or coins.
const ptCountSpent = 2

// spentPTPages are the open pages that count what is spent of a resource; of
// any, with 0.
func spentPTPages(resource uint32, now time.Time) []activityConfig {
	tables := eventPages()
	if tables == nil {
		return nil
	}
	var pages []activityConfig
	for _, config := range openActivities(now) {
		if !isPTPage(config.Type) {
			continue
		}
		if row, ok := tables.pts[config.ConfigID]; ok && row.Type == ptCountSpent && row.Pt != 0 && (resource == 0 || row.Pt == resource) {
			pages = append(pages, config)
		}
	}
	return pages
}

// creditSpentPT adds a resource just spent to the data1 of the open PT pages that
// count it. The client adds it by itself when the resource goes down
// (PlayerResChangeCommand), so the total goes after the reply, as in creditResourcePT.
func (tx *Tx) creditSpentPT(resource, amount uint32) error {
	now := time.Now()
	for _, config := range spentPTPages(resource, now) {
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		state.Data1 += amount
		if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
			return err
		}
		if err := tx.tellActivity(config, state, now); err != nil {
			return err
		}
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
//
// One stands for a voucher to rent an outfit, with no resource of its own: the
// "Rental Outfit Voucher (Taihou)" (59332, "Can be used to rent Taihou's 'Sweet
// Time After School' skin") of the log-in of July 2022, which the shop rented
// those two weeks for one voucher of the time (the official notice, and
// shop_template 90155 as it was then). The game counts and spends a single
// voucher, the current one (gameset skin_ticket [client: model/vo/player.lua
// getSkinTicket]): it is one of those.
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
	if settings, err := gamedata.Gameset(); err == nil && settings["skin_ticket"] != 0 {
		placeholders[itemTaihouRental] = settings["skin_ticket"]
	}
	return placeholders
})

// itemTaihouRental is the "Rental Outfit Voucher (Taihou)".
const itemTaihouRental = 59332

// currencyFaces are the virtual items that only show a resource: with no
// virtual_type nor activity of their own, and not an album's medal
// (activitymedals.go).
var currencyFaces = sync.OnceValue(func() map[uint32]bool {
	faces := map[uint32]bool{}
	virtual, err := gamedata.Table[struct {
		VirtualType uint32          `json:"virtual_type"`
		LinkID      uint32          `json:"link_id"`
		Album       json.RawMessage `json:"album_config"`
	}]("item_virtual_data_statistics")
	if err != nil {
		return faces
	}
	for id := range resourcePlaceholders() {
		row, ok := virtual[id]
		var album []uint32
		if ok && row.VirtualType == 0 && row.LinkID == 0 && (json.Unmarshal(row.Album, &album) != nil || len(album) == 0) {
			faces[id] = true
		}
	}
	return faces
})

// virtualOnly are the items that exist only as virtual ones and stand for
// nothing else (item_virtual_data_statistics type 0, with no row in
// item_data_statistics).
var virtualOnly = sync.OnceValue(func() map[uint32]bool {
	only := map[uint32]bool{}
	virtual, err := gamedata.Table[struct {
		Type uint32 `json:"type"`
	}]("item_virtual_data_statistics")
	if err != nil {
		return only
	}
	for id, row := range virtual {
		if row.Type == 0 && !itemExists(id) {
			only[id] = true
		}
	}
	return only
})

// placeholderDrop is a drop's kind and id with an item that isn't one of the bag
// given as what it is: a resource's placeholder as its resource, and an item the
// client only has as a virtual one as that (type 8). The tables pay many of
// them with type 2, and each does something of its own when it is added as
// virtual [client: model/vo/drop.lua AddItemCase, by virtual_type]; in the bag
// it was never usable:
//   - 22, an event's build ticket (192 missions: Snowrealm's "Sortie and obtain
//     15 victories" pays [2, 65873, 1]): its build activity's data1;
//   - 101, the keys of a skin story page (32 missions: Sails and Spooks II's
//     [2, 65720, 1], the Halloween Pages' [2, 65037, 1]): its data1;
//   - 99, a castle's die (the kills' page of "A Bump in the Rainy Night": [2,
//     59496, 1]) and a dojo's Teachings (The Ninja Scrolls' missions: [2, 59507,
//     100]);
//   - 4, a coloring book's pigments (the missions of 4890: [2, 60327, 2]);
//   - 9, a board's extra rolls (5460, 51111: [2, 65119, 2]);
//   - 14, the META Coordinates of Operation Siren's missions ([2, 100000, 10]);
//   - 34, a Handover Permit (the points of 51217: [2, 68714, 5]).
//
// And some pay a currency by its face, as a virtual item (type 8) that does
// nothing when it is added: the auction's points (970001's missions: [8,
// 970002, 500], which the points' page 970003 counts as a resource).
func placeholderDrop(kind, id uint32) (uint32, uint32) {
	if kind == dropTypeVItem && currencyFaces()[id] {
		return dropTypeResource, resourcePlaceholders()[id]
	}
	if kind != dropTypeItem {
		return kind, id
	}
	if resource, ok := resourcePlaceholders()[id]; ok {
		return dropTypeResource, resource
	}
	if virtualOnly()[id] {
		return dropTypeVItem, id
	}
	return kind, id
}

// runningOfType is the activity a prize goes to when the client looks for it by
// its type and not by the prize's link_id (model/vo/drop.lua AddItemCase: 9 the
// Monopoly boards, 11 the red envelopes, 27 and 28 the frontier town; the first
// it finds): the linked one if it runs, else the one of that type that does. An
// event that comes back pays the prizes of the year before (the log-in of the
// 2025 Manjuu Resort, 5782, gives 2024's Red Envelopes).
func runningOfType(linked, kind uint32, now time.Time) (activityConfig, bool) {
	if config, open := openActivity(linked, now); open && config.Type == kind {
		return config, true
	}
	for _, config := range openActivities(now) {
		if config.Type == kind {
			return config, true
		}
	}
	return activityConfig{}, false
}

// PT pages that count battles:
// activity_event_pt rows with no resource (pt 0) whose
// data1 the server counts: type 4 the battles won ("Endless Drama in the
// Sleepless City" 50477, "Sortie and secure victory", 10 to 150), type 3 the
// enemies sunk (100 to 1500). Nothing counted them: the page stayed at 0.
const (
	ptCountEnemies = 3
	ptCountWins    = 4
)

// creditBattlePT counts a won chapter battle, kills enemies sunk, on the
// open PT pages that count battles, and pushes them after the reply; also on
// the ones the commander runs at their own time (commanderActivities), like the
// mini-events of the gallery.
func (tx *Tx) creditBattlePT(kills uint32, now time.Time) error {
	tables := eventPages()
	if tables == nil {
		return nil
	}
	pages := openActivities(now)
	stops, err := commanderActivities(tx.ctx, tx.Queries, tx.commanderID, now)
	if err != nil {
		return err
	}
	for id := range stops {
		if _, open := openActivity(id, now); !open && isPTPage(activityConfigs[id].Type) {
			pages = append(slices.Clone(pages), activityConfigs[id])
		}
	}
	for _, config := range pages {
		if !isPTPage(config.Type) {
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
		if stop, own := stops[config.ID]; own {
			err = tx.tellActivityUntil(config, state, stop, now)
		} else {
			err = tx.tellActivity(config, state, now)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
