package game

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

// Event construction: the pools of ship_data_create_material past the 3
// permanent ones (type 2 rows, "Limited Build", "Campaign Pool", the
// Wishing Well), which builds can be started in while an activity_template
// row naming them runs. No capture has an event build: this is read from
// the config tables and the client (each rule with its source).
//
//   - Limited builds, activity type 1 (activityTypeBuildShip, "Build event")
//     and the new commander build, type 85 (activityTypeNewUserBuild, pool 11
//     "Campaign Pool"): config_id is the pool, config_client.id says the same
//     when there is one. The client builds in it with CS_11202 cmd 1 on the
//     activity (activitybuild.go) [client: BuildShipMediator ACT_ON_BUILD,
//     ActivityOperationCommand]; CS_12002 is the permanent pools' build: the
//     9.3.397 client never names a limited pool in it (a pool of an activity
//     builds with ACT_ON_BUILD) [client: view/ship/buildship/
//     buildshippoolspage.lua], so taking the running activity of the pool
//     there, as upstream did, can't be reached from it. Its costs, build points
//     (exchange_count) and work list (SC_12024, BUILDINFO.build_id the pool)
//     are the permanent pools' own.
//   - What the pool's help window shows is config_client.rate_tip, else the
//     pool's own rate_tip (which only has the ships of the pool's latest
//     banner: the old activities whose config_client is empty show those).
//     The draws follow that text: its rarity rates, and its ship lines
//     (rate-up and limited ships, "<color=#ffde38>Bennington</color>: 2.0%
//     (up!)") as featured ships drawn at their own rate, which is a part of
//     their rarity's (SR 7% holding Bennington 2% + Vicksburg 2% + Collett
//     0.5%). The ships are named in the region's language, so they are
//     looked up by ship_data_statistics name (buildShipNames). A Capsule
//     Rerun's build (1000007...) also lists them in config_data as
//     [template, rate in 1/10000], read first (a UR's 10000 being its
//     rarity's whole rate).
//   - Besides its featured ships, a limited pool yields every ship of the
//     three permanent pools but their Ultra Rares (none of the limited
//     pools' rate_tip has a UR rate without a limited UR, and those with one
//     give it all to that UR), or only the Light pool's for a pool with the
//     Light pool's icon (pool 9, "Limited Build – Light", at the Light
//     pool's costs and rates). No exact source: the wiki EN (Building §
//     Limited, weak) says "based on one of the 3 pools above" without
//     which; kept as it was.
//   - A rate-up in a permanent pool, type 26 (activityTypeBuildRateUp,
//     config_client.id 1-3, config_data a server drop table belfast doesn't
//     have): while it runs the pool's draws have its rate_tip's ships as
//     featured ships. The pool keeps its own rarity rates (several of those
//     rate_tips are from before the pools had URs), its rate_tip without
//     ships changes nothing: what the game shows (the rate_tip, medium).
//   - Build tickets, type 80 (activityTypeBuildFree): config_data are the
//     pools they pay for, config_client the ticket (an
//     item_virtual_data_statistics row of virtual_type 22, whose link_id is
//     the activity). CS_12002 costtype 1 pays one ticket per build instead
//     of the gold and Wisdom Cubes. The tickets are the activity's data1,
//     which a virtual_type 22 drop adds to and the client spends from
//     [client: model/vo/drop.lua, virtual_type 22]; a ticket build gives
//     the pool's build points as a paid one (no source; kept as it was).
//
// Running is decided by openActivity (the activity_template window), then
// by the activities the commander runs at their own time
// (commanderActivities: a Capsule Rerun's, the new commander ones), which
// SC_11200 lists alike. When several activities of a pool run, the highest
// id is taken.
//
// Not done: the limited UR and new commander exchanges
// (ship_data_create_exchange rows keyed by activity id: 200 builds for the
// UR up to 4 times, 40 builds for Enterprise), whose build count and
// packet aren't known; the Wishing Well (type 55, config_data [1, 2, 3],
// pools 6-8), whose rate-up picks belfast doesn't know how the client
// sends: its pools are never built in.

// activity_template types that name a construction pool
const (
	activityTypeBuildShip    = 1  // limited build: config_id is its pool
	activityTypeBuildRateUp  = 26 // rate-up in a permanent pool: config_client.id
	activityTypeBuildFree    = 80 // build tickets: config_data are its pools
	activityTypeNewUserBuild = 85 // new commander build: config_id is its pool
)

// costtype of CS_12002
const (
	buildCostMaterials = 0 // use_gold and number_1 use_item
	buildCostTicket    = 1 // a build ticket (activityTypeBuildFree)
)

// vitemTypeBuildTicket is the item_virtual_data_statistics virtual_type of
// the build tickets.
const vitemTypeBuildTicket = 22

// shipIconLight is ship_data_create_material ship_icon of the Light pool.
const shipIconLight = `"2"`

// buildActivityConfig is an activity_template row as the build activities
// read it: config_client is "" or an object for types 1, 26 and 85, the
// ticket ([item] or {"1": item}) for type 80.
type buildActivityConfig struct {
	Type         uint32          `json:"type"`
	ConfigID     uint32          `json:"config_id"`
	ConfigData   json.RawMessage `json:"config_data"`
	ConfigClient json.RawMessage `json:"config_client"`
}

// buildActivityClient is a build activity's config_client object: the pool
// and the rate_tip its help window shows.
type buildActivityClient struct {
	ID      uint32   `json:"id"`
	RateTip []string `json:"rate_tip"`
	Tip     string   `json:"buildship_tip"` // motor: the notice's text, for noticeShipsExt
}

// name_code row: what a "{namecode:N}" in a name stands for
type nameCodeConfig struct {
	Name string `json:"name"`
}

// item_virtual_data_statistics row, the fields of the build tickets
type buildVitemConfig struct {
	VirtualType uint32 `json:"virtual_type"`
	LinkID      uint32 `json:"link_id"`
}

// buildBanner is a pool as a build activity runs it.
type buildBanner struct {
	activity uint32
	pool     buildPool
}

var (
	// buildBanners are the build activities' pools by
	// ship_data_create_material id, the highest activity id first: the
	// limited ones (types 1 and 85) and the permanent pools' rate-ups (26)
	buildBanners map[uint32][]buildBanner
	// freeBuilds are the build ticket activities (type 80) of each pool,
	// the highest id first
	freeBuilds map[uint32][]uint32
	// buildTickets are the build ticket virtual items, by the activity
	// whose data1 counts them
	buildTickets map[uint32]uint32
)

// buildShipName is a ship name as rate_tip and ship_data_statistics are
// compared: "{namecode:N}" as name_code writes it, lower case, letters and
// digits only (ship_data_statistics writes "Foch " and "Kaga(BB)", rate_tip
// "Foch" and "Kaga BB"), the micro sign as the Greek mu (rate_tip writes
// "Formidable µ", ship_data_statistics "Formidable μ").
func buildShipName(name string, codes map[uint32]nameCodeConfig) string {
	name = nameCodePattern.ReplaceAllStringFunc(name, func(code string) string {
		n, _ := strconv.ParseUint(nameCodePattern.FindStringSubmatch(code)[1], 10, 32)
		if row, ok := codes[uint32(n)]; ok {
			return row.Name
		}
		return code
	})
	name = strings.ReplaceAll(strings.ToLower(name), "µ", "μ")
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return -1
	}, name)
}

// buildShipNames indexes the base templates (shipTemplates) by buildShipName.
func buildShipNames(stats map[uint32]shipStatisticsConfig, codes map[uint32]nameCodeConfig) map[string][]uint32 {
	names := map[string][]uint32{}
	for id := range shipTemplates {
		if name := buildShipName(stats[id].Name, codes); name != "" {
			names[name] = append(names[name], id)
		}
	}
	return names
}

// rateTipTemplate is the base template a rate_tip ship line names: of its
// rarity if any is, then one with a construction time, then one with an
// archive entry (Washington, Baltimore and Gallant have an NPC variant of
// the same name), then the lowest id.
func rateTipTemplate(names map[string][]uint32, ship rateTipShip, codes map[uint32]nameCodeConfig) (uint32, bool) {
	found := names[buildShipName(ship.name, codes)]
	if len(found) == 0 {
		return 0, false
	}
	prefer := func(ids []uint32, keep func(uint32) bool) []uint32 {
		kept := slices.DeleteFunc(slices.Clone(ids), func(id uint32) bool { return !keep(id) })
		if len(kept) == 0 {
			return ids
		}
		return kept
	}
	found = prefer(found, func(id uint32) bool { return shipTemplates[id].Rarity == ship.rarity })
	found = prefer(found, func(id uint32) bool { _, timed := buildTimes[id]; return timed })
	found = prefer(found, func(id uint32) bool { return archiveGroups[shipTemplates[id].GroupType] })
	return slices.Min(found), true
}

// withShips is a pool's candidates with the named ships it lacks, nil when it
// lacks none that can be built.
func withShips(candidates map[uint32][]uint32, named []string, names map[string][]uint32, codes map[uint32]nameCodeConfig) map[uint32][]uint32 {
	var more map[uint32][]uint32
	for _, name := range named {
		template, ok := rateTipTemplate(names, rateTipShip{name: name}, codes)
		if _, timed := buildTimes[template]; !ok || !timed {
			continue
		}
		rarity := shipTemplates[template].Rarity
		if slices.Contains(candidates[rarity], template) || slices.Contains(more[rarity], template) {
			continue
		}
		if more == nil {
			more = maps.Clone(candidates)
		}
		more[rarity] = append(slices.Clone(more[rarity]), template)
	}
	return more
}

// loadBuildBanners builds buildBanners, freeBuilds and buildTickets from the
// activities and pools (ship_data_create_material), once the permanent
// pools are built. A featured ship without a construction time or a
// template is left out, its rate shared by the other ships of its rarity.
func loadBuildBanners(activities map[uint32]buildActivityConfig, materials map[uint32]buildPool, stats map[uint32]shipStatisticsConfig, codes map[uint32]nameCodeConfig, vitems map[uint32]buildVitemConfig) {
	names := buildShipNames(stats, codes)
	// every ship of the permanent pools but the URs, and the Light pool's
	limited := map[uint32][]uint32{}
	for _, id := range slices.Sorted(maps.Keys(buildPoolNames)) {
		for rarity, ships := range buildPools[id].candidates {
			if rarity == shipRarityUR {
				continue
			}
			for _, ship := range ships {
				if !slices.Contains(limited[rarity], ship) {
					limited[rarity] = append(limited[rarity], ship)
				}
			}
		}
	}
	for rarity := range limited {
		slices.Sort(limited[rarity])
	}
	light := map[uint32][]uint32{}
	for rarity, ships := range buildPools[2].candidates {
		if rarity != shipRarityUR {
			light[rarity] = ships
		}
	}

	untimed := map[uint32]bool{}
	unknown := map[string]bool{}
	featuredShips := func(lines []rateTipShip, data json.RawMessage) []featuredShip {
		var featured []featuredShip
		// a Capsule Rerun's: [[template, rate in 1/10000], ...]
		var pairs [][]uint32
		if json.Unmarshal(data, &pairs) == nil {
			for _, pair := range pairs {
				if len(pair) == 2 {
					featured = append(featured, featuredShip{template: pair[0], rate: float64(pair[1]) / 100})
				}
			}
		}
		if len(featured) == 0 {
			for _, line := range lines {
				template, ok := rateTipTemplate(names, line, codes)
				if !ok {
					unknown[line.name] = true
					continue
				}
				featured = append(featured, featuredShip{template: template, rate: line.rate})
			}
		}
		return slices.DeleteFunc(featured, func(ship featuredShip) bool {
			if _, ok := shipTemplates[ship.template]; !ok {
				unknown[strconv.FormatUint(uint64(ship.template), 10)] = true
				return true
			}
			if _, timed := buildTimes[ship.template]; !timed {
				untimed[ship.template] = true
				return true
			}
			return false
		})
	}

	buildBanners = map[uint32][]buildBanner{}
	freeBuilds = map[uint32][]uint32{}
	ownFeatured := 0 // motor: an extension point (motor_ext.go)
	for _, id := range slices.Backward(slices.Sorted(maps.Keys(activities))) {
		activity := activities[id]
		var client buildActivityClient
		switch activity.Type {
		case activityTypeBuildShip, activityTypeNewUserBuild:
			_ = json.Unmarshal(activity.ConfigClient, &client) // "" when it has none
			poolID := cmp.Or(activity.ConfigID, client.ID)
			material, ok := materials[poolID]
			if _, permanent := buildPoolNames[poolID]; !ok || permanent {
				continue
			}
			tips := material.RateTip
			if len(client.RateTip) > 0 {
				tips = client.RateTip
			}
			tipRates, lines := readRateTip(tips)
			candidates := limited
			if string(material.ShipIcon) == shipIconLight {
				candidates = light
			}
			data := activity.ConfigData
			// motor: an extension point (motor_ext.go): a build may set the featured
			// ships of a banner without its own rate_tip (otherwise the pool's latest
			// banner's)
			if len(client.RateTip) == 0 {
				named := func(line rateTipShip) (uint32, bool) { return rateTipTemplate(names, line, codes) }
				if own, ok := bannerFeaturedExt(id, tipRates, lines, named); ok { // motor: an extension point (motor_ext.go)
					lines, data = nil, own
					ownFeatured++
				}
			}
			pool := newBuildPool(material, tipRates, candidates, featuredShips(lines, data))
			buildBanners[poolID] = append(buildBanners[poolID], buildBanner{activity: id, pool: pool})
		case activityTypeBuildRateUp:
			if json.Unmarshal(activity.ConfigClient, &client) != nil {
				continue
			}
			permanent, ok := buildPools[client.ID]
			if !ok {
				continue
			}
			_, lines := readRateTip(client.RateTip)
			featured := featuredShips(lines, nil)
			candidates := withShips(permanent.candidates, noticeShipsExt(client.Tip), names, codes) // motor: an extension point (motor_ext.go)
			if len(featured) == 0 && len(candidates) == 0 {
				continue
			}
			if len(candidates) == 0 {
				candidates = permanent.candidates
			}
			tipRates, _ := readRateTip(permanent.RateTip)
			pool := newBuildPool(permanent, tipRates, candidates, featured)
			buildBanners[client.ID] = append(buildBanners[client.ID], buildBanner{activity: id, pool: pool})
		case activityTypeBuildFree:
			for _, poolID := range gamedata.IDs(activity.ConfigData) {
				freeBuilds[poolID] = append(freeBuilds[poolID], id)
			}
		}
	}
	buildTickets = map[uint32]uint32{}
	for id, vitem := range vitems {
		if vitem.VirtualType == vitemTypeBuildTicket && activities[vitem.LinkID].Type == activityTypeBuildFree {
			buildTickets[id] = vitem.LinkID
		}
	}
	if ownFeatured > 0 { // motor: an extension point (motor_ext.go)
		logger.WithFields("Build").Info(fmt.Sprintf("%d limited banners without a rate_tip of their own feature their limited UR", ownFeatured))
	}
	if len(untimed) > 0 {
		logger.WithFields("Build", logger.FieldValue("templates", slices.Sorted(maps.Keys(untimed)))).Warn("event pool ships without a construction time in server/build_times.json, never drawn")
	}
	if len(unknown) > 0 {
		logger.WithFields("Build", logger.FieldValue("names", slices.Sorted(maps.Keys(unknown)))).Warn("event pool ships with no ship template, never drawn")
	}
}

// runningBuildActivity is the first of ids running for the commander at
// now: at its activity_template time (openActivity), else at the
// commander's own (commanderActivities); 0 when none runs.
func runningBuildActivity(ctx context.Context, queries *db.Queries, commanderID uint32, ids []uint32, now time.Time) (uint32, error) {
	for _, id := range ids {
		if _, open := openActivity(id, now); open {
			return id, nil
		}
	}
	if len(ids) == 0 {
		return 0, nil
	}
	own, err := commanderActivities(ctx, queries, commanderID, now)
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		if _, running := own[id]; running {
			return id, nil
		}
	}
	return 0, nil
}

// buildPoolAt is the pool CS_12002 id builds in for the commander at now:
// the running build activity's banner of that pool, else the permanent pool
// (no event pool builds without its activity).
func buildPoolAt(ctx context.Context, queries *db.Queries, commanderID, id uint32, now time.Time) (buildPool, bool, error) {
	banners := buildBanners[id]
	ids := make([]uint32, len(banners))
	for i, banner := range banners {
		ids[i] = banner.activity
	}
	running, err := runningBuildActivity(ctx, queries, commanderID, ids, now)
	if err != nil {
		return buildPool{}, false, err
	}
	for _, banner := range banners {
		if banner.activity == running && running != 0 {
			return banner.pool, true, nil
		}
	}
	pool, ok := buildPools[id]
	return pool, ok, nil
}

// spendBuildTickets pays count builds in pool id with build tickets: the
// data1 of the running ticket activity of the pool [client:
// model/vo/drop.lua, virtual_type 22].
func (tx *Tx) spendBuildTickets(id, count uint32, now time.Time) error {
	running, err := runningBuildActivity(tx.ctx, tx.Queries, tx.commanderID, freeBuilds[id], now)
	if err != nil {
		return err
	}
	config, ok := activityConfigs[running]
	if running == 0 || !ok {
		return errRefused
	}
	state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
	if err != nil {
		return err
	}
	if state.Data1 < count {
		return errRefused
	}
	state.Data1 -= count
	return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
}
