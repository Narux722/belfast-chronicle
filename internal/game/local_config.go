//go:build !core

package game

// Los JSON de la capa: cada
// función nuestra tiene su archivo en data\<región>\server\ con su
// interruptor. loadLocalFeatures los lee al arrancar, después de las tablas
// del motor (algunos se comprueban contra ellas: los bots de ejercicios).
// Un archivo con un error ya no frena el arranque: se
// registra y esa función queda apagada (cada cargador la apaga antes de leer).

import (
	"fmt"

	"github.com/ggmolly/belfast/internal/logger"
)

// loadLocalFeatures lee los JSON de la capa una vez que las tablas cargaron
// (tables es el error de esa carga: si falló, no lee nada y lo devuelve).
func loadLocalFeatures(tables error) error {
	if tables != nil {
		return tables
	}
	for _, feature := range []struct {
		name string
		load func() error // nil: lo lee otro (ver readBy)
		// readBy es quién lo lee cuando no es este cargador: una función
		// la primera vez que se usa (sync.OnceValue) u otro paquete
		readBy string
	}{
		{"fast_timers.json", loadFastTimers, ""},
		{"infinite_resources.json", loadInfiniteResources, ""},
		{"free_packs.json", loadFreePacks, ""}, // con pay_data_display.json
		{"auto_lock.json", loadAutoLock, ""},
		{"blueprint_tasks.json", loadBlueprintTasks, ""},
		{"shop_refresh.json", loadShopRefresh, ""},
		{"daily_tasks.json", loadDailyTasks, ""},
		{"street_shop.json", loadStreetShop, ""},
		{"guild_shop.json", loadGuildShopPlus, ""},
		{"guild_bots.json", loadGuildBots, ""},
		{"exercise_bots.json", loadExerciseBots, ""},
		{"ship_enhance.json", loadShipEnhance, ""},
		{"skip_chapter_stories.json", loadSkipChapterStories, ""},
		{"world_boss.json", loadWorldBossPlus, ""},
		{"research_redesign.json", loadResearchPlus, ""},
		{"research_catchup_activity.json", loadCatchupActivity, ""},
		{"map_quotas.json", loadMapQuotas, ""},
		{"world_hazards.json", loadWorldHazards, ""},
		{"specialized_cores.json", loadSpecializedCores, ""},
		{"handbook_redesign.json", loadHandbookPlus, ""},
		{"daily_raids.json", loadDailyRaidsPlus, ""},
		{"dorm_plus.json", loadDormPlus, ""},
		{"build_rates.json", nil, "buildRateTargets, en la primera construcción"},
		{"drop_rates.json", nil, "dropRates, en la primera batalla"},
		{"exp_rates.json", nil, "expRates, en la primera batalla"},
		{"extra_packs.json", nil, "extraPacks, en el primer \"$ pack\" o al entrar"},
		{"world_loot.json", nil, "worldLootPlus, en el primer loot de Sirena"},
		{"shop_scheme.json", nil, "shopScheme, abajo"},
		{"pay_data_display.json", nil, "loadFreePacks y shopScheme (los packs de pago)"},
		{"event_rotation.json", nil, "gamedata (al cargar las tablas) y belfast events"},
		{"table_overrides.json", nil, "gamedata, al cargar cada tabla"},
		{"server_clock.json", nil, "entrypoint, antes de los datos"},
		{"version_pin.json", nil, "gateway, en cada CS_10800"},
		{"local_cdn.json", nil, "gateway, que lo vuelve a leer cuando cambia"},
		{"build_times.local.json", nil, "loadBuildTimes, al cargar los datos (local_buildtimes.go)"},
		{"random_daily_tasks.json", nil, "randomDailySettings, la primera vez que el juego pide las misiones al azar"},
		{"red_packets.json", nil, "redPacketSettings, la primera vez que se abre un sobre rojo común"},
		{"zuma.json", nil, "zumaSettings, la primera ronda del Zuma que da premio (local_zuma.go)"},
		{"single_events.json", nil, "singleEventsPerDay, la primera vez que el juego pide los pedidos del día"},
		{"map_boxes.json", nil, "mapBoxes, la primera vez que un mapa pone cajas (local_mapboxes.go)"},
		{"map_strikes.json", nil, "mapStrikes, el primer misil (local_mapstrikes.go)"},
		{"map_ships.json", nil, "mapShips, la primera nave que se sortea en un mapa (local_mapships.go)"},
		{"chapter_handover.json", nil, "handoverAtMostClient, el primer traspaso que termina (local_handover.go)"},
		{"npc_loans.json", nil, "npcLoansLayer, el primer drop de nave (local_npcloans.go)"},
		{"monopoly.json", nil, "monopolyLayer, la primera tirada del Monopoly (local_monopoly.go)"},
		{"puzzle_connect.json", nil, "puzzleConnectLayer, el primer jefe de campaña (local_puzzleconnect.go)"},
		{"town.json", nil, "townLayer, la primera burbuja o mejora de la posada (local_town.go)"},
		{"mall.json", nil, "mallLayer, los primeros atributos de un Manjuu (local_mall.go)"},
		{"guild_missions.json", nil, "guildMissionsRepeat, la primera misión semanal del gremio completada (local_guildmissions.go)"},
		{"affinity.json", nil, "affinityLayer, la primera afinidad que se gana (local_affinity.go)"},
		{"finished_pages.json", nil, "finishedPagesLayer, la primera lista de actividades al entrar (local_finishedpages.go)"},
	} {
		if feature.load == nil {
			continue
		}
		if err := feature.load(); err != nil {
			logger.WithFields("LocalConfig", logger.FieldValue("file", feature.name)).Warn(fmt.Sprintf("%v: this feature stays off, the server starts without it", err))
		}
	}
	logRotationPacks() // the active rotation's packs, for "$ pack" (local_rotationpacks.go)
	shopScheme()       // the rotation's shop (local_shopscheme.go)
	logMapEvents()     // the "$ mapas" choices (local_mapevents.go)
	return nil
}

// The layer comes in through the engine's extension points.
func init() {
	loadExtrasExt = loadLocalFeatures
}
