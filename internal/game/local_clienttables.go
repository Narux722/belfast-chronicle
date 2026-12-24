//go:build !core

package game

// What local features change in code (not by table rules) in rows of tables
// the client also has (local, 2026-11-30). The game
// shows and checks those rows itself, so it disagreed with the server:
//
//   - technology_data_template consume: Research Academy costs. The client
//     refuses to start a project without the table's whole cost and takes it
//     off its own count (StartTechnologyCommand, Technology:hasResToStart);
//     researchplus.go charges 35% and no item but Wisdom Cubes.
//   - rate_tip of the permanent construction pools (ship_data_create_material
//     1-3) and of the open banners (activity_template config_client): the
//     help window shows the official rates and, for a banner without a
//     rate_tip of its own, its pool's latest banner's ships; the draws follow
//     build_rates.json (buildrates.go) and the banner's own limited UR
//     (bannerfeatured.go).
//
// `belfast client-tables` adds these to the table rules' changes and
// a client-side table patch is made from the output. A field name
// with a dot sets a field of a table field ("config_client.rate_tip").

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// ClientDerived is the client rows the local features change, by table, row
// id and field. LoadGameData first.
func ClientDerived(now time.Time) map[string]map[string]map[string]any {
	out := map[string]map[string]map[string]any{}
	set := func(table string, id uint32, field string, value any) {
		if out[table] == nil {
			out[table] = map[string]map[string]any{}
		}
		key := strconv.FormatUint(uint64(id), 10)
		if out[table][key] == nil {
			out[table][key] = map[string]any{}
		}
		out[table][key][field] = value
	}

	// the old form PT rows of the event bosses, in the current form (local_oldptboss.go)
	if oldPTRowsConverted {
		rows := oldPTClientRows()
		for _, id := range slices.Sorted(maps.Keys(rows)) {
			set("expedition_activity_template", id, "pt_drop_display", rows[id])
		}
	}

	if researchRedesign.Enabled {
		for _, id := range slices.Sorted(maps.Keys(researchProjects)) {
			consume := researchProjects[id].Consume
			adjusted := researchAdjustedConsume(consume)
			if !slices.EqualFunc(consume, adjusted, slices.Equal) {
				if adjusted == nil {
					adjusted = [][]uint32{}
				}
				set("technology_data_template", id, "consume", adjusted)
			}
		}
	}

	if len(buildRateTargets()) > 0 {
		names := shipNames()
		for _, id := range slices.Sorted(maps.Keys(buildPoolNames)) {
			if pool, ok := buildPools[id]; ok {
				set("ship_data_create_material", id, "rate_tip", rateTipText(pool, names))
			}
		}
		for _, banners := range buildBanners {
			for _, banner := range banners {
				if _, open := openActivity(banner.activity, now); open {
					set("activity_template", banner.activity, "config_client.rate_tip", rateTipText(banner.pool, names))
				}
			}
		}
	} else {
		// the game's rates, but a banner featuring its own UR draws it: its
		// rate_tip names it (local_bannerfeatured.go)
		names := shipNames()
		for _, banners := range buildBanners {
			for _, banner := range banners {
				if _, open := openActivity(banner.activity, now); open && featuresOwnUR(banner.activity) {
					set("activity_template", banner.activity, "config_client.rate_tip", rateTipText(banner.pool, names))
				}
			}
		}
	}
	noticeRates(set, now)
	if state := shopScheme(); state != nil {
		state.clientRows(func(table string, id uint32, field string, value any) { set(table, id, field, value) })
	}
	setKey := func(table, key, field string, value any) { // local: local_clientsync.go
		if out[table] == nil {
			out[table] = map[string]map[string]any{}
		}
		if out[table][key] == nil {
			out[table][key] = map[string]any{}
		}
		out[table][key][field] = value
	}
	clientSyncRows(setKey)
	clientSpecializedCoreCap(setKey) // local: local_corecap.go, the game's own Specialized Core cap, lifted too
	clientMapQuotas(setKey)          // local: local_mapquotas.go, the maps' daily quotas, lifted too
	clientSyncRaidsAndMeta(setKey, now)
	clientOptionsRows(setKey)    // local: local_clientoptions.go, the game's options and constants a profile changes
	blueprintTargetRows(set)     // local: local_blueprinttasks.go, the research ship tasks' lowered targets
	clientRewardPacks(setKey)    // local: local_rewardpacks.go
	clientTexts(setKey, now)     // local: local_clienttexts.go, help texts with the server's values
	clientEventPT(setKey, now)   // local: local_clienteventpt.go, the PT shown before a battle
	clientTaskAwards(setKey)     // local: local_clienteventpt.go, the missions' awards the client's table has wrong
	clientMiniGameRounds(setKey) // local: idem, what the mini-games' screens show of their rounds
	clientMapEvents(setKey, now) // local: local_mapeventsall.go, every event's maps at once
	clientDormPlus(setKey)       // local: local_dormplus.go, the backyard for one player
	clientJuus(setKey)           // local: local_juus.go, Juustagram's texts, pictures and dates
	// local: local_npctrust.go, the open activities that lend a ship (the client
	// claims their task on the main screen only for these)
	if ids := npcActivityIDs(now); len(ids) > 0 {
		setKey("gameset", "act_npc_ship_id", "description", ids)
	}
	// the construction Wishing Well:
	// the client opens it only for activity_const.ACTIVITY_PRAY_POOL,
	// 51151 in 9.3.397, which no table has; it points at the running type 55
	if pray := openPrayActivity(now); pray != 0 {
		setKey("activity_const", "ACTIVITY_PRAY_POOL", "act_id", pray)
	}
	return out
}

// noticeRates are the rates of the open notices (type 26) of a permanent pool:
// the help window shows the notice's rate_tip, and the draws are the pool's.
// One that adds ships without raising any gets the pool's; one that raises
// some keeps its text unless it gives the rarities other rates than the draws
// (those from before the pools had Ultra Rares).
func noticeRates(set func(table string, id uint32, field string, value any), now time.Time) {
	var notices []uint32
	for _, config := range openActivities(now) {
		if config.Type == activityTypeBuildRateUp {
			notices = append(notices, config.ID)
		}
	}
	if len(notices) == 0 {
		return
	}
	rows, err := gamedata.Table[buildActivityConfig]("activity_template")
	if err != nil {
		return
	}
	names := shipNames()
	for _, id := range notices {
		var client buildActivityClient
		if json.Unmarshal(rows[id].ConfigClient, &client) != nil {
			continue
		}
		pool, ok := buildPools[client.ID]
		if !ok {
			continue
		}
		if i := slices.IndexFunc(buildBanners[client.ID], func(banner buildBanner) bool { return banner.activity == id }); i >= 0 {
			pool = buildBanners[client.ID][i].pool
			said, _ := readRateTip(client.RateTip)
			drawn := map[uint32]float64{}
			for _, r := range pool.rates {
				drawn[r.rarity] = r.rate
			}
			if maps.EqualFunc(said, drawn, func(a, b float64) bool { return percent(a) == percent(b) }) {
				continue
			}
		}
		set("activity_template", id, "config_client.rate_tip", rateTipText(pool, names))
	}
}

// openPrayActivity is the running construction Wishing Well (type 55), 0
// when none runs.
func openPrayActivity(now time.Time) uint32 {
	for _, config := range openActivities(now) {
		if config.Type == activityTypeBuildPray {
			return config.ID
		}
	}
	return 0
}

// shipNames are ship_data_statistics names by template.
func shipNames() map[uint32]string {
	rows, err := gamedata.Table[struct {
		Name string `json:"name"`
	}]("ship_data_statistics")
	names := map[uint32]string{}
	if err != nil {
		return names
	}
	for id, row := range rows {
		names[id] = row.Name
	}
	return names
}

// rateTipLabels are the rate_tip rarity labels of the EN client.
var rateTipLabels = map[uint32]string{shipRarityUR: "Ultra Rare", 5: "Super Rare", 4: "Elite", 3: "Rare"}

// rateTipText writes a pool's rates as its rate_tip (the help window's text,
// the layout of the official ones): the rarities from the highest, then its
// featured ships ("<color=#ffde38>Bennington</color>: 7.43%").
func rateTipText(pool buildPool, names map[uint32]string) []string {
	colors := map[uint32]string{}
	for color, rarity := range rarityByRateColor {
		colors[rarity] = color
	}
	rates := slices.Clone(pool.rates)
	slices.SortFunc(rates, func(a, b rarityRate) int { return cmp.Compare(b.rarity, a.rarity) })
	var lines []string
	for _, r := range rates {
		label, ok := rateTipLabels[r.rarity]
		if !ok {
			lines = append(lines, "Common: "+percent(r.rate))
			continue
		}
		lines = append(lines, fmt.Sprintf("<color=#%s>%s</color>: %s", colors[r.rarity], label, percent(r.rate)))
	}
	for _, rarity := range slices.Backward(slices.Sorted(maps.Keys(pool.featured))) {
		for _, ship := range pool.featured[rarity] {
			name := cmp.Or(names[ship.template], strconv.FormatUint(uint64(ship.template), 10))
			line := fmt.Sprintf("%s: %s", name, percent(ship.rate))
			if color, ok := colors[rarity]; ok {
				line = fmt.Sprintf("<color=#%s>%s</color>: %s", color, name, percent(ship.rate))
			}
			lines = append(lines, " ", line)
		}
	}
	return lines
}

// percent is a rate as the rate_tips write it: "6%", "28.8%", "7.43%".
func percent(rate float64) string {
	text := strconv.FormatFloat(rate, 'f', 2, 64)
	text = strings.TrimRight(strings.TrimRight(text, "0"), ".")
	return text + "%"
}
