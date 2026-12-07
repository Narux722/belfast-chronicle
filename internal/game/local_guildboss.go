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
// daily_attempts fights, and reports daily_count 0 while some are left:
//
//	{"enabled": true, "daily_attempts": 10}

import (
	"fmt"
	"math"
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
	// game is told with client_limit (clientsync.go)
	monthlyJoins uint32
	// clientLimit: the game knows daily_attempts (guildset
	// operation_daily_boss_count from clientsync.go, `client-tables`), so
	// daily_count is the fights done ("7/10"); off, the official game's 1
	// is kept working by reporting 0 while fights are left
	clientLimit bool
}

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
	config := guildBossConfig{attempts: min(file.DailyAttempts, 100), unlimitedJoins: file.UnlimitedJoins, monthlyJoins: min(file.MonthlyJoins, 99), clientLimit: file.ClientLimit}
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
// button and the "n/2" counter). With unlimited_monthly_joins the server
// doesn't count the cap (nor do the guild bots) and reports join_times 0.

// guildJoinsCap is how many operations a month are joined before an extra
// operation is needed.
func guildJoinsCap() uint32 {
	if guildBossSettings().unlimitedJoins {
		return math.MaxUint32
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
	if settings.unlimitedJoins || !settings.clientLimit {
		return 0
	}
	return settings.monthlyJoins
}

// guildReportedJoins is the join_times the client is sent.
func guildReportedJoins(joins uint32) uint32 {
	if guildBossSettings().unlimitedJoins {
		return 0
	}
	return joins
}

// guildBossDailyLimit is how many boss fights a commander has a day.
func guildBossDailyLimit() uint32 {
	if attempts := guildBossAttempts(); attempts > 0 {
		return max(attempts, guildBossDailyCount)
	}
	return guildBossDailyCount
}

// guildBossReportedCount is the daily_count the client is sent: 0 while
// fights are left, the fights done once none are.
func guildBossReportedCount(done uint32) uint32 {
	if guildBossAttempts() > 0 && !guildBossSettings().clientLimit && done < guildBossDailyLimit() {
		return 0
	}
	return done
}

// The layer comes in through the engine's extension points.
func init() {
	guildBossDailyLimitExt = guildBossDailyLimit
	guildBossShownCountExt = guildBossReportedCount
	guildShownJoinsExt = guildReportedJoins
	guildJoinsCapExt = guildJoinsCap
}
