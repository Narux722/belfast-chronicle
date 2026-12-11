//go:build !core

package game

// Client-side values of the local features (local, 2026-11-30):
// rows of tables the game reads to
// show, predict or check what a local feature changes in code. Without them
// the game counts with the official values and disagrees with the server:
//
//   - gameset battle_consume_energy / battle_dead_energy: the morale a
//     battle takes, which the game takes off itself at the battle's start
//     (BattleGate*, FinishStageCommand.DeadShipEnergyCosume). With
//     infinite_resources.json's ship_morale the server keeps every ship up,
//     but the game ran its own copy down to 0 and stopped multiple sorties
//     and auto search; it takes 0 now.
//   - technology_data_template condition: with research_redesign.json's
//     auto_complete_conditions the server finishes a project without its
//     task, but the game waits for the task (Technology:finishCondition) and
//     offered no Finish; it sees no condition now.
//   - technology_data_template time, collection_template collect_time and
//     the academy fields' upgrade times: fast_timers.json's durations, which
//     the game shows and counts the research queue with.
//   - ship_data_strengthen attr_exp: ship_enhance.json's multiplier, which
//     the enhance preview and the material auto-pick count with
//     (ShipModLayer:getModExpAdditions, BayProxy:getModRecommendShip).
//   - item_data_statistics usage_arg of the skill books: exp_rates.json's
//     skill_book_exp_multiplier and the lesson's fast time, which the lesson
//     picker shows.
//   - guild_store goods_purchase_limit: guild_shop.json's multiplier (the
//     game showed "50/5").
//   - technology_catchup_template obtain_max / obtain_max_per_ur:
//     research_redesign.json's catch-up cap, past which the game marked the
//     catch-up finished.
//   - expedition_daily_template limit_type / limit_period (daily_raids.json
//     all_daily_reset / all_days_open): the weekly raids 501 and 701 come
//     back every day, and the Emergency Module raid (801) is open, as on the
//     server; the game kept them weekly and hid 801 (its September window).
//   - world_joint_boss_template state (world_boss.json): META Showdown's
//     season. Once the official windows end the server rotates the seasonal
//     bosses every season_rotation_days; the game found none open and closed
//     META Showdown and Dossier. Each seasonal boss gets its next turn of
//     the rotation (one whole round ahead).
//   - gameset curr_boss_ticket / past_joint_boss_ticket (infinite_summons:
//     a summon costs the game nothing, it ran its own count out after two),
//     joint_boss_world_time (the support cooldown), joint_boss_oil_consume
//     (free_battle_oil), meta_skill_exp_max (unlimited_daily_skill_exp: no
//     "EXP full" every battle) and the META skill books' usage_arg
//     (meta_book_exp_multiplier).
//   - guildset operation_daily_boss_count (guild_boss.json daily_attempts
//     with client_limit): the game showed "1/1".
//
// Every value follows its feature's switch: a feature turned off leaves its
// rows as the official ones. They reach the game through `belfast
// client-tables` and a client patched with its output.

import (
	"encoding/json"
	"maps"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// clientSyncRows sets the rows above: set(table, row key, field, value).
func clientSyncRows(set func(table, key, field string, value any)) {
	id := func(n uint32) string { return strconv.FormatUint(uint64(n), 10) }

	if infiniteResources.Enabled && infiniteResources.ShipMorale > 0 {
		set("gameset", "battle_consume_energy", "key_value", 0)
		set("gameset", "battle_dead_energy", "key_value", 0)
	}

	// the gifts' affection times affinity.json's multiplier, which the gift
	// screen adds itself (ShipGiftTools.GetItemIntimacyValue: usage_arg[2])
	if affinityLayer() > 1 {
		gifts, _ := gamedata.Table[struct {
			Usage    string          `json:"usage"`
			UsageArg json.RawMessage `json:"usage_arg"`
		}]("item_data_statistics")
		for _, gid := range slices.Sorted(maps.Keys(gifts)) {
			if arg := gamedata.IDs(gifts[gid].UsageArg); gifts[gid].Usage == usageShipGift && len(arg) >= 2 {
				set("item_data_statistics", id(gid), "usage_arg", []uint32{arg[0], localAffinityGain(arg[1])})
			}
		}
	}

	for _, rid := range slices.Sorted(maps.Keys(researchProjects)) {
		project := researchProjects[rid]
		if project.Condition != 0 && researchAutoCompleteConditions() {
			set("technology_data_template", id(rid), "condition", 0)
		}
		if t := fastTime(timerResearch, project.Time); t != project.Time {
			set("technology_data_template", id(rid), "time", t)
		}
	}

	for _, rid := range slices.Sorted(maps.Keys(commissionConfigs)) {
		if t := commissionConfigs[rid].CollectTime; fastTime(timerCommission, t) != t {
			set("collection_template", id(rid), "collect_time", fastTime(timerCommission, t))
		}
	}

	fieldTables := map[string]string{effectOilFieldLevel: "oilfield_template", effectGoldFieldLevel: "tradingport_template", effectClassFieldLevel: "class_upgrade_template"}
	for _, effect := range slices.Sorted(maps.Keys(fieldTables)) {
		rows := fieldUpgrades[effect].rows
		for _, level := range slices.Sorted(maps.Keys(rows)) {
			if t := rows[level].Time; fastTime64(timerAcademyField, t) != t {
				set(fieldTables[effect], id(level), "time", fastTime64(timerAcademyField, t))
			}
		}
	}

	if shipEnhance.enabled && shipEnhance.multiplier > 1 {
		for _, rid := range slices.Sorted(maps.Keys(strengthens)) {
			base := strengthens[rid].AttrExp
			scaled := make([]uint32, len(base))
			for i, exp := range base {
				scaled[i] = uint32(math.Min(math.Round(float64(exp)*shipEnhance.multiplier), math.MaxUint32))
			}
			if !slices.Equal(base, scaled) {
				set("ship_data_strengthen", id(rid), "attr_exp", scaled)
			}
		}
	}

	for _, rid := range slices.Sorted(maps.Keys(lessonBooks)) {
		book := lessonBooks[rid]
		args := lessonBookArgs[rid]
		changed := slices.Clone(args)
		changed[0], changed[1] = fastTime(timerLesson, book.time), skillBookExp(book.exp)
		if !slices.Equal(args, changed) {
			set("item_data_statistics", id(rid), "usage_arg", changed)
		}
	}

	if guildShopPlus.on && guildShopPlus.multiplier > 1 {
		for _, rid := range slices.Sorted(maps.Keys(guildGoods)) {
			if limit := guildGoods[rid].PurchaseLimit; limit > 0 {
				set("guild_store", id(rid), "goods_purchase_limit", guildGoodsLimit(guildGoods[rid]))
			}
		}
	}

	for _, rid := range slices.Sorted(maps.Keys(researchCatchups)) {
		row := researchCatchups[rid]
		if capped := researchCatchupCap(row.ObtainMax); capped != row.ObtainMax {
			set("technology_catchup_template", id(rid), "obtain_max", capped)
		}
		if capped := researchCatchupCap(row.ObtainMaxPerUR); capped != row.ObtainMaxPerUR {
			set("technology_catchup_template", id(rid), "obtain_max_per_ur", capped)
		}
	}
}

// clientSyncRaidsAndMeta sets the Daily Raids, META Showdown and guild boss
// rows (see clientSyncRows).
func clientSyncRaidsAndMeta(set func(table, key, field string, value any), now time.Time) {
	id := func(n uint32) string { return strconv.FormatUint(uint64(n), 10) }

	for _, rid := range slices.Sorted(maps.Keys(dailyLevels)) {
		level := dailyLevels[rid]
		if level.limitType == dailyResetWeek && dailyRaidAllDailyReset() {
			set("expedition_daily_template", id(rid), "limit_type", dailyResetDay)
		}
		if level.period != nil && level.limit > 0 && dailyRaidAllDaysOpen() {
			set("expedition_daily_template", id(rid), "limit_period", "")
		}
		// the attempts the game shows and counts down, the server's
		if attempts := dailyRaidLimit(level); level.limit > 0 && attempts != level.limit {
			set("expedition_daily_template", id(rid), "limit_time", attempts)
		}
		// the days the game shows it open: all of them when the server opens it
		// every day
		if len(level.weekdays) > 0 && len(level.weekdays) < 7 && dailyRaidAllDaysOpen() {
			set("expedition_daily_template", id(rid), "weekday", []uint32{1, 2, 3, 4, 5, 6, 7})
		}
	}

	if worldBossPlus.Enabled {
		for bid, window := range worldBossClientSeasons(now) {
			set("world_joint_boss_template", id(bid), "state", window)
		}
		if worldBossInfiniteSummons() {
			set("gameset", "curr_boss_ticket", "description", []uint32{0, worldBossCurrent.dailyMax, worldBossCurrent.capacity})
			set("gameset", "past_joint_boss_ticket", "description", []uint32{0, worldBossPast.dailyMax, worldBossPast.capacity})
		}
		if cooldown := worldBossSupportCooldown(); cooldown != worldBossSupportTime {
			set("gameset", "joint_boss_world_time", "key_value", cooldown)
		}
		if worldBossFreeOil() {
			set("gameset", "joint_boss_oil_consume", "description", make([]uint32, len(worldBossOil)))
		}
		// the Dossier auto-deploy's length the client shows and checks
		// (GetArchivesBossAutoBattleMinute, world_no_time_to_auto_battle)
		if auto := fastTime64(timerWorldBossAuto, int64(worldBossAutoTime)); auto != int64(worldBossAutoTime) {
			set("gameset", "past_joint_boss_autofight_time", "key_value", auto)
		}
		if worldBossPlus.MetaTactics.UnlimitedDailySkillExp && worldBossPlus.MetaTactics.BattleSkillExp > 0 {
			set("gameset", "meta_skill_exp_max", "key_value", 999999)
		}
		for _, rid := range slices.Sorted(maps.Keys(metaLessonBooks)) {
			if exp := metaLessonBooks[rid]; metaBookExp(exp) != exp {
				// as text, like the client's row ('100'): MetaQuickTacticsLayer
				// does tonumber(usage_arg), nil on a list
				set("item_data_statistics", id(rid), "usage_arg", id(metaBookExp(exp)))
			}
		}
	}

	if settings := guildBossSettings(); settings.attempts > 0 {
		set("guildset", "operation_daily_boss_count", "key_value", guildBossDailyLimit())
	}
	// local: the zone a modified game shows its clock and day/night in,
	// server_clock.json display_utc_offset_minutes with the server clock on;
	// the game's day keeps utc_offset_minutes
	if raw, err := gamedata.ServerFile("server_clock.json"); err == nil && raw != nil {
		var clock struct {
			Enabled bool `json:"enabled"`
			Display *int `json:"display_utc_offset_minutes"`
		}
		if json.Unmarshal(raw, &clock) == nil && clock.Enabled && clock.Display != nil && *clock.Display >= -12*60 && *clock.Display <= 14*60 {
			set("gameset", "mod_display_utc_offset", "key_value", *clock.Display)
		}
	}
	// local: local_guildboss.go, monthly_joins: the "n/15" join counter
	if joins := guildClientJoinsCap(); joins > 0 {
		set("guildset", "efficiency_param_times", "key_value", joins)
	}
}

// worldBossClientSeasons are the seasonal META bosses' windows that make the
// game (WorldBossConst.GetCurrBossID: the highest id whose state is running)
// find the boss the server runs (currentWorldBoss): each boss's next turn of
// the server's rotation (worldBossRotation), the last official boss's
// joined to its official window, so a whole round (six bosses: 12 weeks)
// needs no new client tables; they are made again then. With
// season_boss_override, that boss has a window around now and the other
// seasonal bosses none.
func worldBossClientSeasons(now time.Time) map[uint32]any {
	var seasonal []uint32
	for bid, cfg := range worldBossTemplates {
		if !cfg.State.Always {
			seasonal = append(seasonal, bid)
		}
	}
	if len(seasonal) == 0 {
		return nil
	}
	slices.Sort(seasonal)
	out := map[uint32]any{}
	if override := worldBossPlus.SeasonBossOverride; override != 0 {
		if _, ok := worldBossTemplates[override]; ok {
			for _, bid := range seasonal {
				out[bid] = "stop"
			}
			out[override] = clientWindow(now.AddDate(-1, 0, 0), now.AddDate(20, 0, 0))
			return out
		}
	}
	rotation, ok := worldBossRotation()
	if !ok {
		return nil
	}
	for _, bid := range rotation.order {
		start, end, ok := rotation.turn(bid, now)
		if !ok {
			continue
		}
		if state := worldBossTemplates[bid].State; bid == rotation.order[0] && start.Unix() == rotation.epoch && !state.Start.IsZero() {
			start = state.Start // the last official season and its first turn: one span
		}
		out[bid] = clientWindow(start, end)
	}
	return out
}

// clientWindow is a table time window [[y,m,d],[h,m,s]] pair in the server's
// zone, as the game reads one (TimeMgr:inTime).
func clientWindow(start, end time.Time) [][][]int {
	part := func(t time.Time) [][]int {
		t = t.In(gamedata.Zone())
		return [][]int{{t.Year(), int(t.Month()), t.Day()}, {t.Hour(), t.Minute(), t.Second()}}
	}
	return [][][]int{part(start), part(end)}
}

// lessonBookArgs is each skill book's whole usage_arg (readLessonBooks keeps
// its first four), for clientSyncRows to change two of them.
var lessonBookArgs map[uint32][]uint32

func readLessonBookArgs(items map[uint32]itemConfig) {
	lessonBookArgs = map[uint32][]uint32{}
	for id, row := range items {
		var args []uint32
		if row.Type == itemTypeLesson && json.Unmarshal(row.UsageArg, &args) == nil && len(args) >= 4 {
			lessonBookArgs[id] = args
		}
	}
}

// The layer comes in through the engine's extension points.
func init() {
	lessonBooksReadExt = readLessonBookArgs
}
