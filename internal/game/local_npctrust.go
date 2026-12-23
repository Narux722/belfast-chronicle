//go:build !core

package game

// More trust for the companion pages (local, 2026-11-30). What the official
// game gives is the engine's (companiontrust.go); npc_trust.json gives more:
// a page earns, on each boss, the larger of the two. Its pages name the table
// to copy on the bosses that have a row there (table_from) and the event
// stages' amounts by the chapter's letter (event_stages), on the maps of
// event_maps or, without them, on any open event's.
//
// The lent ship: the page's companion task list (5315, config_client npc
// ["", 20007]) has a task that hands the ship (award [4, 307141, 1]); the
// client claims it on the main screen (MainStroySequence.CollectNpcStories,
// FETCH_NPC_SHIP) only for the activities listed in gameset
// act_npc_ship_id, which `client-tables` gets from npcActivityIDs. With this
// file on, the page's last reward (the same ship, "joins your fleet") gives no
// second copy to who has her already (npcTrustSkipShip).
//
// data/EN/server/npc_trust.json:
//
//	{"enabled": true, "pages": [{"activity": 4742, "ship_group": 10799,
//	  "event_stages": {"SP1": 10, "SP2": 12, "SP3": 14}, "event_maps": [4747]}]}

import (
	"encoding/json"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

type npcTrustPage struct {
	Activity  uint32 `json:"activity"`
	ShipGroup uint32 `json:"ship_group"`
	TableFrom struct {
		Activity uint32 `json:"activity"`
		Resource uint32 `json:"resource"`
	} `json:"table_from"`
	EventStages map[string]uint32 `json:"event_stages"`
	// EventMaps: the map activities whose stages pay (the page's own
	// event); empty, any open event's. Stage names go before their letter
	// (SP1 before SP).
	EventMaps      []uint32 `json:"event_maps"`
	DoubleIfAfloat bool     `json:"double_if_afloat"`
	// campaign_only: nothing on event stages, whose official rows pay already
	// (eventPTTableDrops: 50341's [50341, 610, n] on Sea of Stars' bosses)
	CampaignOnly bool `json:"campaign_only"`
}

type npcTrustFile struct {
	Enabled bool           `json:"enabled"`
	Pages   []npcTrustPage `json:"pages"`
}

// npcTrustSettings is npc_trust.json, read the first time a battle needs it.
var npcTrustSettings = sync.OnceValue(func() npcTrustFile {
	raw, err := gamedata.ServerFile("npc_trust.json")
	if err != nil || raw == nil {
		return npcTrustFile{}
	}
	var file npcTrustFile
	if err := gamedata.DecodeStrict(raw, &file); err != nil {
		logger.WithFields("NpcTrust").Warn(fmt.Sprintf("npc_trust.json: %v (off)", err))
		return npcTrustFile{}
	}
	if !file.Enabled {
		return npcTrustFile{}
	}
	logger.WithFields("NpcTrust").Info(fmt.Sprintf("on: %d companion pages can earn more trust than the official", len(file.Pages)))
	return file
})

// npcTrustAmount is the page's trust for a boss without its double: the
// official one, or what npc_trust.json gives if it is more.
func npcTrustAmount(activity uint32, template *chapterTemplate, expedition uint32, official uint32, now time.Time) uint32 {
	amount := official
	for _, page := range npcTrustSettings().Pages {
		if page.Activity == activity {
			amount = max(amount, npcTrustOf(page, template, expedition, now))
		}
	}
	return amount
}

// npcTrustOf is what one page of npc_trust.json gives for a boss: the copied
// table's amount, else the event stage's by its name or its letter.
func npcTrustOf(page npcTrustPage, template *chapterTemplate, expedition uint32, now time.Time) uint32 {
	activity, eventMap := eventMapActivities()[template.mapID]
	if page.CampaignOnly && eventMap {
		return 0
	}
	for _, entry := range eventPTTables()[expedition] {
		if len(entry) == 3 && entry[0] == page.TableFrom.Activity && entry[1] == page.TableFrom.Resource {
			return entry[2]
		}
	}
	// an event stage: its map's event open, no EX
	label := chapterLabels()[template.id]
	if !eventMap || label.model == chapterModelExtra || (len(page.EventMaps) > 0 && !slices.Contains(page.EventMaps, activity)) {
		return 0
	}
	if _, open := openActivity(activity, now); !open {
		return 0
	}
	if amount := page.EventStages[label.name]; amount != 0 {
		return amount
	}
	return page.EventStages[stageLetter(label.name)]
}

// npcActivityIDs are the open activities whose config_client lends a ship
// (npc: [story, task]): gameset act_npc_ship_id for the client, which claims
// the task on its main screen only for these.
func npcActivityIDs(now time.Time) []uint32 {
	var ids []uint32
	for _, config := range openActivities(now) {
		var client struct {
			NPC []json.RawMessage `json:"npc"`
		}
		if json.Unmarshal(activityClients()[config.ID], &client) == nil && len(client.NPC) >= 2 {
			var task uint32
			if json.Unmarshal(client.NPC[1], &task) == nil && task != 0 {
				ids = append(ids, config.ID)
			}
		}
	}
	slices.Sort(ids)
	return ids
}

// npcTrustSkipShip is whether a page reward ship is the lent ship of a page of
// npc_trust.json the commander has already: its "joins your fleet"
// reward gives no second copy (Belfast keeps the lent one for good).
func (tx *Tx) npcTrustSkipShip(templateID uint32) (bool, error) {
	group := templateID / 10
	found := false
	for _, page := range npcTrustSettings().Pages {
		if page.ShipGroup == group {
			found = true
		}
	}
	if !found {
		return false, nil
	}
	ships, err := tx.ListShipsByCommander(tx.ctx, tx.commanderID)
	if err != nil {
		return false, err
	}
	for _, ship := range ships {
		if ship.TemplateID/10 == group {
			return true, nil
		}
	}
	return false, nil
}

// The layer comes in through the engine's extension points.
func init() {
	companionTrustExt = npcTrustAmount
}

// The layer comes in through the engine's extension points.
func init() {
	pageShipKeptExt = (*Tx).npcTrustSkipShip
}
