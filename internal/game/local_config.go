//go:build !core

package game

// The layer's JSON files: each of our features has its file in
// data/<region>/server/ with its switch. loadLocalFeatures reads them at
// start, after the engine's tables (some are checked against them: the
// exercise bots). A file with a mistake no longer stops the start: it is
// logged and that feature stays off (each loader turns it off before reading).

import (
	"fmt"

	"github.com/ggmolly/belfast/internal/logger"
)

// localFeature is one of the layer's JSON files and who reads it.
type localFeature struct {
	name string
	load func() error // nil: read elsewhere (see readBy)
	// readBy is who reads it when this loader doesn't: a function the
	// first time it is used (sync.OnceValue) or another package
	readBy string
}

// loadLocalFeatures reads the layer's JSON files once the tables are loaded
// (tables is that load's error: if it failed, nothing is read and it is returned).
func loadLocalFeatures(tables error) error {
	if tables != nil {
		return tables
	}
	for _, feature := range localFeatures() {
		if feature.load == nil {
			continue
		}
		if err := feature.load(); err != nil {
			logger.WithFields("LocalConfig", logger.FieldValue("file", feature.name)).Warn(fmt.Sprintf("%v: this feature stays off, the server starts without it", err))
		}
	}
	logRotationPacks() // the active rotation's packs, for "$ pack" (local_rotationpacks.go)
	shopScheme()       // the rotation's shop (local_shopscheme.go)
	logMapEvents()     // the "$ maps" choices (local_mapevents.go)
	return nil
}

// localFeatures lists the layer's JSON files, in the order they are read.
func localFeatures() []localFeature {
	return []localFeature{
		{"fast_timers.json", loadFastTimers, ""},
		{"infinite_resources.json", loadInfiniteResources, ""},
		{"free_packs.json", loadFreePacks, ""}, // with pay_data_display.json
		{"auto_lock.json", loadAutoLock, ""},
		{"blueprint_tasks.json", loadBlueprintTasks, ""},
		{"shop_refresh.json", loadShopRefresh, ""},
		{"daily_tasks.json", loadDailyTasks, ""},
		{"street_shop.json", loadStreetShop, ""},
		{"guild_shop.json", loadGuildShopPlus, ""},
		{"bot_census.json", resetBotCensus, "botCensus, the first feature that asks for the census (local_botcensus.go)"},
		{"guild_bots.json", loadGuildBots, ""},
		{"exercise_bots.json", loadExerciseBots, ""},
		{"bot_guilds.json", loadBotGuilds, ""},
		{"ship_enhance.json", loadShipEnhance, ""},
		{"client_options.json", loadClientOptions, ""},
		{"skip_chapter_stories.json", loadSkipChapterStories, ""},
		{"world_boss.json", loadWorldBossPlus, ""},
		{"research_redesign.json", loadResearchPlus, ""},
		{"research_catchup_activity.json", loadCatchupActivity, ""},
		{"map_quotas.json", loadMapQuotas, ""},
		{"npc_loans.json", loadNpcLoans, ""},
		{"world_hazards.json", loadWorldHazards, ""},
		{"specialized_cores.json", loadSpecializedCores, ""},
		{"handbook_redesign.json", loadHandbookPlus, ""},
		{"daily_raids.json", loadDailyRaidsPlus, ""},
		{"dorm_plus.json", loadDormPlus, ""},
		{"build_rates.json", nil, "buildRateTargets, at the first construction"},
		{"drop_rates.json", nil, "dropRates, at the first battle"},
		{"exp_rates.json", nil, "expRates, at the first battle"},
		{"extra_packs.json", nil, "extraPacks, at the first \"$ pack\" or at login"},
		{"world_loot.json", nil, "worldLootPlus, at the first Siren loot"},
		{"shop_scheme.json", nil, "shopScheme, below"},
		{"pay_data_display.json", nil, "loadFreePacks and shopScheme (the real-money packs)"},
		{"deleted_pay_packs.json", nil, "with pay_data_display.json (local_paytable.go)"},
		{"event_rotation.json", nil, "gamedata (when the tables load) and belfast events"},
		{"table_overrides.json", nil, "gamedata, when each table loads"},
		{"server_clock.json", nil, "entrypoint, before the data"},
		{"version_pin.json", nil, "gateway, at each CS_10800"},
		{"local_cdn.json", nil, "gateway, which reads it again when it changes"},
		{"build_times.local.json", nil, "loadBuildTimes, when the data loads (local_buildtimes.go)"},
		{"random_daily_tasks.json", nil, "randomDailySettings, the first time the game asks for the random missions"},
		{"red_packets.json", nil, "redPacketSettings, the first time a common red envelope is opened"},
		{"zuma.json", nil, "zumaSettings, the first Zuma round that gives a reward (local_zuma.go)"},
		{"single_events.json", nil, "singleEventsPerDay, the first time the game asks for the day's orders"},
		{"map_boxes.json", nil, "mapBoxes, the first time a map places boxes (local_mapboxes.go)"},
		{"map_strikes.json", nil, "mapStrikes, the first missile (local_mapstrikes.go)"},
		{"map_ships.json", nil, "mapShips, the first ship drawn on a map (local_mapships.go)"},
		{"chapter_handover.json", nil, "handoverAtMostClient, the first handover that ends (local_handover.go)"},
		{"monopoly.json", nil, "monopolyLayer, the first Monopoly roll (local_monopoly.go)"},
		{"puzzle_connect.json", nil, "puzzleConnectLayer, the first campaign boss (local_puzzleconnect.go)"},
		{"town.json", nil, "townLayer, the inn's first bubble or upgrade (local_town.go)"},
		{"mall.json", nil, "mallLayer, a Manjuu's first attributes (local_mall.go)"},
		{"guild_missions.json", nil, "guildMissionsRepeat, the guild's first completed weekly mission (local_guildmissions.go)"},
		{"affinity.json", nil, "affinityLayer, the first affinity earned (local_affinity.go)"},
		{"finished_pages.json", nil, "finishedPagesLayer, the first activity list at login (local_finishedpages.go)"},
		{"juus.json", nil, "loadJuusLayer, when the data loads (local_juus.go)"},
		{"juus_texts.json", nil, "loadJuusLayer, with juus.json"},
		{"chapter_stars.json", nil, "allStarsOnWin and deployedShipsCountSubmarines, the first map star evaluated (local_allstars.go, local_deployedships.go)"},
		{"collab_boss_rush.json", nil, "collabBossRushSettings, the first collaboration boss rush battle (local_collabbossrush.go)"},
		{"event_pt.json", nil, "eventPTSettings, the first event points of a map battle (local_eventpt.go)"},
		{"event_unlock.json", nil, "gamedata, when the rotation's windows are made (local_eventunlock.go)"},
		{"gm_day.json", nil, "gmDayEnabled, at each \"$ day\" (local_gmday.go)"},
		{"guild_boss.json", nil, "guildBossSettings, the first guild operation boss request (local_guildboss.go)"},
		{"map_waves.json", nil, "mapWavesLayer, the first wave of a map (local_mapwaves.go)"},
		{"npc_trust.json", nil, "npcTrustSettings, the first battle with a companion page open (local_npctrust.go)"},
		{"quests.json", nil, "questSettings, the first mission progress counted (local_questautocomplete.go)"},
	}
}

// The layer comes in through the engine's extension points.
func init() {
	loadExtrasExt = loadLocalFeatures
}
