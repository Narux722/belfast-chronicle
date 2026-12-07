//go:build !core

package game

// NPC trust pages (local, 2026-11-30):
// a companion event like "Sharing Sweet Slumbers" (activity 5314,
// XiaoXinNongPtPage) lends a small ship (Shinano-chan, 307141) and fills a
// resource PT page ("Trust", resource 319) by beating bosses: "Clear Main
// Campaign stages after Chapter 3 or event stages (EX not included) to earn
// Trust. If Shinano-chan is afloat in a fleet that defeats the Boss of a stage
// that grants Trust, you will gain twice as much Trust." The official server
// adds the resource to the battle's drops; nothing on Belfast did, so the
// page stayed at 0.
//
// How much: the 2024 event has no per-stage rows left in the client's
// tables, but its 2026 rerun (51021, resource 707, the same page and targets)
// has: expedition_activity_template pt_drop_display [51021, 707, n] on the
// bosses of Main Campaign chapter 3 to 16 (chapter N's boss gives N+4) and of
// that rerun's event (A 10, B 12, C 14, D 16, SP 18). npc_trust.json names
// the table to copy (table_from) and the event stages' amounts by the
// chapter's letter (event_stages) for the events open with the page.
//
// The lent ship: the page's companion task list (5315, config_client npc
// ["", 20007]) has a task that hands the ship (award [4, 307141, 1]); the
// client claims it on the main screen (MainStroySequence.CollectNpcStories,
// FETCH_NPC_SHIP) only for the activities listed in gameset
// act_npc_ship_id, which `client-tables` gets from
// npcActivityIDs. Belfast keeps no "activity_npc" flag: the ship stays for
// good, so the page's last reward (the same ship, "joins your fleet") gives
// no second copy (npcTrustSkipShip).
//
// data/EN/server/npc_trust.json:
//
//	{"enabled": true, "pages": [{"activity": 5314, "ship_group": 30714,
//	  "table_from": {"activity": 51021, "resource": 707},
//	  "event_stages": {"A": 10, "B": 12, "C": 14, "D": 16, "SP": 18},
//	  "double_if_afloat": true}]}

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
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
	// campaign_only: the page's event stages pay through their official
	// rows already (eventPTTableDrops: 50341's [50341, 610, n] on Sea of
	// Stars' bosses); this adds the Main Campaign only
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
	logger.WithFields("NpcTrust").Info(fmt.Sprintf("on: %d companion pages earn their trust on bosses", len(file.Pages)))
	return file
})

// chapterLabels are chapter_template's chapter_name ("A1", "SP", "EXTRA")
// and model (5 an EX stage) by id, which chapterTemplate doesn't keep.
var chapterLabels = sync.OnceValue(func() map[uint32]struct {
	name  string
	model uint32
} {
	rows, err := gamedata.Table[struct {
		ChapterName string `json:"chapter_name"`
		Model       uint32 `json:"model"`
	}]("chapter_template")
	labels := map[uint32]struct {
		name  string
		model uint32
	}{}
	if err != nil {
		return labels
	}
	for id, row := range rows {
		labels[id] = struct {
			name  string
			model uint32
		}{strings.TrimSpace(row.ChapterName), row.Model}
	}
	return labels
})

// chapterModelExtra (ChapterConst.TypeExtra, an EX stage) is the engine's (scenariooil.go)

// stageLetter is the part of a chapter's name event_stages keys: "SP" for
// any SP stage ("SP", "SP3", "μSP"), else its leading letters ("A1": "A").
func stageLetter(name string) string {
	if strings.Contains(name, "SP") {
		return "SP"
	}
	return strings.TrimRightFunc(name, unicode.IsDigit)
}

// npcTrustDrops are a won battle's trust, nil but on a boss of a stage that
// grants it while its page runs: the copied table's amount (campaign), else
// the event stage's by its letter, twice when the page's ship is afloat.
func npcTrustDrops(template *chapterTemplate, expedition uint32, boss bool, stats []*protobuf.STATISTICSINFO, byID map[uint32]db.Ship, now time.Time) []*protobuf.DROPINFO {
	return npcTrustDropsFor(npcTrustSettings(), template, expedition, boss, stats, byID, now)
}

// npcTrustDropsFor is npcTrustDrops with settings' pages.
func npcTrustDropsFor(settings npcTrustFile, template *chapterTemplate, expedition uint32, boss bool, stats []*protobuf.STATISTICSINFO, byID map[uint32]db.Ship, now time.Time) []*protobuf.DROPINFO {
	if !boss || template == nil || len(settings.Pages) == 0 {
		return nil
	}
	tables := eventPages()
	if tables == nil {
		return nil
	}
	var drops []*protobuf.DROPINFO
	for _, page := range settings.Pages {
		config, open := openActivity(page.Activity, now)
		if !open {
			continue
		}
		row, ok := tables.pts[config.ConfigID]
		if !ok || row.Pt == 0 {
			continue
		}
		_, eventMap := eventMapActivities()[template.mapID]
		if page.CampaignOnly && eventMap {
			continue
		}
		amount := uint32(0)
		for _, entry := range eventPTTables()[expedition] {
			if len(entry) == 3 && entry[0] == page.TableFrom.Activity && entry[1] == page.TableFrom.Resource {
				amount = entry[2]
			}
		}
		if amount == 0 {
			// an event stage: its map's event open, no EX
			label := chapterLabels()[template.id]
			if activity, ok := eventMapActivities()[template.mapID]; ok && label.model != chapterModelExtra &&
				(len(page.EventMaps) == 0 || slices.Contains(page.EventMaps, activity)) {
				if _, eventOpen := openActivity(activity, now); eventOpen {
					if amount = page.EventStages[label.name]; amount == 0 {
						amount = page.EventStages[stageLetter(label.name)]
					}
				}
			}
		}
		if amount == 0 {
			continue
		}
		if page.DoubleIfAfloat && npcAfloat(page.ShipGroup, stats, byID) {
			amount *= 2
		}
		drops = append(drops, dropInfo(dropTypeResource, row.Pt, amount))
	}
	return drops
}

// npcAfloat is whether a ship of group is in the battle's statistics with hp
// left (the fleet that beat the boss).
func npcAfloat(group uint32, stats []*protobuf.STATISTICSINFO, byID map[uint32]db.Ship) bool {
	for _, stat := range stats {
		if ship, ok := byID[stat.GetShipId()]; ok && ship.TemplateID/10 == group && stat.GetHpRest() > 0 {
			return true
		}
	}
	return false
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

// npcTrustSkipShip is whether a page reward ship is the lent ship of an
// npc_trust.json page the commander has already: its "joins your fleet"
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
	battleTrustDropsExt = npcTrustDrops
}

// The layer comes in through the engine's extension points.
func init() {
	pageShipKeptExt = (*Tx).npcTrustSkipShip
}
