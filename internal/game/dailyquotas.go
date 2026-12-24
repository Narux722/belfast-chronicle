package game

import (
	"context"
	"slices"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// The campaign's daily quotas. The client keeps them in
// DailyLevelProxy and reads them back from SC_13201 at login [client:
// model/proxy/dailylevelproxy.lua]:
//   - Hard maps (expedition_data_by_map type Map.ELITE = 2): gameset
//     elite_quota wins a day (GetRestEliteCount, IsEliteEnabled);
//     ChapterOpCommand adds one on a won retreat whose sortie began today
//     (EliteCountPlus); TrackingCommand won't sortie without one
//     ("common_elite_no_quota") [client: controller/command/stage/
//     chapteropcommand.lua, trackingcommand.lua];
//   - the chapters with a chapter_template count (the SP stages, once a
//     day): Chapter:enoughTimes2Start, the wins of the day kept in
//     chapter_count_list (updateChapterDefeatCount on a won retreat,
//     ChapterLevelData:retreat) [client: model/vo/chapter.lua];
//   - both start over at the day change (DailyLevelProxy timeCall).
//
// The wins of the day are chapter_progress.today_defeat_count (counted on a
// won retreat, back to 0 at the day change), on Hard maps only the ones of a
// sortie that began that day.
//
// The game can't count the Hard ones by itself: it works out when a sortie
// began from CURRENTCHAPTERINFO.time less chapter_template.time
// (getStartTime), and that time has 365 days more, which is how a sortie has
// no limit (chapterDueExtra). So SC_13201 goes again when a sortie on a Hard
// map is won (tellHardQuota): with the battle that wins it, before the map
// screen, which reads the quota as it opens (LevelMediator2:register).
//
// The escort mode's
// count (escort_expedition_count) isn't kept: the engine has no escort map.
// The local layer can lift the quotas.

// mapTypeElite is Map.ELITE, the Hard maps (model/vo/map.lua); Map.SCENARIO,
// the Main Campaign's normal maps, is mapTypeScenario (summary.go).
const mapTypeElite = 2

// chapterQuotaRules are what the quotas read: the map type of each chapter
// and the chapters' count (0: no daily limit).
type chapterQuotaRule struct {
	elite   bool
	count   uint32
	mapType uint32 // expedition_data_by_map type (the mission counters read it too)
}

var chapterQuotaRules = sync.OnceValue(func() map[uint32]chapterQuotaRule {
	rules := map[uint32]chapterQuotaRule{}
	var maps map[uint32]struct {
		Type uint32 `json:"type"`
	}
	var chapters map[uint32]struct {
		Map   uint32 `json:"map"`
		Count uint32 `json:"count"`
	}
	if err := gamedata.LoadAll(
		gamedata.Load("expedition_data_by_map", &maps),
		gamedata.Load("chapter_template", &chapters),
	); err != nil {
		logger.WithFields("Chapter").Warn("daily quotas: " + err.Error())
		return rules
	}
	for id, row := range chapters {
		rules[id] = chapterQuotaRule{elite: maps[row.Map].Type == mapTypeElite, count: row.Count, mapType: maps[row.Map].Type}
	}
	return rules
})

// eliteQuota is gameset elite_quota (3).
var eliteQuota = sync.OnceValue(func() uint32 {
	gameset, err := gamedata.Gameset()
	if err != nil {
		logger.WithFields("Chapter").Warn("gameset elite_quota: " + err.Error())
		return 0
	}
	return gameset["elite_quota"]
})

// countsToday is whether winning the sortie at now takes one of the day's: on
// Hard maps, only when it began today (ChapterOpCommand, IsSameDay).
func (session *chapterSession) countsToday(now time.Time) bool {
	return !chapterQuotaRules()[session.template.id].elite || sameServerDay(time.Unix(int64(session.info.GetStartTime()), 0), now)
}

// wonHardSortie is 1 with a sortie on a Hard map won and still on the map,
// which the withdrawal will count, else 0.
func wonHardSortie(ctx context.Context, queries *db.Queries, commanderID uint32, now time.Time) (uint32, error) {
	session, err := loadChapter(ctx, queries, commanderID)
	if err != nil || session == nil || !chapterQuotaRules()[session.template.id].elite || !session.won() || !session.countsToday(now) {
		return 0, err
	}
	return 1, nil
}

// tellHardQuota sends SC_13201 with the Hard maps' quota once the sortie on
// one is won.
func (game *Game) tellHardQuota(ctx context.Context, client *connection.Client, session *chapterSession, now time.Time) error {
	if !chapterQuotaRules()[session.template.id].elite || !session.won() || !session.countsToday(now) {
		return nil
	}
	state, err := dailyLevelState(ctx, game.DB.Queries, client.CommanderID, now)
	if err != nil {
		return err
	}
	return client.Push(state)
}

// dailyQuotaCounts are the wins of the day the quotas count: on Hard maps
// and per chapter with a count.
func dailyQuotaCounts(ctx context.Context, queries *db.Queries, commanderID uint32) (elite uint32, chapters []*protobuf.EXPEDITION_DAILY_COUNT, err error) {
	rows, err := queries.ListChapterProgress(ctx, commanderID)
	if err != nil {
		return 0, nil, err
	}
	rules := chapterQuotaRules()
	for _, row := range rows {
		if row.TodayDefeatCount == 0 {
			continue
		}
		rule := rules[row.ChapterID]
		if rule.elite {
			elite += row.TodayDefeatCount
		}
		if rule.count > 0 {
			chapters = append(chapters, &protobuf.EXPEDITION_DAILY_COUNT{Id: proto.Uint32(row.ChapterID), Count: proto.Uint32(row.TodayDefeatCount)})
		}
	}
	won, err := wonHardSortie(ctx, queries, commanderID, time.Now())
	if err != nil {
		return 0, nil, err
	}
	slices.SortFunc(chapters, func(a, b *protobuf.EXPEDITION_DAILY_COUNT) int { return int(a.GetId()) - int(b.GetId()) })
	return elite + won, chapters, nil
}

// fillDailyQuotas sets SC_13201's elite count, and with the login's the
// chapters' counts too: the client appends chapter_count_list to its own
// list on every SC_13201, so a later one (the Daily Raids' after a battle, a
// Hard map's once won) leaves it out.
func fillDailyQuotas(ctx context.Context, queries *db.Queries, commanderID uint32, msg *protobuf.SC_13201, login bool) error {
	elite, chapters, err := dailyQuotaCounts(ctx, queries, commanderID)
	if err != nil {
		return err
	}
	elite, chapters = mapQuotaCountsExt(elite, chapters) // motor: an extension point (motor_ext.go)
	msg.EliteExpeditionCount = proto.Uint32(elite)
	msg.EscortExpeditionCount = proto.Uint32(0)
	if login {
		msg.ChapterCountList = chapters
	}
	return nil
}

// sortieQuotaRefusal is why a sortie to template has no quota left today
// ("" when it has): TrackingCommand's IsEliteEnabled and enoughTimes2Start.
func sortieQuotaRefusal(ctx context.Context, queries *db.Queries, commanderID uint32, template *chapterTemplate) (string, error) {
	rule := chapterQuotaRules()[template.id]
	if !rule.elite && rule.count == 0 {
		return "", nil
	}
	if mapQuotasLiftedExt() { // motor: an extension point (motor_ext.go)
		return "", nil
	}
	elite, _, err := dailyQuotaCounts(ctx, queries, commanderID)
	if err != nil {
		return "", err
	}
	if rule.elite && elite >= eliteQuota() {
		return "no Hard map quota left today (elite_quota)", nil
	}
	if rule.count > 0 {
		progress, err := chapterProgress(ctx, queries, commanderID, template.id)
		if err != nil {
			return "", err
		}
		if progress.TodayDefeatCount >= rule.count {
			return "the chapter's daily count is used up (chapter_template count)", nil
		}
	}
	return "", nil
}
