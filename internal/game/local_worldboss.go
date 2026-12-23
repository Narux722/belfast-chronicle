//go:build !core

package game

// World Boss / META Showdown / META Lab single-player balance (local).
//
// Configured via <data dir>/<region>/server/world_boss.json (off when missing,
// when "enabled": false, or on parse error). Provides:
//   - Infinite summons (no daily coordinate cap; auto-refill coordinates)
//   - Free boss battles & Dossier auto-deploy (0 oil)
//   - Configurable Sync Points multiplier for solo META ship & crystal farming
//   - Bot support on CS_34509 (bots deal damage, appear in SC_34506 damage
//     ranking with real fleets in SC_34520, update RankCount, and push SC_34508)
//   - Automatic season boss rotation fallback after the last official season
//     window expires (or manual season_boss_override)
//   - META Tactical Research battle skill EXP (pushes SC_63316), configurable
//     daily skill switches, and META skill book EXP multiplier.

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	worldBossPlusFile       = "world_boss.json"
	worldBossRanksKey       = "local_world_boss_ranks"
	worldBossBotBase        = 1_150_000_000
	worldBossBotShipBase    = 2_150_000_000
	metaDailySkillExpMax    = 30000
	metaDailySkillExpDouble = 9000
)

type worldBossBotSupportConfig struct {
	Enabled          bool `json:"enabled"`
	MinBots          int  `json:"min_bots"`
	MaxBots          int  `json:"max_bots"`
	DamagePercentMin int  `json:"damage_percent_min"`
	DamagePercentMax int  `json:"damage_percent_max"`
	LeaveHPPercent   int  `json:"leave_hp_percent"`
}

type metaTacticsPlusConfig struct {
	BattleSkillExp         uint32  `json:"battle_skill_exp"`
	UnlimitedDailySkillExp bool    `json:"unlimited_daily_skill_exp"`
	SwitchesPerDay         uint32  `json:"switches_per_day"`
	MetaBookExpMultiplier  float64 `json:"meta_book_exp_multiplier"`
}

type worldBossPlusConfig struct {
	Comment                json.RawMessage           `json:"_comment"`
	Enabled                bool                      `json:"enabled"`
	InfiniteSummons        bool                      `json:"infinite_summons"`
	FreeBattleOil          bool                      `json:"free_battle_oil"`
	SyncPtMultiplier       float64                   `json:"sync_pt_multiplier"`
	SupportCooldownSeconds uint32                    `json:"support_cooldown_seconds"`
	SeasonBossOverride     uint32                    `json:"season_boss_override"`
	SeasonRotationDays     int64                     `json:"season_rotation_days"`
	// true takes the bots that own and fight bosses from the census
	// (bot_census.json): the ones seated in the commander's guild answer a
	// request for the guild's support and share their bosses with the guild,
	// the others are the world's
	Census bool `json:"census"`
	BotSupport             worldBossBotSupportConfig `json:"bot_support"`
	MetaTactics            metaTacticsPlusConfig     `json:"meta_tactics"`
	BotBosses              worldBossBotBossesConfig  `json:"bot_bosses"` // other commanders' bosses (local_worldbossbots.go)
}

// worldBossBotRank is one bot's contribution to a commander's active boss.
type worldBossBotRank struct {
	ID         uint32 `json:"id"`
	Name       string `json:"name"`
	Damage     uint32 `json:"damage"`
	FleetIndex int    `json:"fleet_index"`
}

var worldBossPlus worldBossPlusConfig

// worldBossSeasons are the seasonal bosses' windows in the client's own table:
// a rule of table_overrides.json may keep the last season open past its end,
// and the rotation starts at that end all the same.
var worldBossSeasons map[uint32]gamedata.Window

func readWorldBossSeasons() error {
	rows, err := gamedata.ClientRows("world_joint_boss_template")
	if err != nil {
		return err
	}
	worldBossSeasons = map[uint32]gamedata.Window{}
	for id, config := range worldBossTemplates {
		if config.State.Always {
			continue
		}
		season := config.State
		if raw, ok := rows[strconv.FormatUint(uint64(id), 10)]["state"]; ok {
			if err := json.Unmarshal(raw, &season); err != nil {
				return fmt.Errorf("world_joint_boss_template %d: %w", id, err)
			}
		}
		worldBossSeasons[id] = season
	}
	return nil
}

var worldBossFallbackBotNames = []string{
	"Enterprise", "Belfast", "Bismarck", "Shinano", "New Jersey",
	"Musashi", "Helena", "Friedrich", "Akagi", "Richelieu",
	"Nagato", "Vanguard", "Implacable", "Kearsarge", "Plymouth",
}

// fallbackBotShipTemplates are valid ownable max-limit-break templates used
// if exerciseBotList is empty when inspecting a support bot's formation.
var fallbackBotShipTemplates = []uint32{107064, 105174, 307084, 102054, 202124, 302214}

func loadWorldBossPlus() error {
	worldBossPlus = worldBossPlusConfig{}
	raw, err := gamedata.ServerFile(worldBossPlusFile)
	if err != nil {
		logger.LogEvent("WorldBossPlus", "Load", "ignoring "+worldBossPlusFile+": "+err.Error(), logger.LOG_LEVEL_WARN)
		return nil
	}
	if raw == nil {
		return nil
	}
	var cfg worldBossPlusConfig
	if err := gamedata.DecodeStrict(raw, &cfg); err != nil {
		logger.LogEvent("WorldBossPlus", "Load", "ignoring "+worldBossPlusFile+": "+err.Error(), logger.LOG_LEVEL_WARN)
		return nil
	}
	if !cfg.Enabled {
		return nil
	}
	if cfg.SyncPtMultiplier <= 0 {
		cfg.SyncPtMultiplier = 1.0
	}
	if cfg.BotSupport.MinBots < 0 {
		cfg.BotSupport.MinBots = 0
	}
	if cfg.BotSupport.MaxBots < cfg.BotSupport.MinBots {
		cfg.BotSupport.MaxBots = cfg.BotSupport.MinBots
	}
	if cfg.BotSupport.DamagePercentMin < 1 {
		cfg.BotSupport.DamagePercentMin = 10
	}
	if cfg.BotSupport.DamagePercentMax < cfg.BotSupport.DamagePercentMin {
		cfg.BotSupport.DamagePercentMax = cfg.BotSupport.DamagePercentMin
	}
	if cfg.BotSupport.LeaveHPPercent < 0 {
		cfg.BotSupport.LeaveHPPercent = 0
	}
	if cfg.BotSupport.LeaveHPPercent > 99 {
		cfg.BotSupport.LeaveHPPercent = 99
	}
	if cfg.MetaTactics.MetaBookExpMultiplier <= 0 {
		cfg.MetaTactics.MetaBookExpMultiplier = 1.0
	}
	if err := readWorldBossSeasons(); err != nil {
		return err
	}
	worldBossPlus = cfg
	logger.LogEvent("WorldBossPlus", "Load", "single-player World Boss / META balance enabled", logger.LOG_LEVEL_INFO)
	warnWorldBossSeasons(time.Now())
	return nil
}

func worldBossInfiniteSummons() bool {
	return worldBossPlus.Enabled && worldBossPlus.InfiniteSummons
}

func worldBossFreeOil() bool {
	return worldBossPlus.Enabled && worldBossPlus.FreeBattleOil
}

func worldBossSyncPt(level uint32) uint32 {
	base := worldBossKillPt(level)
	if !worldBossPlus.Enabled || worldBossPlus.SyncPtMultiplier <= 1.0 {
		return base
	}
	scaled := uint32(math.Round(float64(base) * worldBossPlus.SyncPtMultiplier))
	return max(scaled, base)
}

func worldBossSupportCooldown() uint32 {
	if worldBossPlus.Enabled && worldBossPlus.SupportCooldownSeconds > 0 {
		return worldBossPlus.SupportCooldownSeconds
	}
	return worldBossSupportTime
}

// worldBossSeasonResolved applies season_boss_override or automatic rotation
// among non-archived seasonal bosses once all official season windows expire.
func worldBossSeasonResolved(now time.Time, open uint32) uint32 {
	if !worldBossPlus.Enabled {
		return open
	}
	if id := worldBossPlus.SeasonBossOverride; id != 0 {
		if _, ok := worldBossTemplates[id]; ok {
			return id
		}
	}
	// one a rule keeps open past its end gives way to the rotation
	season, official := worldBossSeasons[open]
	if _, rotates := worldBossRotation(); open != 0 && (!official || !rotates || season.Open(now)) {
		return open
	}
	seasonal := make([]uint32, 0, len(worldBossTemplates))
	for id, cfg := range worldBossTemplates {
		if !cfg.State.Always {
			seasonal = append(seasonal, id)
		}
	}
	if len(seasonal) == 0 {
		return 0
	}
	slices.Sort(seasonal)
	if rotation, ok := worldBossRotation(); ok {
		return rotation.at(now)
	}
	return seasonal[len(seasonal)-1]
}

// worldBossSeasonRotation is the seasonal bosses' rotation after the last
// official season (local, 2026-11-30): from epoch (the second after the
// last official window ends) every period seconds the next boss of order,
// which starts with the last official season's boss, so its official
// window and its first turn are one span (the game reads one window a boss:
// clientsync.go worldBossClientSeasons). Before 2026-11-30 the turns were
// counted from 1970, and the last official boss's next turn left the game
// without a season for two weeks.
type worldBossSeasonRotation struct {
	epoch, period int64
	order         []uint32
}

// worldBossRotation is the rotation of season_rotation_days, false when off.
func worldBossRotation() (worldBossSeasonRotation, bool) {
	if !worldBossPlus.Enabled || worldBossPlus.SeasonRotationDays <= 0 || worldBossPlus.SeasonBossOverride != 0 {
		return worldBossSeasonRotation{}, false
	}
	var seasonal []uint32
	for id, cfg := range worldBossTemplates {
		if !cfg.State.Always {
			seasonal = append(seasonal, id)
		}
	}
	if len(seasonal) == 0 {
		return worldBossSeasonRotation{}, false
	}
	slices.Sort(seasonal)
	last := seasonal[len(seasonal)-1]
	var lastEnd time.Time
	for _, id := range seasonal {
		if end := worldBossSeasons[id].End; end.After(lastEnd) {
			lastEnd, last = end, id
		}
	}
	start := slices.Index(seasonal, last)
	order := append(slices.Clone(seasonal[start:]), seasonal[:start]...)
	epoch := lastEnd.Unix() + 1
	if lastEnd.IsZero() {
		epoch = 0
	}
	return worldBossSeasonRotation{epoch: epoch, period: worldBossPlus.SeasonRotationDays * 86400, order: order}, true
}

// at is the boss of the turn running at now (the first one before epoch).
func (r worldBossSeasonRotation) at(now time.Time) uint32 {
	turn := max(now.Unix()-r.epoch, 0) / r.period
	return r.order[turn%int64(len(r.order))]
}

// turn is boss's next turn that has not ended by now: its start and end.
func (r worldBossSeasonRotation) turn(boss uint32, now time.Time) (time.Time, time.Time, bool) {
	i := int64(slices.Index(r.order, boss))
	if i < 0 {
		return time.Time{}, time.Time{}, false
	}
	n := int64(len(r.order))
	k := i
	if elapsed := now.Unix() - r.epoch; elapsed > 0 {
		k = elapsed/r.period/n*n + i
		if r.epoch+(k+1)*r.period-1 < now.Unix() {
			k += n
		}
	}
	return time.Unix(r.epoch+k*r.period, 0), time.Unix(r.epoch+(k+1)*r.period-1, 0), true
}

// loadAllWorldBossBotRanks reads the persisted per-commander bot damage ranks.
func loadAllWorldBossBotRanks(ctx context.Context, queries *db.Queries) (map[uint32][]worldBossBotRank, error) {
	raw, err := queries.GetLocalSetting(ctx, worldBossRanksKey)
	if errors.Is(err, sql.ErrNoRows) || len(raw) == 0 {
		return map[uint32][]worldBossBotRank{}, nil
	}
	if err != nil {
		return nil, err
	}
	var all map[uint32][]worldBossBotRank
	if err := json.Unmarshal(raw, &all); err != nil || all == nil {
		return map[uint32][]worldBossBotRank{}, nil
	}
	return all, nil
}

func loadWorldBossBotRanks(ctx context.Context, queries *db.Queries, commanderID uint32) ([]worldBossBotRank, error) {
	if !worldBossPlus.Enabled {
		return nil, nil
	}
	all, err := loadAllWorldBossBotRanks(ctx, queries)
	if err != nil {
		return nil, err
	}
	return all[commanderID], nil
}

func saveWorldBossBotRanks(ctx context.Context, queries *db.Queries, commanderID uint32, ranks []worldBossBotRank) error {
	all, err := loadAllWorldBossBotRanks(ctx, queries)
	if err != nil {
		return err
	}
	if len(ranks) == 0 {
		delete(all, commanderID)
	} else {
		all[commanderID] = ranks
	}
	raw, err := json.Marshal(all)
	if err != nil {
		return err
	}
	return queries.SetLocalSetting(ctx, worldBossRanksKey, raw)
}

func clearWorldBossBotRanks(ctx context.Context, queries *db.Queries, commanderID uint32) error {
	if !worldBossPlus.Enabled {
		return nil
	}
	return saveWorldBossBotRanks(ctx, queries, commanderID, nil)
}

// worldBossBot is a bot that owns or fights a META boss.
type worldBossBot struct {
	id   uint32 // as a boss's ranking names it
	name string
	// the census's bot number with the census, else exerciseBotList's index
	fleetIndex int
	level      uint32
}

// worldBossCensus is the census when world_boss.json takes its bots from it.
func worldBossCensus() *census {
	if !worldBossPlus.Census {
		return nil
	}
	return botCensus()
}

// worldBossBotPool are the bots of the world that can own or fight a boss:
// the census's bots that are not the commander's guild's, else the exercise
// bots, else made-up names.
func worldBossBotPool() []worldBossBot {
	var pool []worldBossBot
	if census := worldBossCensus(); census != nil {
		for _, bot := range census.bots {
			if bot.seat == 0 || bot.guild != census.home {
				pool = append(pool, worldBossBot{id: worldBossBotBase + bot.n, name: bot.name, fleetIndex: int(bot.n), level: bot.level})
			}
		}
		return pool
	}
	for i, eb := range exerciseBotList {
		if eb != nil && eb.name != "" {
			pool = append(pool, worldBossBot{id: uint32(worldBossBotBase + i + 1), name: eb.name, fleetIndex: i, level: eb.level})
		}
	}
	if len(pool) > 0 {
		return pool
	}
	for i, name := range worldBossFallbackBotNames {
		pool = append(pool, worldBossBot{id: uint32(worldBossBotBase + i + 1), name: name, fleetIndex: i, level: 120})
	}
	return pool
}

// worldBossGuildBots are the bot members of the commander's guild that can
// own or fight a boss, under their member ids (the game takes a boss whose
// owner is a member of its guild as the guild's). None without the census.
func worldBossGuildBots() []worldBossBot {
	census := worldBossCensus()
	if census == nil {
		return nil
	}
	seats := census.homeBots()
	var pool []worldBossBot
	for _, member := range guildBotsNow() {
		bot := worldBossBot{id: member.id(), name: member.Name, level: member.Level}
		if seated := seats[member.Slot]; seated != nil && member.Gen == 0 {
			bot.fleetIndex = int(seated.n)
		}
		pool = append(pool, bot)
	}
	return pool
}

// applyWorldBossBotSupport runs when the commander requests support (CS_34509):
// 2..4 bots attack the active boss, reducing its HP and recording their damage
// in the boss's ranking without inflating the commander's personal BossDamage.
func applyWorldBossBotSupport(ctx context.Context, queries *db.Queries, boss *worldBoss) ([]worldBossBotRank, error) {
	if !worldBossPlus.Enabled || !worldBossPlus.BotSupport.Enabled || boss.BossHp == 0 {
		return loadWorldBossBotRanks(ctx, queries, boss.CommanderID)
	}
	ranks, err := loadWorldBossBotRanks(ctx, queries, boss.CommanderID)
	if err != nil {
		return nil, err
	}
	cfg := worldBossPlus.BotSupport
	n := cfg.MinBots
	if cfg.MaxBots > cfg.MinBots {
		n += rand.IntN(cfg.MaxBots - cfg.MinBots + 1)
	}
	if n <= 0 {
		return ranks, nil
	}

	maxHP := worldBossLevel(boss.BossTemplateID, boss.BossLv).HP
	floorHP := uint32(uint64(maxHP) * uint64(cfg.LeaveHPPercent) / 100)
	pool := worldBossBotPool()
	if worldBossCensus() != nil {
		// who was asked: the request just set that cooldown, the latest of
		// the three. The guild's bots answer for the guild, the world's for
		// the world; there are no friends to answer
		switch max(boss.FriendSupport, boss.GuildSupport, boss.WorldSupport) {
		case boss.GuildSupport:
			pool = worldBossGuildBots()
		case boss.WorldSupport:
		default:
			pool = nil
		}
	}
	perm := rand.Perm(len(pool))

	byID := make(map[uint32]int, len(ranks))
	for i, r := range ranks {
		byID[r.ID] = i
	}

	for i := 0; i < n && i < len(perm); i++ {
		if boss.BossHp <= floorHP {
			break
		}
		pick := pool[perm[i]]
		botID := pick.id
		pct := cfg.DamagePercentMin
		if cfg.DamagePercentMax > cfg.DamagePercentMin {
			pct += rand.IntN(cfg.DamagePercentMax - cfg.DamagePercentMin + 1)
		}
		dmg := uint32(uint64(maxHP) * uint64(pct) / 100)
		if dmg == 0 {
			dmg = 1
		}
		avail := boss.BossHp - floorHP
		if dmg > avail {
			dmg = avail
		}
		if dmg == 0 {
			break
		}
		boss.BossHp -= dmg
		if boss.BossHp == 0 && boss.BossTemplateID == boss.SelfBossTemplateID && !archivedWorldBoss(boss.BossTemplateID) {
			boss.SelfBossLv = min(boss.SelfBossLv+1, worldBossMaxLevel)
		}
		if idx, ok := byID[botID]; ok {
			ranks[idx].Damage += dmg
		} else {
			byID[botID] = len(ranks)
			ranks = append(ranks, worldBossBotRank{
				ID:         botID,
				Name:       pick.name,
				Damage:     dmg,
				FleetIndex: pick.fleetIndex,
			})
		}
	}

	if err := saveWorldBossBotRanks(ctx, queries, boss.CommanderID, ranks); err != nil {
		return nil, err
	}
	return ranks, nil
}

// worldBossBotFormation builds the SHIPINFO fleet shown if the player inspects
// a support bot in the damage ranking (CS_34519).
func worldBossBotFormation(bot worldBossBotRank) []*protobuf.SHIPINFO {
	if census := worldBossCensus(); census != nil {
		if owner := census.byNumber[uint32(max(bot.FleetIndex, 0))]; owner != nil {
			vanguard, main := owner.fleets[0].shipsFor(censusRivalOffset + owner.n)
			return slices.Concat(main, vanguard)
		}
	}
	if bot.FleetIndex >= 0 && bot.FleetIndex < len(exerciseBotList) {
		eb := exerciseBotList[bot.FleetIndex]
		if eb != nil && (len(eb.main) > 0 || len(eb.vanguard) > 0) {
			out := make([]*protobuf.SHIPINFO, 0, len(eb.main)+len(eb.vanguard))
			for _, s := range eb.main {
				out = append(out, proto.Clone(s).(*protobuf.SHIPINFO))
			}
			for _, s := range eb.vanguard {
				out = append(out, proto.Clone(s).(*protobuf.SHIPINFO))
			}
			return out
		}
	}
	out := make([]*protobuf.SHIPINFO, 0, len(fallbackBotShipTemplates))
	for i, tpl := range fallbackBotShipTemplates {
		if _, ok := ownableShips[tpl]; !ok {
			continue
		}
		ship := db.Ship{
			ID:         uint32(worldBossBotShipBase) + (bot.ID-worldBossBotBase)*10 + uint32(i+1),
			TemplateID: tpl,
			Level:      120,
			MaxLevel:   120,
			Energy:     150,
			Intimacy:   10000,
		}
		out = append(out, fullShipInfo(ship, nil, nil))
	}
	return out
}

// metaTacticsSwitchesPerDay returns the daily skill-switch cap for META ships.
func metaTacticsSwitchesPerDay() uint32 {
	if worldBossPlus.Enabled && worldBossPlus.MetaTactics.SwitchesPerDay > 0 {
		return worldBossPlus.MetaTactics.SwitchesPerDay
	}
	return metaSwitchesPerDay
}

// metaBookExp scales a META skill book's EXP by meta_book_exp_multiplier.
func metaBookExp(base uint32) uint32 {
	if !worldBossPlus.Enabled || worldBossPlus.MetaTactics.MetaBookExpMultiplier <= 1.0 {
		return base
	}
	return max(uint32(math.Round(float64(base)*worldBossPlus.MetaTactics.MetaBookExpMultiplier)), base)
}

// awardMetaBattleSkillExp grants META Tactical Research skill EXP to any META
// ships in shipIDs that are actively studying an unlocked skill below max level,
// returning the SKILL_INFO entries to push via SC_63316.
func (tx *Tx) awardMetaBattleSkillExp(shipIDs []uint32, now time.Time) ([]*protobuf.SKILL_INFO, error) {
	if !worldBossPlus.Enabled || worldBossPlus.MetaTactics.BattleSkillExp == 0 || len(shipIDs) == 0 {
		return nil, nil
	}
	day := metaDay(now)
	tactics, err := tx.loadMetaTactics(shipIDs, day)
	if err != nil {
		return nil, err
	}
	var updates []*protobuf.SKILL_INFO
	for _, t := range tactics {
		skill := t.state.SkillID
		if skill == 0 || !t.isResearchSkill(skill) {
			continue
		}
		level := t.skillLevel(skill)
		top := metaSkillMaxLevel(skill)
		if level == 0 || level >= top {
			continue
		}
		add := worldBossPlus.MetaTactics.BattleSkillExp
		if !worldBossPlus.MetaTactics.UnlimitedDailySkillExp {
			if t.state.DayExp >= metaDailySkillExpMax {
				continue
			}
			add = min(add, metaDailySkillExpMax-t.state.DayExp)
		}
		if add == 0 {
			continue
		}
		exp := add
		for _, s := range t.skills {
			if s.SkillID == skill {
				exp += s.Exp
			}
		}
		for level < top {
			task, ok := metaSkillTasksByLevel[skill][level]
			if !ok || exp < task.NeedExp {
				break
			}
			exp -= task.NeedExp
			level++
		}
		if level >= top {
			exp = 0
		}
		t.state.DayExp += add
		if t.state.DoubleExp < metaDailySkillExpDouble {
			t.state.DoubleExp = min(t.state.DoubleExp+add, metaDailySkillExpDouble)
		}
		if err := tx.SetShipSkillExp(tx.ctx, db.SetShipSkillExpParams{
			Level:   level,
			Exp:     exp,
			ShipID:  t.ship.ID,
			SkillID: skill,
		}); err != nil {
			return nil, err
		}
		if err := tx.saveMetaTactics(t.state); err != nil {
			return nil, err
		}
		updates = append(updates, &protobuf.SKILL_INFO{
			ShipId:     proto.Uint32(t.ship.ID),
			SkillId:    proto.Uint32(skill),
			SkillLevel: proto.Uint32(level),
			SkillExp:   proto.Uint32(exp),
			DayExp:     proto.Uint32(t.state.DayExp),
			AddExp:     proto.Uint32(add),
		})
	}
	return updates, nil
}

// localBossInfo is the commander's boss as the client reads it (info's
// hook). It used to send fight_count 0 for the free battle oil, but the
// client locks the Dossier auto-deploy with no fight counted
// (WorldBossConst.GetAutoBattleState) and the free oil already comes from
// joint_boss_oil_consume in zeros (local_clientsync.go): the real count
// goes.
func localBossInfo(info *protobuf.WORLDBOSS_INFO_P34) *protobuf.WORLDBOSS_INFO_P34 {
	return info
}

// localBossInfoWithBots is the boss's info with its support bots counted in
// rank_count (handleWorldBoss' hook).
func localBossInfoWithBots(ctx context.Context, queries *db.Queries, boss *worldBoss) (*protobuf.WORLDBOSS_INFO_P34, error) {
	botRanks, err := loadWorldBossBotRanks(ctx, queries, boss.CommanderID)
	if err != nil {
		return nil, err
	}
	info := boss.info()
	info.RankCount = proto.Uint32(1 + uint32(len(botRanks)))
	return info, nil
}

// localFillSummons keeps the coordinates full with infinite summons
// (handleWorldBoss' hook): both tickets brought up to their capacity, and
// the day's gains shown as none (the client caps them).
func localFillSummons(ctx context.Context, queries *db.Queries, boss *worldBoss) error {
	if !worldBossInfiniteSummons() {
		return nil
	}
	changed := false
	if boss.SummonPt < worldBossCurrent.capacity {
		boss.SummonPt, changed = worldBossCurrent.capacity, true
	}
	if boss.SummonPtOld < worldBossPast.capacity {
		boss.SummonPtOld, changed = worldBossPast.capacity, true
	}
	if changed {
		if err := boss.save(ctx, queries); err != nil {
			return err
		}
	}
	// only what the client is told: the saved counts stay
	boss.SummonPtDailyAcc, boss.SummonPtOldDailyAcc = 0, 0
	return nil
}

// localSummonsToSpend is a ticket's coordinates before a summon spends them
// (handleActiveWorldBoss' hook): with infinite summons enough for the
// summon to leave them full.
func localSummonsToSpend(pt uint32, ticket worldBossTicket) uint32 {
	if worldBossInfiniteSummons() {
		return ticket.capacity + ticket.consume
	}
	return pt
}

// localWithBotRanks is the boss's damage ranking with its support bots,
// best first (handleWorldBossRank's hook).
func localWithBotRanks(ctx context.Context, queries *db.Queries, commanderID uint32, list []*protobuf.WORLDBOSS_RANK_P34) ([]*protobuf.WORLDBOSS_RANK_P34, error) {
	botRanks, err := loadWorldBossBotRanks(ctx, queries, commanderID)
	if err != nil {
		return nil, err
	}
	for _, br := range botRanks {
		list = append(list, &protobuf.WORLDBOSS_RANK_P34{
			Id:     proto.Uint32(br.ID),
			Name:   proto.String(br.Name),
			Damage: proto.Uint32(br.Damage),
		})
	}
	slices.SortStableFunc(list, func(a, b *protobuf.WORLDBOSS_RANK_P34) int {
		return cmp.Compare(b.GetDamage(), a.GetDamage())
	})
	return list, nil
}

// localBotSupport is what asking for support does besides (the support's
// hook): the support bots attack the boss (applyWorldBossBotSupport); it
// returns the boss's info with them counted, and SC_34508 with its new hp
// when they hurt it.
func localBotSupport(ctx context.Context, queries *db.Queries, boss *worldBoss) (*protobuf.WORLDBOSS_INFO_P34, *protobuf.SC_34508, error) {
	hpBefore := boss.BossHp
	botRanks, err := applyWorldBossBotSupport(ctx, queries, boss)
	if err != nil {
		return nil, nil, err
	}
	info := boss.info()
	info.RankCount = proto.Uint32(1 + uint32(len(botRanks)))
	var attacked *protobuf.SC_34508
	if boss.BossHp < hpBefore {
		attacked = &protobuf.SC_34508{BossId: proto.Uint32(boss.CommanderID), Hp: proto.Uint32(boss.BossHp)}
	}
	return info, attacked, nil
}

// localPushBotAttack pushes the support bots' attack after the support's
// push (err is that push's).
func localPushBotAttack(client *connection.Client, attacked *protobuf.SC_34508, err error) error {
	if err != nil || attacked == nil {
		return err
	}
	return client.PushAfterReply(attacked)
}

// localCacheRankCounts counts the support bots in the commander's boss's
// rank_count (handleCacheBossHP's hook).
func localCacheRankCounts(ctx context.Context, queries *db.Queries, commanderID uint32, list []*protobuf.WORLDBOSS_SIMPLE) error {
	for _, entry := range list {
		if entry.GetId() != commanderID {
			continue
		}
		botRanks, err := loadWorldBossBotRanks(ctx, queries, commanderID)
		if err != nil {
			return err
		}
		entry.RankCount = proto.Uint32(1 + uint32(len(botRanks)))
	}
	return nil
}

// localBotFormation answers CS_34519 for a support bot of the commander's
// boss (handleWorldBossFormation's hook): its fleet, refused when it isn't
// one of the boss's bots. It tells whether it answered.
func (game *Game) localBotFormation(ctx context.Context, client *connection.Client, req *protobuf.CS_34519) (bool, error) {
	if handled, err := localBotBossFormation(ctx, game.DB.Queries, client, req); handled { // a bot boss's ranking (local_worldbossbots.go)
		return true, err
	}
	if req.GetBossId() != client.CommanderID || req.GetUserId() == client.CommanderID {
		return false, nil
	}
	botRanks, err := loadWorldBossBotRanks(ctx, game.DB.Queries, client.CommanderID)
	if err != nil {
		return true, err
	}
	for _, br := range botRanks {
		if br.ID == req.GetUserId() {
			return true, client.Send(&protobuf.SC_34520{Result: result(nil), ShipList: worldBossBotFormation(br)})
		}
	}
	return true, client.Send(&protobuf.SC_34520{Result: result(errRefused)})
}

// localAfterMetaBattle gives the Tactical Research EXP of a META Showdown
// battle (finishWorldBoss' hook) once its damage is recorded (err is
// that's): the META ships studying get battle_skill_exp, to push behind
// the reply (localPushMetaSkills).
func localAfterMetaBattle(tx *Tx, updates *[]*protobuf.SKILL_INFO, ships []uint32, now time.Time, err error) error {
	if err != nil {
		return err
	}
	*updates, err = tx.awardMetaBattleSkillExp(ships, now)
	return err
}

// localMetaBattleExp is localAfterMetaBattle for any battle's ships
// (handleFinishStage's hook).
func localMetaBattleExp(tx *Tx, updates *[]*protobuf.SKILL_INFO, ships []db.Ship) error {
	ids := make([]uint32, 0, len(ships))
	for _, ship := range ships {
		ids = append(ids, ship.ID)
	}
	got, err := tx.awardMetaBattleSkillExp(ids, time.Now())
	if err == nil && len(got) > 0 {
		*updates = got
	}
	return err
}

// localPushMetaSkills pushes the Tactical Research skills a battle
// advanced (SC_63316).
func localPushMetaSkills(client *connection.Client, updates []*protobuf.SKILL_INFO) error {
	if len(updates) == 0 {
		return nil
	}
	return client.PushAfterReply(&protobuf.SC_63316{SkillInfoList: updates})
}

// localAutoBattleOil is the Dossier auto-deploy's battles and oil
// (handleWorldBossAutoBattle's hook): no oil with free battle oil.
func localAutoBattleOil(battles, oil uint32) (uint32, uint32) {
	if worldBossFreeOil() {
		return battles, 0
	}
	return battles, oil
}

// warnWorldBossSeasons warns when the seasons' windows the client gets
// end within two weeks: each boss row holds one window,
// so the rotation's run out unless the client's tables are made again.
func warnWorldBossSeasons(now time.Time) {
	last := time.Time{}
	rotation, ok := worldBossRotation()
	if !ok {
		return
	}
	for _, bid := range rotation.order {
		if _, end, ok := rotation.turn(bid, now); ok && end.After(last) {
			last = end
		}
	}
	if !last.IsZero() && last.Sub(now) < 14*24*time.Hour {
		logger.LogEvent("WorldBossPlus", "Seasons", "the META Showdown windows the client has end on "+last.Format("2006-01-02")+": make the client's tables again before then", logger.LOG_LEVEL_WARN)
	}
}

// The layer comes in through the engine's extension points.
func init() {
	metaBattleExpExt = localMetaBattleExp
	pushMetaSkillsExt = localPushMetaSkills
	metaSwitchesPerDayExt = metaTacticsSwitchesPerDay
	metaBookExpExt = metaBookExp
	bossInfoExt = localBossInfo
	bossInfiniteSummonsExt = worldBossInfiniteSummons
	fillSummonsExt = localFillSummons
	selfBossInfoExt = localBossInfoWithBots
	summonsToSpendExt = localSummonsToSpend
	clearBossRanksExt = clearWorldBossBotRanks
	bossRankListExt = localWithBotRanks
	supportCooldownExt = worldBossSupportCooldown
	bossSupportExt = localBotSupport
	pushBossAttackExt = localPushBotAttack
	bossSyncPtExt = worldBossSyncPt
	rankCountsExt = localCacheRankCounts
	bossFormationExt = (*Game).localBotFormation
	bossFreeOilExt = worldBossFreeOil
	afterMetaBattleExt = localAfterMetaBattle
	autoBattleOilExt = localAutoBattleOil
	bossSeasonExt = worldBossSeasonResolved
}
