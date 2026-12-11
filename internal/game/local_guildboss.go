//go:build !core

package game

// Guild operation boss: more daily fights and monthly joins (local). The
// client told to fetch the operation again when it changes is the engine's
// (guildbossnotice.go).
//
// The client allows guildset operation_daily_boss_count fights a day (1)
// with its own table (GuildConst.MISSION_BOSS_MAX_CNT), against the
// operation's daily_count the server sends (GuildBossMission, set when the
// operation is fetched with CS_61005), raised by itself after each battle
// (ReduceDailyCnt). With data/EN/server/guild_boss.json the server allows
// daily_attempts fights and the game is told the same number through the
// server's tables (clientsync.go); daily_count is the fights done:
//
//	{"enabled": true, "daily_attempts": 10}

import (
	"fmt"
	"sync"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

// guildBossConfig is guild_boss.json, read the first time it's needed
// (zero: everything official).
type guildBossConfig struct {
	attempts       uint32 // daily_attempts, 0 the official count
	unlimitedJoins bool   // unlimited_monthly_joins
	// monthlyJoins: monthly_joins, operations joined a month before an extra
	// one is needed (0: the official guildset efficiency_param_times, 2); the
	// game is told the same cap (clientsync.go)
	monthlyJoins uint32
}

// guildUnlimitedJoins is the monthly joins of unlimited_monthly_joins, for
// the server and the game alike: more operations than a month holds.
const guildUnlimitedJoins = 99

var guildBossSettings = sync.OnceValue(func() guildBossConfig {
	raw, err := gamedata.ServerFile("guild_boss.json")
	if err != nil || raw == nil {
		return guildBossConfig{}
	}
	file := struct {
		Enabled        bool   `json:"enabled"`
		DailyAttempts  uint32 `json:"daily_attempts"`
		UnlimitedJoins bool   `json:"unlimited_monthly_joins"`
		MonthlyJoins   uint32 `json:"monthly_joins"`
		ClientLimit    bool   `json:"client_limit"`
	}{}
	if err := gamedata.DecodeStrict(raw, &file); err != nil {
		logger.WithFields("GuildBoss").Warn(fmt.Sprintf("guild_boss.json: %v (off)", err))
		return guildBossConfig{}
	}
	if !file.Enabled {
		return guildBossConfig{}
	}
	config := guildBossConfig{attempts: min(file.DailyAttempts, 100), unlimitedJoins: file.UnlimitedJoins, monthlyJoins: min(file.MonthlyJoins, 99)}
	if file.ClientLimit {
		// the game is always told the server's numbers now
		logger.WithFields("GuildBoss").Info("client_limit is ignored: the game is told the server's numbers")
	}
	logger.WithFields("GuildBoss").Info(fmt.Sprintf("on: %d guild boss fights a day (0: official), operations joined a month: %d (0: official), without a monthly limit: %v", config.attempts, config.monthlyJoins, config.unlimitedJoins))
	return config
})

// guildBossAttempts is guild_boss.json's daily_attempts (0: the official
// count).
func guildBossAttempts() uint32 { return guildBossSettings().attempts }

// Monthly joins. A member joins guildset efficiency_param_times (2)
// operations a month, then each needs an extra operation
// (handleJoinGuildOperation); the client checks it with its own table
// against the operation's join_times (GuildEvent:IsLimitedJoin, the join
// button and the "n/2" counter). The server and the game share the cap
// (guildClientJoinsCap through the server's tables) and the real join_times;
// unlimited_monthly_joins is a cap of guildUnlimitedJoins.

// guildJoinsCap is how many operations a month are joined before an extra
// operation is needed.
func guildJoinsCap() uint32 {
	if guildBossSettings().unlimitedJoins {
		return guildUnlimitedJoins
	}
	if joins := guildBossSettings().monthlyJoins; joins > 0 {
		return joins
	}
	return guildJoinsPerMonth
}

// guildClientJoinsCap is the monthly joins the game is told
// (guildset efficiency_param_times), 0 when it keeps its own.
func guildClientJoinsCap() uint32 {
	settings := guildBossSettings()
	if settings.unlimitedJoins {
		return guildUnlimitedJoins
	}
	return settings.monthlyJoins
}

// guildBossDailyLimit is how many boss fights a commander has a day.
func guildBossDailyLimit() uint32 {
	if attempts := guildBossAttempts(); attempts > 0 {
		return max(attempts, guildBossDailyCount)
	}
	return guildBossDailyCount
}

// The layer comes in through the engine's extension points.
func init() {
	guildBossDailyLimitExt = guildBossDailyLimit
	guildJoinsCapExt = guildJoinsCap
}
