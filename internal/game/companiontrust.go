package game

// The companion pages: an event like "Sharing Sweet Slumbers" lends a small
// ship, and its points ("Trust") come from the bosses beaten while it runs:
// "Clear Main Campaign stages after Chapter 3 or event stages (EX not
// included) to earn Trust. If Shinano-chan is afloat in a fleet that defeats
// the Boss of a stage that grants Trust, you will gain twice as much Trust."
// [wiki EN, Recent News; the same words for each of them]. The story pages of
// "Memories in Echo" and "A Note Through the Firmament - Final" are earned
// the same way, without a ship.
//
// How much, on the campaign: chapter N's boss gives N+4, from 3 to 16, on
// every page [wiki EN, the table of each event]. The client has those amounts
// for one of them (expedition_activity_template pt_drop_display [51021, 707,
// n], the 2026 rerun of Sharing Sweet Slumbers), on the bosses of the normal
// maps, and they are read from there. For the rest it has no row, so the page
// stayed at 0 and its last reward, the ship, was out of reach.
//
// On the event's stages: server/companion_trust.json, each page with the maps
// that pay and its source. It is engine data, no switch.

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
	// EventMaps are the map activities whose stages pay, besides the campaign,
	// and EventStages how much: by the stage's name (SP1), else by its letter
	// (A for A1). A stage that isn't there gives nothing (EX).
	EventMaps   []uint32          `json:"event_maps"`
	EventStages map[string]uint32 `json:"event_stages"`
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
	if !eventMap {
		return companionCampaignTrust()[expedition]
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
	config, open := openActivity(page.Activity, now)
	if !open || template == nil {
		return nil
	}
	tables := eventPages()
	if tables == nil {
		return nil
	}
	row, ok := tables.pts[config.ConfigID]
	if !ok || row.Pt == 0 {
		return nil
	}
	amount := companionTrustExt(page.Activity, template, expedition, page.officialTrust(template, expedition, now), now) // motor: an extension point (motor_ext.go)
	if amount == 0 {
		return nil
	}
	return dropInfo(dropTypeResource, row.Pt, amount)
}

// companionTrustDrops are what a won battle gives the companion pages: a
// boss's points, twice when the page's ship is afloat.
func companionTrustDrops(template *chapterTemplate, expedition uint32, boss bool, stats []*protobuf.STATISTICSINFO, byID map[uint32]db.Ship, now time.Time) []*protobuf.DROPINFO {
	if !boss {
		return nil
	}
	var drops []*protobuf.DROPINFO
	for _, page := range companionPages() {
		drop := companionPageTrust(page, template, expedition, now)
		if drop == nil {
			continue
		}
		if page.ShipGroup != 0 && shipGroupAfloat(page.ShipGroup, stats, byID) {
			drop = dropInfo(drop.GetType(), drop.GetId(), 2*drop.GetNumber())
		}
		drops = append(drops, drop)
	}
	return drops
}

// shipGroupAfloat is whether a ship of group is in the battle's statistics
// with hp left (the fleet that beat the boss).
func shipGroupAfloat(group uint32, stats []*protobuf.STATISTICSINFO, byID map[uint32]db.Ship) bool {
	for _, stat := range stats {
		if ship, ok := byID[stat.GetShipId()]; ok && ship.TemplateID/10 == group && stat.GetHpRest() > 0 {
			return true
		}
	}
	return false
}
