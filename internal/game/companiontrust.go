package game

// The companion pages: an event like "Sharing Sweet Slumbers" lends a small
// ship, and its points ("Trust") come from the bosses beaten while it runs:
// "Clear Main Campaign stages after Chapter 3 or event stages (EX not
// included) to earn Trust. If Shinano-chan is afloat in a fleet that defeats
// the Boss of a stage that grants Trust, you will gain twice as much Trust."
// [wiki EN, Recent News; the same words for each of them]. The story pages of
// "Memories in Echo" and "A Note Through the Firmament - Final" are earned
// the same way, without a ship. So are the Sweet Memories of Operation Valentine
// (loveletterup.go), with what is its own: they are an item, a campaign boss gives
// twice as many, the hard maps count too, and the ship that doubles them is the one
// chosen on the page [wiki EN, CN and JP, each in the file].
//
// How much, on the campaign: chapter N's boss gives N+4, from 3 to 16, on
// every page [wiki EN, the table of each event]. The client has those amounts
// for one of them (expedition_activity_template pt_drop_display [51021, 707,
// n], the 2026 rerun of Sharing Sweet Slumbers), on the bosses of the normal
// maps, and they are read from there. For the rest it has no row, so the page
// stayed at 0 and its last reward, the ship, was out of reach. The pages without
// a ship to befriend had their own (campaign): Saratoga's Seal Observation
// Reports, Akashi's Coupons and the Support Points of the Popularity Poll.
//
// On the event's stages: server/companion_trust.json, each page with the maps
// that pay and its source. It is engine data, no switch. The pages whose amounts
// the client's table or event_pt_drops.json have (eventpt.go) say so there
// (event_pt), and only their double is worked out here (fleetEventPT).

import (
	"encoding/json"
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

const (
	companionTrustFile = "companion_trust.json"

	// the page whose campaign amounts the client has, and its resource
	companionCampaignActivity = 51021
	companionCampaignResource = 707
)

// companionPage is a page whose points bosses give.
type companionPage struct {
	Activity uint32 `json:"activity"`
	// ShipGroup: the lent ship, which doubles the points when it is afloat;
	// 0 for a page without one.
	ShipGroup uint32 `json:"ship_group"`
	// ChosenShip: it is the character chosen on the page, in any of the forms
	// that share its medal (chosenCompanions).
	ChosenShip bool `json:"chosen_ship"`
	// Drop is what the points come as, [type, id]; without it, the resource the
	// page counts.
	Drop []uint32 `json:"drop"`
	// CampaignTimes is how many times the campaign's amount a boss gives, once
	// without it; HardMaps, whether the hard maps' give their chapter's too.
	CampaignTimes uint32 `json:"campaign_times"`
	// Campaign is what each chapter's boss gives a page with amounts of its own,
	// by chapter, in place of the campaign's of the others.
	Campaign map[uint32]uint32 `json:"campaign"`
	HardMaps bool              `json:"hard_maps"`
	// EventBosses are the stages of the boss battle events that pay, by
	// expedition (activitybossbattle.go).
	EventBosses map[uint32]uint32 `json:"event_bosses"`
	// EventMaps are the map activities whose stages pay, besides the campaign,
	// and EventStages how much: by the stage's name (SP1), else by its letter
	// (A for A1). A stage that isn't there gives nothing (EX).
	EventMaps   []uint32          `json:"event_maps"`
	EventStages map[string]uint32 `json:"event_stages"`
	// EventPT: a boss's points come with the event PT (eventPTBattleDrops), so
	// the page has no amounts here.
	EventPT bool `json:"event_pt"`
}

// companionPages are the pages of server/companion_trust.json.
var companionPages = sync.OnceValue(func() []companionPage {
	raw, err := gamedata.ServerFile(companionTrustFile)
	if err != nil || raw == nil {
		if err != nil {
			logger.WithFields("Companion").Warn(companionTrustFile + ": " + err.Error())
		}
		return nil
	}
	var file struct {
		Pages []companionPage `json:"pages"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		logger.WithFields("Companion").Warn(companionTrustFile + ": " + err.Error())
		return nil
	}
	return file.Pages
})

// companionCampaignTrust is what each campaign boss gives a companion page.
var companionCampaignTrust = sync.OnceValue(func() map[uint32]uint32 {
	trust := map[uint32]uint32{}
	for expedition, entries := range eventPTTables() {
		for _, entry := range entries {
			if len(entry) == 3 && entry[0] == companionCampaignActivity && entry[1] == companionCampaignResource {
				trust[expedition] = entry[2]
			}
		}
	}
	return trust
})

// companionHardTrust is what a boss of each hard map gives, by map: the amount
// of its chapter's normal one (map 200 + N is chapter N's).
var companionHardTrust = sync.OnceValue(func() map[uint32]uint32 {
	const hardMaps = 200
	trust := map[uint32]uint32{}
	for _, template := range chapterTemplates {
		for _, boss := range template.bosses {
			if amount := companionCampaignTrust()[boss]; amount != 0 {
				trust[hardMaps+template.mapID] = amount
			}
		}
	}
	return trust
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

// stageLetter is the part of a chapter's name event stages go by: "SP" for
// any SP stage ("SP", "SP3", "μSP"), else its leading letters ("A1": "A").
func stageLetter(name string) string {
	if strings.Contains(name, "SP") {
		return "SP"
	}
	return strings.TrimRightFunc(name, unicode.IsDigit)
}

// officialTrust is what the boss of a chapter gives the page, without its
// double: 0 when that stage gives none.
func (page companionPage) officialTrust(template *chapterTemplate, expedition uint32, now time.Time) uint32 {
	activity, eventMap := eventMapActivities()[template.mapID]
	if !eventMap && page.Campaign != nil {
		return page.Campaign[template.mapID]
	}
	if !eventMap {
		amount := companionCampaignTrust()[expedition]
		if amount == 0 && page.HardMaps {
			amount = companionHardTrust()[template.mapID]
		}
		return amount * max(page.CampaignTimes, 1)
	}
	label := chapterLabels()[template.id]
	if label.model == chapterModelExtra || !slices.Contains(page.EventMaps, activity) {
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

// companionPageTrust is what beating expedition, a boss of the chapter, gives
// the page while it runs, without its double; nil for nothing.
func companionPageTrust(page companionPage, template *chapterTemplate, expedition uint32, now time.Time) *protobuf.DROPINFO {
	if _, open := openActivity(page.Activity, now); !open || template == nil || page.EventPT {
		return nil
	}
	return page.points(companionTrustExt(page.Activity, template, expedition, page.officialTrust(template, expedition, now), now)) // motor: an extension point (motor_ext.go)
}

// points are amount of what the page counts, nil for none.
func (page companionPage) points(amount uint32) *protobuf.DROPINFO {
	if amount == 0 {
		return nil
	}
	if len(page.Drop) == 2 {
		return dropInfo(page.Drop[0], page.Drop[1], amount)
	}
	tables := eventPages()
	if tables == nil {
		return nil
	}
	row, ok := tables.pts[activityConfigs[page.Activity].ConfigID]
	if !ok || row.Pt == 0 {
		return nil
	}
	return dropInfo(dropTypeResource, row.Pt, amount)
}

// companionFleet is the fleet of a won battle and the characters the commander
// chose on the pages that let choose one (chosenCompanions).
type companionFleet struct {
	stats  []*protobuf.STATISTICSINFO
	byID   map[uint32]db.Ship
	chosen map[uint32]uint32
}

// doubled is a page's drop, twice when its ship is afloat.
func (fleet companionFleet) doubled(page companionPage, drop *protobuf.DROPINFO) *protobuf.DROPINFO {
	if fleet.doubles(page) {
		return dropInfo(drop.GetType(), drop.GetId(), 2*drop.GetNumber())
	}
	return drop
}

// doubles is whether a page's ship is afloat.
func (fleet companionFleet) doubles(page companionPage) bool {
	afloat := page.ShipGroup != 0 && shipAfloat(fleet.stats, fleet.byID, func(group uint32) bool { return group == page.ShipGroup })
	if chosen := fleet.chosen[page.Activity]; page.ChosenShip && chosen != 0 {
		afloat = shipAfloat(fleet.stats, fleet.byID, func(group uint32) bool {
			character, ok := letterCharacter(group)
			return ok && character == chosen
		})
	}
	return afloat
}

// companionTrustDrops are what a won battle gives the companion pages: a
// boss's points, twice when the page's ship is afloat.
func companionTrustDrops(template *chapterTemplate, expedition uint32, boss bool, fleet companionFleet, now time.Time) []*protobuf.DROPINFO {
	if !boss {
		return nil
	}
	var drops []*protobuf.DROPINFO
	for _, page := range companionPages() {
		if drop := companionPageTrust(page, template, expedition, now); drop != nil {
			drops = append(drops, fleet.doubled(page, drop))
		}
	}
	return drops
}

// companionBossDrops are what a won battle of a boss battle event's stage gives
// the companion pages.
func companionBossDrops(stage uint32, fleet companionFleet, now time.Time) []*protobuf.DROPINFO {
	var drops []*protobuf.DROPINFO
	for _, page := range companionPages() {
		if _, open := openActivity(page.Activity, now); !open {
			continue
		}
		if drop := page.points(page.EventBosses[stage]); drop != nil {
			drops = append(drops, fleet.doubled(page, drop))
		}
	}
	return drops
}

// shipAfloat is whether a ship of a group that counts is in the battle's
// statistics with hp left (the fleet that beat the boss).
func shipAfloat(stats []*protobuf.STATISTICSINFO, byID map[uint32]db.Ship, counts func(group uint32) bool) bool {
	for _, stat := range stats {
		if ship, ok := byID[stat.GetShipId()]; ok && counts(shipGroup(ship.TemplateID)) && stat.GetHpRest() > 0 {
			return true
		}
	}
	return false
}
