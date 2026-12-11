//go:build !core

package game

// Daily Raids single-player balance (local).
//
// Configured via <data dir>/<region>/server/daily_raids.json (off when missing,
// when "enabled": false, or on parse error). Provides:
//   - Configurable daily attempts per raid (default 10), reporting client-capped
//     used counts in SC_13201 (and pushing SC_13201 after every battle / quick
//     raid) so the client lets all 10 attempts run seamlessly via Quick Raid
//   - All raids reset daily (turning weekly raids 501/701 into daily)
//   - All raids open every day on the server side
//   - Vanilla loot multiplier + rich configurable per-raid extra drops (T4/T5
//     tech packs, SR/UR gear design plans, PR/DR shipyard blueprints, cognitive
//     arrays, augment cores/stones, skill books, combat data packs, etc.)

import (
	"context"
	"encoding/json"
	"math/rand/v2"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const dailyRaidsPlusFile = "daily_raids.json"

type dailyRaidExtraDrop struct {
	ItemID   uint32   `json:"item_id"`
	PickFrom []uint32 `json:"pick_from"`
	Rolls    uint32   `json:"rolls"`
	Count    uint32   `json:"count"`
}

type dailyRaidRule struct {
	Name       string               `json:"_name"`
	ExtraDrops []dailyRaidExtraDrop `json:"extra_drops"`
}

type dailyRaidsPlusConfig struct {
	Comment               json.RawMessage `json:"_comment"`
	Enabled               bool            `json:"enabled"`
	AttemptsPerDay        uint32          `json:"attempts_per_day"`
	AllDaysOpen           bool            `json:"all_days_open"`
	AllDailyReset         bool            `json:"all_daily_reset"`
	VanillaLootMultiplier uint32          `json:"vanilla_loot_multiplier"`
	// ClientLimit is read and ignored: the game gets the attempts from the
	// server's tables (expedition_daily_template.limit_time), so it shows the
	// real count. An old file that still sets it keeps working.
	ClientLimit uint32                   `json:"client_limit"`
	Raids       map[uint32]dailyRaidRule `json:"raids"`
	// GemsPerBattle: gems every Daily Raid battle gives (local, 2026-11-30,
	// a daily gem income for single player): base on a raid's lowest stage,
	// per_tier more for each higher level of stage
	GemsPerBattle struct {
		Base    uint32 `json:"base"`
		PerTier uint32 `json:"per_tier"`
	} `json:"gems_per_battle"`
	// CommanderExp: a won Daily Raid battle gives the commander the exp of a
	// campaign battle of the stage with the rank obtained (no source
	// for a daily battle; 2026-12-01)
	CommanderExp bool `json:"commander_exp"`
}

// localDailyRaidCommanderExp gives a won Daily Raid battle's commander exp
// with commander_exp on (finishDaily's hook): playerBattleExp, the campaign
// formula with exp_rates.json; off, nothing (the engine gives none).
func localDailyRaidCommanderExp(tx *Tx, reply *protobuf.SC_40004, expedition expeditionTemplate, score, ships uint32) error {
	if !dailyRaidsPlus.Enabled || !dailyRaidsPlus.CommanderExp {
		return nil
	}
	commander, err := tx.GetCommander(tx.ctx, tx.commanderID)
	if err != nil {
		return err
	}
	exp := playerBattleExp(expedition, score, ships, commander.Level)
	if exp == 0 {
		return nil
	}
	reply.PlayerExp = proto.Uint32(exp)
	return addCommanderExp(tx, exp)
}

// dailyRaidGems are the gems a battle on stage gives (gems_per_battle).
func dailyRaidGems(stage *dailyStage) uint32 {
	gems := dailyRaidsPlus.GemsPerBattle
	if !dailyRaidsPlus.Enabled || gems.Base == 0 && gems.PerTier == 0 {
		return 0
	}
	return gems.Base + gems.PerTier*dailyStageTier(stage)
}

// dailyStageTier is how many lower stage levels stage's raid has (0 for its
// lowest stages).
func dailyStageTier(stage *dailyStage) uint32 {
	levels := map[uint32]bool{}
	for _, other := range dailyStages {
		if other.level == stage.level && other.minLvl < stage.minLvl {
			levels[other.minLvl] = true
		}
	}
	return uint32(len(levels))
}

var dailyRaidsPlus dailyRaidsPlusConfig

func loadDailyRaidsPlus() error {
	dailyRaidsPlus = dailyRaidsPlusConfig{}
	raw, err := gamedata.ServerFile(dailyRaidsPlusFile)
	if err != nil {
		logger.LogEvent("DailyRaidsPlus", "Load", "ignoring "+dailyRaidsPlusFile+": "+err.Error(), logger.LOG_LEVEL_WARN)
		return nil
	}
	if raw == nil {
		return nil
	}
	var cfg dailyRaidsPlusConfig
	if err := gamedata.DecodeStrict(raw, &cfg); err != nil {
		logger.LogEvent("DailyRaidsPlus", "Load", "ignoring "+dailyRaidsPlusFile+": "+err.Error(), logger.LOG_LEVEL_WARN)
		return nil
	}
	if !cfg.Enabled {
		return nil
	}
	if cfg.VanillaLootMultiplier == 0 {
		cfg.VanillaLootMultiplier = 1
	}
	if cfg.ClientLimit != 0 {
		logger.LogEvent("DailyRaidsPlus", "Load", "client_limit is ignored: the game gets the attempts from the server's tables", logger.LOG_LEVEL_INFO)
	}
	dailyRaidsPlus = cfg
	logger.LogEvent("DailyRaidsPlus", "Load", "single-player Daily Raids balance enabled", logger.LOG_LEVEL_INFO)
	return nil
}

// dailyRaidLimit returns the effective attempt limit for a raid.
func dailyRaidLimit(level *dailyLevel) uint32 {
	if dailyRaidsPlus.Enabled && dailyRaidsPlus.AttemptsPerDay > 0 && level.limit > 0 {
		return dailyRaidsPlus.AttemptsPerDay
	}
	return level.limit
}

// dailyRaidAllDailyReset reports whether weekly raids reset daily.
func dailyRaidAllDailyReset() bool {
	return dailyRaidsPlus.Enabled && dailyRaidsPlus.AllDailyReset
}

// dailyRaidAllDaysOpen reports whether weekday/period locks are lifted.
func dailyRaidAllDaysOpen() bool {
	return dailyRaidsPlus.Enabled && dailyRaidsPlus.AllDaysOpen
}

// dailyRaidClientLimit is the attempt limit the client shows for a raid: the
// server's own, which reaches the game with the server's tables
// (clientSyncRaidsAndMeta).
func dailyRaidClientLimit(level *dailyLevel) uint32 {
	return dailyRaidLimit(level)
}

// dailyRaidClientReportedUsed maps real attempts used (0..effectiveLimit) into
// the 0..shown range the client expects in SC_13201, so that it shows the real
// attempts left. With the official client (shown = 3) it sees 0 used while at
// least 3 attempts remain and counts down cleanly on the final ones, so all 10
// are playable via Quick Raid. With a patched client (client_limit 10) the real
// count goes out unchanged.
func dailyRaidClientReportedUsed(level *dailyLevel, used uint32) uint32 {
	if !dailyRaidsPlus.Enabled || level.limit == 0 {
		return used
	}
	effective := dailyRaidLimit(level)
	shown := dailyRaidClientLimit(level)
	remaining := effective - min(used, effective)
	return shown - min(remaining, shown)
}

// applyDailyRaidBonusDrops scales vanilla drops by vanilla_loot_multiplier and
// appends the raid's configured extra_drops, merging identical (type, id) items.
func applyDailyRaidBonusDrops(dailyID uint32, drops []*protobuf.DROPINFO) []*protobuf.DROPINFO {
	if !dailyRaidsPlus.Enabled {
		return drops
	}
	if mult := dailyRaidsPlus.VanillaLootMultiplier; mult > 1 {
		for _, d := range drops {
			d.Number = proto.Uint32(d.GetNumber() * mult)
		}
	}
	rule, ok := dailyRaidsPlus.Raids[dailyID]
	if ok {
		for _, entry := range rule.ExtraDrops {
			cnt := max(entry.Count, 1)
			if len(entry.PickFrom) > 0 {
				rolls := max(entry.Rolls, 1)
				for range rolls {
					id := entry.PickFrom[rand.IntN(len(entry.PickFrom))]
					if storableDrop(dropTypeItem, id) {
						drops = append(drops, dropInfo(dropTypeItem, id, cnt))
					}
				}
			} else if entry.ItemID != 0 && storableDrop(dropTypeItem, entry.ItemID) {
				drops = append(drops, dropInfo(dropTypeItem, entry.ItemID, cnt))
			}
		}
	}
	return mergeDailyDrops(drops)
}

// mergeDailyDrops combines duplicate (type, id) drops so the Quick Raid reward
// popup stays compact and clean.
func mergeDailyDrops(drops []*protobuf.DROPINFO) []*protobuf.DROPINFO {
	type key struct{ kind, id uint32 }
	idx := make(map[key]int, len(drops))
	out := make([]*protobuf.DROPINFO, 0, len(drops))
	for _, d := range drops {
		k := key{d.GetType(), d.GetId()}
		if pos, ok := idx[k]; ok {
			out[pos].Number = proto.Uint32(out[pos].GetNumber() + d.GetNumber())
		} else {
			idx[k] = len(out)
			out = append(out, dropInfo(d.GetType(), d.GetId(), d.GetNumber()))
		}
	}
	return out
}

// localDailyDrops is a daily stage's roll with the redesign's loot
// (dailylevels.go roll's hook): vanilla_loot_multiplier and the raid's
// extra_drops, and the gems of gems_per_battle. Off, drops as they are.
func localDailyDrops(stage *dailyStage, drops []*protobuf.DROPINFO) []*protobuf.DROPINFO {
	drops = applyDailyRaidBonusDrops(stage.level.id, drops)
	if gems := dailyRaidGems(stage); gems > 0 {
		drops = mergeDrop(drops, dropTypeResource, ResourceFreeGem, gems)
	}
	return drops
}

// localDailyCounts is SC_13201's count_list (dailyLevelState's hook): with
// the redesign, every raid with a limit and its attempts used as the client
// must see them against its own limit (dailyRaidClientReportedUsed); off,
// the engine's list.
func localDailyCounts(list []*protobuf.EXPEDITION_DAILY_COUNT, counts map[uint32]uint32) []*protobuf.EXPEDITION_DAILY_COUNT {
	if !dailyRaidsPlus.Enabled {
		return list
	}
	var out []*protobuf.EXPEDITION_DAILY_COUNT
	for id, level := range dailyLevels {
		if level.limit == 0 {
			continue
		}
		reported := dailyRaidClientReportedUsed(level, counts[id])
		out = append(out, &protobuf.EXPEDITION_DAILY_COUNT{Id: proto.Uint32(id), Count: proto.Uint32(reported)})
	}
	return out
}

// localSendDailyReply sends a daily battle's reply (finishDaily, the Quick
// Battle) and, with the redesign, the attempts again behind it (SC_13201):
// the client counts them against its own limit.
func (game *Game) localSendDailyReply(client *connection.Client, reply proto.Message, now time.Time) error {
	if err := client.Send(reply); err != nil {
		return err
	}
	if dailyRaidsPlus.Enabled {
		if state, err := dailyLevelState(context.Background(), game.DB.Queries, client.CommanderID, now); err == nil {
			return client.PushAfterReply(state)
		}
	}
	return nil
}

// localDailyQuickSystem tells whether a Quick Battle's system other than
// SYSTEM_ROUTINE is taken: the patched client (daily raid mods) sends
// SYSTEM_SUB_ROUTINE for the raids it opens; the official one only sends
// SYSTEM_ROUTINE (dailiyquickbattlecommand.lua).
func localDailyQuickSystem(system uint32) bool {
	return system == systemSubRoutine
}

// localMergeQuickRewards puts every attempt's drops of a Quick Battle into
// the first QUICK_REWARD (the client counts the attempts with cnt, not the
// list): a Quick Battle x10 showed each attempt's drops apart, 54 to 117
// icons.
func localMergeQuickRewards(list []*protobuf.QUICK_REWARD) []*protobuf.QUICK_REWARD {
	if len(list) == 0 {
		return list
	}
	var all []*protobuf.DROPINFO
	for _, r := range list {
		all = append(all, r.GetDropList()...)
	}
	out := []*protobuf.QUICK_REWARD{{DropList: mergeDailyDrops(all)}}
	for range len(list) - 1 {
		out = append(out, &protobuf.QUICK_REWARD{})
	}
	return out
}

// The layer comes in through the engine's extension points.
func init() {
	dailyRaidDropsExt = localDailyDrops
	dailyRaidsAllDailyExt = dailyRaidAllDailyReset
	dailyRaidsAllDaysExt = dailyRaidAllDaysOpen
	dailyRaidCountsExt = localDailyCounts
	dailyRaidLimitExt = dailyRaidLimit
	dailyRaidCommanderExpExt = localDailyRaidCommanderExp
	dailyRaidReplyExt = (*Game).localSendDailyReply
	dailyQuickSystemExt = localDailyQuickSystem
	dailyQuickRewardsExt = localMergeQuickRewards
}
