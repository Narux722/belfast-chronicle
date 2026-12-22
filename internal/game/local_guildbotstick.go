//go:build !core

package game

// The guild bots' activity (local, see guildbots.go): every tick_minutes,
// at the server's start and at the commander's login, the bots catch up
// with the time since their last tick (catchup_max_hours at most), in one
// transaction:
//
//   - the roster: bots join the commander's guild up to count (within the
//     seats its real members leave), leave when there are no seats left,
//     and a fired bot's seat takes a new recruit after replace_fired_hours;
//   - their day: each bot has 1 to 3 online sessions a day (none on a
//     skipped day) and does its day's share as they go by: donations (funds
//     and tech points under the guild's daily caps, the funds log, the
//     donation rank), daily and weekly tasks (liveness), the weekly guild
//     mission's personal task (the mission's progress, its funds when it is
//     finished, the mission rank). What it does adds its liveness, and as
//     much guild exp, as a member's does (addGuildLiveness);
//   - the running operation, for the bots online: joining it (twice a
//     month), a fleet dispatched per dispatch window, a boss fight a day
//     that never takes the boss below boss_leave_hp_percent;
//   - a line in the guild chat now and then.
//
// The commander online, once its client loaded the guild, gets what the
// members get from a member doing the same: SC_60031 (members, log),
// SC_62019 (a donation: the client adds the funds and tech points),
// SC_60032 (guild exp and level), SC_62004 (a mission picked), SC_60008
// (chat). Offline, it sees the new state at its next login.

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// guildBotsLoop runs the bots' ticks while the server runs.
func (game *Game) guildBotsLoop() {
	config := guildBotsConf
	if config == nil {
		return
	}
	game.runGuildBots("start", nil)
	ticker := time.NewTicker(time.Duration(config.TickMinutes) * time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		game.runGuildBots("tick", nil)
	}
}

// guildBotsAtLogin catches the bots up when their commander logs in
// (before the login burst; its new client gets the guild from CS_60037, so
// nothing is pushed). It never fails the login.
func (game *Game) guildBotsAtLogin(commanderID uint32) {
	if guildBotsConf == nil || commanderID != guildBotsConf.CommanderID {
		return
	}
	guildBots.seen.Store(nil)
	game.runGuildBots("login", nil)
}

// guildBotsFollow has the bots join the guild their commander just founded
// at once, in front of it, instead of at the next tick.
func (game *Game) guildBotsFollow(client *connection.Client) {
	if guildBotsConf != nil && client.CommanderID == guildBotsConf.CommanderID {
		game.runGuildBots("founded", client)
	}
}

// runGuildBots runs a tick, logging what the bots did; a failure (or a
// panic) is logged and the next tick tries again. from is the client whose
// request runs it, nil outside one.
func (game *Game) runGuildBots(reason string, from *connection.Client) {
	defer func() {
		if r := recover(); r != nil {
			logger.WithFields("GuildBots", logger.FieldValue("reason", reason)).Warn(fmt.Sprintf("tick failed: %v (the next one tries again)", r))
		}
	}()
	done, err := game.advanceGuildBots(context.Background(), serverNow(), from)
	if err != nil {
		logger.WithFields("GuildBots", logger.FieldValue("reason", reason)).Warn("tick failed: " + err.Error() + " (the next one tries again)")
		return
	}
	if len(done) > 0 {
		var parts []string
		for _, key := range slices.Sorted(maps.Keys(done)) {
			parts = append(parts, fmt.Sprintf("%s %d", key, done[key]))
		}
		logger.WithFields("GuildBots", logger.FieldValue("reason", reason)).Info(strings.Join(parts, ", "))
	}
}

// guildBotsTick is a tick under way: its transaction and what it collects.
type guildBotsTick struct {
	game   *Game
	config *guildBotsConfig
	ctx    context.Context
	tx     *Tx
	now    time.Time
	state  *guildBotsState
	guild  db.Guild

	logistics                    db.GuildLogistic
	logisticsDirty, missionDirty bool
	// funds and tech points donated on days before the logistics' day
	pastCaps map[uint32]*[2]uint32

	exp     uint32
	changed map[uint32]bool // bot keys whose MEMBER_INFO changed
	left    []*protobuf.MEMBER_INFO
	logs    []*protobuf.LOG_INFO
	pushes  []proto.Message // SC_62004, SC_62019
	levels  []proto.Message // SC_60032
	chats   []proto.Message // SC_60008
	done    map[string]int

	greet int // the first greeting line of the tick
	// skipped is when the catch-up starts after a capped gap (0 none): the
	// bots' share before it is lost, not done
	skipped int64
}

// advanceGuildBots brings the bots up to now in one transaction, then tells
// the commander online (from, when its own request runs this). It returns what
// they did, for the log.
func (game *Game) advanceGuildBots(ctx context.Context, now time.Time, from *connection.Client) (map[string]int, error) {
	config := guildBotsConf
	if config == nil {
		return nil, nil
	}
	guildBots.mu.Lock()
	defer guildBots.mu.Unlock()
	var tick *guildBotsTick
	err := game.DB.InTx(ctx, func(queries *db.Queries) error {
		state, err := loadGuildBotsState(ctx, queries)
		if err != nil {
			return err
		}
		tick = &guildBotsTick{
			game: game, config: config, ctx: ctx, tx: newTx(ctx, queries, config.CommanderID), now: now, state: state,
			pastCaps: map[uint32]*[2]uint32{}, changed: map[uint32]bool{}, done: map[string]int{},
			greet: rand.IntN(1 << 16),
		}
		if err := tick.run(); err != nil {
			return err
		}
		return saveGuildBotsState(ctx, queries, state)
	})
	if err != nil {
		return nil, err
	}
	setGuildBotsView(tick.state)
	game.tellGuildBots(from, tick.messages())
	return tick.done, nil
}

// tellGuildBots pushes a tick's messages to the commander, online with its
// guild loaded in this connection.
func (game *Game) tellGuildBots(from *connection.Client, msgs []proto.Message) {
	if len(msgs) == 0 || guildBotsConf == nil {
		return
	}
	id := guildBotsConf.CommanderID
	client := game.onlineClient(id)
	if client == nil || client != guildBots.seen.Load() {
		return
	}
	game.deliver(from, id, msgs...)
}

func (t *guildBotsTick) run() error {
	ctx, queries := t.ctx, t.tx.Queries
	nowUnix := t.now.Unix()
	member, ok, err := guildMembership(ctx, queries, t.config.CommanderID)
	if err != nil {
		return err
	}
	if !ok {
		if t.state.GuildID != 0 {
			t.done["left with the commander's guild"] = len(t.state.members())
		}
		*t.state = guildBotsState{LastTick: nowUnix}
		return nil
	}
	if t.state.GuildID != member.GuildID {
		if t.state.GuildID != 0 {
			t.done[fmt.Sprintf("follow the commander from guild %d to", t.state.GuildID)] = int(member.GuildID)
		}
		*t.state = guildBotsState{GuildID: member.GuildID}
	}
	if t.guild, err = t.tx.GetGuild(ctx, member.GuildID); err != nil {
		return err
	}
	if t.logistics, err = t.tx.guildLogisticsForUpdate(t.guild.ID); err != nil {
		return err
	}
	if err := t.roster(len(t.state.Bots) == 0); err != nil {
		return err
	}
	if err := t.pickMission(); err != nil {
		return err
	}
	from := t.state.LastTick
	if from <= 0 || from > nowUnix {
		from = nowUnix
	}
	if limit := nowUnix - int64(t.config.CatchupMaxHours)*3600; from < limit {
		t.done["hours not caught up"] = int((limit - from) / 3600)
		from, t.skipped = limit, limit
	}
	if err := t.days(from); err != nil {
		return err
	}
	if err := t.saveLogistics(); err != nil {
		return err
	}
	if err := t.operations(); err != nil {
		return err
	}
	if err := t.chat(); err != nil {
		return err
	}
	t.presence()
	if err := t.flushExp(); err != nil {
		return err
	}
	t.state.LastTick = nowUnix
	return nil
}

// roster sets the bots in the guild: up to count, within the seats its real
// members leave (bots go first when a commander joins). The first bots of a
// guild take deputies and picked duties, later ones start as recruits.
func (t *guildBotsTick) roster(fresh bool) error {
	ctx, queries := t.ctx, t.tx.Queries
	real, err := queries.CountGuildMembers(ctx, t.guild.ID)
	if err != nil {
		return err
	}
	seats, err := guildMaxMembers(ctx, queries, t.guild)
	if err != nil {
		return err
	}
	want := uint32(max(min(t.config.Count, int(seats)-int(real)), 0))
	for _, bot := range slices.Backward(t.state.members()) {
		if bot.Slot > want {
			if err := t.leave(bot, guildLogQuit); err != nil {
				return err
			}
		}
	}
	deputies, picked := 0, t.config.Picked
	if fresh {
		real, err := countGuildDuty(ctx, queries, t.guild.ID, guildDutyDeputy)
		if err != nil {
			return err
		}
		deputies = max(min(t.config.Deputies, int(guildLevelAt(t.guild.Level).Deputies)-int(real)), 0)
	}
	for slot := uint32(1); slot <= want; slot++ {
		var current, last *guildBotData
		for _, bot := range t.state.Bots {
			if bot.Slot != slot {
				continue
			}
			if bot.LeftAt == 0 {
				current = bot
			}
			if last == nil || bot.Gen > last.Gen || bot.Gen == last.Gen && bot.LeftAt == 0 {
				last = bot
			}
		}
		if current != nil {
			if t.config.applyEntry(current) {
				t.changed[current.key()] = true
			}
			continue
		}
		gen := uint32(0)
		if last != nil {
			hours := int64(t.config.ReplaceFiredHours)
			if last.Fired && (hours == 0 || t.now.Unix()-last.LeftAt < hours*3600) {
				continue
			}
			gen = (last.Gen + 1) % 1000
		}
		duty := uint32(guildDutyRecruit)
		if fresh {
			switch {
			case deputies > 0:
				duty, deputies = guildDutyDeputy, deputies-1
			case picked > 0:
				duty, picked = guildDutyPicked, picked-1
			default:
				duty = guildDutyOrdinary
			}
		}
		bot := t.config.newGuildBot(t.state, slot, gen, duty, t.now)
		t.state.Bots = append(t.state.Bots, bot)
		line, err := t.tx.addGuildLog(t.guild.ID, guildLogJoin, bot.commander(), 0)
		if err != nil {
			return err
		}
		t.logs = append(t.logs, line)
		t.changed[bot.key()] = true
		t.done["joined"]++
		// a greeting, from two of a whole roster at most
		if greets := t.config.ChatGreets; t.config.ChatOnJoin && len(greets) > 0 && t.done["joined"] <= 2 {
			if err := t.say(bot, greets[(t.done["joined"]-1+t.greet)%len(greets)]); err != nil {
				return err
			}
		}
	}
	// a slot keeps its member and its latest bot (the fired one's wait)
	latest := map[uint32]uint32{}
	for _, bot := range t.state.Bots {
		latest[bot.Slot] = max(latest[bot.Slot], bot.Gen)
	}
	t.state.Bots = slices.DeleteFunc(t.state.Bots, func(bot *guildBotData) bool {
		return bot.LeftAt != 0 && (bot.Gen != latest[bot.Slot] || bot.Slot > guildBotMaxSlot)
	})
	return nil
}

// leave takes a bot out of the guild (it quits: no seat left for it).
func (t *guildBotsTick) leave(bot *guildBotData, cmd uint32) error {
	update, line, err := guildBotLeave(t.tx, t.state, bot, cmd, t.now)
	if err != nil {
		return err
	}
	t.left = append(t.left, update.MemberList...)
	t.logs = append(t.logs, line)
	t.done["left"]++
	return nil
}

// pickMission has a deputy bot online pick pick_weekly_mission when the
// week has none after pick_after_hours (off by default: the commander
// picks).
func (t *guildBotsTick) pickMission() error {
	id := t.config.PickWeeklyMission
	if id == 0 {
		return nil
	}
	if _, active := activeGuildMission(t.logistics, t.now); active {
		return nil
	}
	week := guildWeek(t.now)
	if t.now.Unix() < int64(week)+int64(t.config.PickAfterHours)*3600 {
		return nil
	}
	picker := slices.IndexFunc(t.state.members(), func(bot *guildBotData) bool {
		online, _ := t.config.presence(bot, t.now)
		return bot.Duty == guildDutyDeputy && online
	})
	if picker < 0 {
		return nil
	}
	t.logistics.WeeklyTaskID, t.logistics.WeeklyTaskProgress, t.logistics.WeeklyTaskWeek = id, 0, week
	if err := t.tx.SetGuildWeeklyTask(t.ctx, db.SetGuildWeeklyTaskParams{
		WeeklyTaskID: id, WeeklyTaskProgress: 0, WeeklyTaskWeek: week, GuildID: t.guild.ID,
	}); err != nil {
		return err
	}
	t.pushes = append(t.pushes, &protobuf.SC_62004{ThisWeeklyTasks: weeklyTaskInfo(t.logistics, t.now)})
	t.done["weekly mission picked"] = int(id)
	return nil
}

// days does the bots' share of each server day from from to now.
func (t *guildBotsTick) days(from int64) error {
	nowUnix := t.now.Unix()
	today := startOfDay(t.now)
	for day := startOfDay(time.Unix(from, 0)); !day.After(today); day = day.AddDate(0, 0, 1) {
		end := min(nowUnix, day.AddDate(0, 0, 1).Unix())
		for _, bot := range t.state.members() {
			if err := t.botDay(bot, day, end); err != nil {
				return err
			}
		}
	}
	return nil
}

// guildBotQuota is how much of a day's (or week's) n a share p of it gives.
func guildBotQuota(n int, p float64) uint32 {
	return uint32(math.Floor(float64(n)*min(max(p, 0), 1) + 1e-9))
}

// guildBotStamp is when what a bot did by end happened: end in a session,
// else the end of its last session before.
func guildBotStamp(spans []botSpan, end int64) int64 {
	stamp := end
	for _, span := range spans {
		if span.from < end {
			stamp = min(end, span.to)
		}
	}
	return stamp
}

// botDay brings a bot's day (starting at day) up to end: the share of its
// sessions after it joined gone by is the share of its day done.
func (t *guildBotsTick) botDay(bot *guildBotData, day time.Time, end int64) error {
	dayStart, dayEnd := day.Unix(), day.AddDate(0, 0, 1).Unix()
	if bot.Day != dayStart {
		bot.Day, bot.Donations, bot.DailyTasks, bot.Missions = dayStart, 0, 0, 0
	}
	weekStart := int64(guildWeek(day))
	if bot.Week != weekStart {
		bot.Week, bot.WeeklyTasks = weekStart, 0
	}
	join := int64(bot.JoinTime)
	if join >= end {
		return nil
	}
	spans := t.config.sessions(bot, day)
	from := max(dayStart, join)
	whole := overlap(spans, from, dayEnd)
	if whole == 0 {
		return nil
	}
	p := float64(overlap(spans, from, end)) / float64(whole)
	stamp := guildBotStamp(spans, end)
	// weekly tasks spread over the days of the week it is a member
	weekFrom := max(weekStart, startOfDay(time.Unix(join, 0)).Unix())
	weekDays := float64(weekStart+7*86400-weekFrom) / 86400
	weekShare := func(p float64) float64 { return (float64(dayStart-weekFrom)/86400 + p) / weekDays }
	// after a capped gap, the share before the catch-up's start counts as
	// gone by, not done
	if skipped := t.skipped; skipped > dayStart && skipped < dayEnd {
		before := float64(overlap(spans, from, skipped)) / float64(whole)
		bot.Donations = max(bot.Donations, guildBotQuota(t.config.DonationsPerDay, before))
		bot.DailyTasks = max(bot.DailyTasks, guildBotQuota(t.config.DailyTasksPerDay, before))
		bot.Missions = max(bot.Missions, guildBotQuota(t.config.MissionPerDay, before))
		if weekDays > 0 {
			bot.WeeklyTasks = max(bot.WeeklyTasks, guildBotQuota(t.config.WeeklyTasksPerWeek, weekShare(before)))
		}
	}
	for bot.Donations < guildBotQuota(t.config.DonationsPerDay, p) {
		if err := t.donate(bot, stamp); err != nil {
			return err
		}
		bot.Donations++
	}
	for bot.DailyTasks < guildBotQuota(t.config.DailyTasksPerDay, p) {
		t.liveness(bot, guildDailyTaskLiveness)
		bot.DailyTasks++
		t.done["daily tasks"]++
	}
	if weekDays > 0 {
		for bot.WeeklyTasks < guildBotQuota(t.config.WeeklyTasksPerWeek, weekShare(p)) {
			t.liveness(bot, guildWeeklyLiveness)
			bot.WeeklyTasks++
			t.done["weekly tasks"]++
		}
	}
	for bot.Missions < guildBotQuota(t.config.MissionPerDay, p) {
		ok, err := t.missionCompletion(bot, stamp)
		if err != nil {
			return err
		}
		if !ok {
			break
		}
		bot.Missions++
	}
	return nil
}

// liveness adds a bot's liveness and as much guild exp (addGuildLiveness):
// a recruit reaching guild_active_become_regular becomes ordinary.
func (t *guildBotsTick) liveness(bot *guildBotData, amount uint32) {
	if amount == 0 {
		return
	}
	bot.Liveness += amount
	if bot.Duty == guildDutyRecruit && bot.Liveness >= guildBecomeRegular {
		bot.Duty = guildDutyOrdinary
		t.done["recruits made members"]++
	}
	t.exp += amount
	t.changed[bot.key()] = true
	t.done["liveness"] += int(amount)
}

// donatedOn are the funds and tech points donated on the server day day
// (the logistics' own counts for its day or a later one).
func (t *guildBotsTick) donatedOn(day uint32) (capital, tech *uint32) {
	switch {
	case day == t.logistics.DonateDay:
	case day > t.logistics.DonateDay:
		t.logistics.DonateDay, t.logistics.DonatedCapital, t.logistics.DonatedTech = day, 0, 0
	default:
		caps := t.pastCaps[day]
		if caps == nil {
			caps = &[2]uint32{}
			t.pastCaps[day] = caps
		}
		return &caps[0], &caps[1]
	}
	t.logisticsDirty = true
	return &t.logistics.DonatedCapital, &t.logistics.DonatedTech
}

// donate is a bot's donation at stamp, as guildDonated is a member's: funds
// and tech points (to the running technology) under the day's caps, a funds
// log line, the donation rank, its liveness; SC_62019 tells the client what
// the guild got.
func (t *guildBotsTick) donate(bot *guildBotData, stamp int64) error {
	if len(guildContributionIDs) == 0 {
		return nil
	}
	ctx, guildID := t.ctx, t.guild.ID
	config := guildContributions[guildContributionIDs[rand.IntN(len(guildContributionIDs))]]
	at := time.Unix(stamp, 0)
	capital, tech := t.donatedOn(uint32(startOfDay(at).Unix()))
	var hasCapital, hasTech uint32
	if *capital+config.AwardCapital <= guildDailyCapital {
		if err := t.tx.AddGuildCapital(ctx, db.AddGuildCapitalParams{Capital: config.AwardCapital, ID: guildID}); err != nil {
			return err
		}
		*capital += config.AwardCapital
		hasCapital = 1
		t.done["funds"] += int(config.AwardCapital)
	}
	if *tech+config.AwardTechExp <= guildDailyTech {
		taken, err := t.tx.addGuildTechProgress(guildID, config.AwardTechExp)
		if err != nil {
			return err
		}
		if taken {
			*tech += config.AwardTechExp
			hasTech = 1
			t.done["tech points"] += int(config.AwardTechExp)
		}
	}
	if err := t.tx.AddGuildCapitalLog(ctx, db.AddGuildCapitalLogParams{
		GuildID: guildID, MemberID: bot.id(), Name: bot.Name, EventType: guildCapitalDonate,
		EventTarget: db.IDList{config.ID}, Time: uint32(stamp),
	}); err != nil {
		return err
	}
	if err := t.tx.addGuildRankScore(guildID, bot.id(), guildRankDonate, 1, at); err != nil {
		return err
	}
	t.pushes = append(t.pushes, &protobuf.SC_62019{
		Id: proto.Uint32(config.ID), UserId: proto.Uint32(bot.id()),
		HasCapital: proto.Uint32(hasCapital), HasTechPoint: proto.Uint32(hasTech),
	})
	t.liveness(bot, config.GuildActive)
	t.done["donations"]++
	return nil
}

// missionCompletion is a bot completing the weekly mission's personal task
// at stamp, as guildTaskClaimed counts a member's: the mission's progress
// (its funds paid to the guild once it is finished), the mission rank and
// its liveness. False when the week has no mission or it is done.
func (t *guildBotsTick) missionCompletion(bot *guildBotData, stamp int64) (bool, error) {
	at := time.Unix(stamp, 0)
	mission, active := activeGuildMission(t.logistics, at)
	if !active || t.logistics.WeeklyTaskProgress >= mission.MaxNum {
		return false, nil
	}
	t.logistics.WeeklyTaskProgress++
	t.missionDirty = true
	if t.logistics.WeeklyTaskProgress == mission.MaxNum {
		capital := mission.AwardCapitalDisplay * mission.MaxNum
		if err := t.tx.AddGuildCapital(t.ctx, db.AddGuildCapitalParams{Capital: capital, ID: t.guild.ID}); err != nil {
			return false, err
		}
		if err := t.tx.AddGuildCapitalLog(t.ctx, db.AddGuildCapitalLogParams{
			GuildID: t.guild.ID, EventType: guildCapitalWeeklyTask, EventTarget: db.IDList{capital}, Time: uint32(stamp),
		}); err != nil {
			return false, err
		}
		t.done["weekly mission finished, funds"] = int(capital)
		t.missionDone() // a new one at once, guild_missions.json (local_guildmissions.go)
	}
	if err := t.tx.addGuildRankScore(t.guild.ID, bot.id(), guildRankMission, 1, at); err != nil {
		return false, err
	}
	t.liveness(bot, mission.GuildActive)
	t.done["mission completions"]++
	return true, nil
}

// saveLogistics writes the donated counts and the mission's progress.
func (t *guildBotsTick) saveLogistics() error {
	if t.logisticsDirty {
		if err := t.tx.SetGuildDonated(t.ctx, db.SetGuildDonatedParams{
			DonateDay: t.logistics.DonateDay, DonatedCapital: t.logistics.DonatedCapital, DonatedTech: t.logistics.DonatedTech, GuildID: t.guild.ID,
		}); err != nil {
			return err
		}
	}
	if t.missionDirty {
		return t.tx.SetGuildWeeklyTask(t.ctx, db.SetGuildWeeklyTaskParams{
			WeeklyTaskID: t.logistics.WeeklyTaskID, WeeklyTaskProgress: t.logistics.WeeklyTaskProgress,
			WeeklyTaskWeek: t.logistics.WeeklyTaskWeek, GuildID: t.guild.ID,
		})
	}
	return nil
}

// operations has the bots online (all of them with operation_anytime) take
// part in the running operation, settled to now first (as a member's
// request does).
func (t *guildBotsTick) operations() error {
	config := t.config
	if !config.OperationJoin && !config.OperationDispatch && !config.OperationBoss {
		return nil
	}
	state, open, err := openGuildOperation(t.ctx, t.tx.Queries, t.guild.ID, t.now)
	if err != nil || !open {
		return err
	}
	if err := state.settle(t.ctx, t.tx.Queries, t.now); err != nil {
		return err
	}
	for _, bot := range t.state.members() {
		if online, _ := config.presence(bot, t.now); !online && !config.OperationAnytime {
			continue
		}
		if err := t.botOperation(bot, state); err != nil {
			return err
		}
	}
	return nil
}

// botOperation is a bot in the operation: joining it (guildset
// efficiency_param_times a month, no extra operations), then a fleet and a
// boss fight.
func (t *guildBotsTick) botOperation(bot *guildBotData, state *guildOperationState) error {
	ctx, queries := t.ctx, t.tx.Queries
	member, err := queries.GetGuildOperationMember(ctx, db.GetGuildOperationMemberParams{OperationID: state.op.ID, CommanderID: bot.id()})
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err != nil {
		if !t.config.OperationJoin {
			return nil
		}
		if month := startOfMonth(t.now).Unix(); bot.Month != month {
			bot.Month, bot.OpJoins = month, 0
		}
		if bot.OpJoins >= guildJoinsCap() {
			return nil
		}
		at := uint32(t.now.Unix())
		if err := queries.JoinGuildOperation(ctx, db.JoinGuildOperationParams{OperationID: state.op.ID, CommanderID: bot.id(), JoinedAt: at}); err != nil {
			return err
		}
		bot.OpJoins++
		member = db.GuildOperationMember{OperationID: state.op.ID, CommanderID: bot.id(), JoinedAt: at}
		if err := t.tx.addGuildRankScore(t.guild.ID, bot.id(), guildRankOperation, 1, t.now); err != nil {
			return err
		}
		t.liveness(bot, guildJoinLiveness)
		t.done["operation joins"]++
	}
	if t.config.OperationDispatch {
		if err := t.dispatch(bot, state); err != nil {
			return err
		}
	}
	if t.config.OperationBoss {
		return t.fightBoss(bot, state, member)
	}
	return nil
}

// dispatch sends one of the bot's fleets not out on a running mission to
// the first mission open to it (the lowest position, main before side), at
// most one fleet per dispatch window and MISSION_MAX_FLEET_CNT per mission,
// as handleGuildDispatch does a member's: the first fleet starts the
// mission, each raises its efficiency. With operation_anytime a bot never
// starts a mission: with fast timers it is done seconds later, and the
// commander, who had not dispatched to it, would lose its report.
func (t *guildBotsTick) dispatch(bot *guildBotData, state *guildOperationState) error {
	if bot.LastDispatch >= guildDispatchWindow(t.now).Unix() {
		return nil
	}
	busy := map[uint32]bool{}
	pages := map[uint32]map[uint32]bool{}
	for _, ship := range state.ships {
		if ship.CommanderID != bot.id() {
			continue
		}
		if pages[ship.EventID] == nil {
			pages[ship.EventID] = map[uint32]bool{}
		}
		pages[ship.EventID][ship.Fleet] = true
		if mission := state.mission(ship.EventID); mission != nil && mission.FinishedAt == 0 {
			busy[guildBotFleetOf(bot, ship.ShipID)] = true
		}
	}
	fleet := uint32(0)
	for k := uint32(1); k <= guildMissionMaxFleets; k++ {
		if !busy[k] {
			fleet = k
			break
		}
	}
	if fleet == 0 {
		return nil
	}
	var target *db.GuildOperationMission
	for i := range state.missions {
		mission := &state.missions[i]
		if mission.FinishedAt != 0 || !state.unlocked(mission) || len(pages[mission.EventID]) >= guildMissionMaxFleets ||
			t.config.OperationAnytime && mission.StartTime == 0 {
			continue
		}
		if target == nil || cmp.Or(cmp.Compare(mission.Position, target.Position),
			cmp.Compare(guildBaseEvents[mission.EventID].SubType, guildBaseEvents[target.EventID].SubType)) < 0 {
			target = mission
		}
	}
	if target == nil {
		return nil
	}
	ships := bot.fleetShips(t.config, fleet)
	if len(ships) == 0 {
		return nil
	}
	at := uint32(t.now.Unix())
	page := uint32(len(pages[target.EventID]) + 1)
	for i := range ships {
		ships[i].OperationID, ships[i].EventID, ships[i].CommanderID = state.op.ID, target.EventID, bot.id()
		ships[i].Fleet, ships[i].Slot, ships[i].DispatchedAt = page, uint32(i+1), at
	}
	ships[0].Efficiency = guildFleetEfficiency(ships)
	if target.StartTime == 0 {
		target.StartTime, target.UpdatedAt = at, at
	}
	target.Efficiency += ships[0].Efficiency
	if err := saveGuildMission(t.ctx, t.tx.Queries, *target); err != nil {
		return err
	}
	for _, ship := range ships {
		if err := t.tx.AddGuildMissionShip(t.ctx, db.AddGuildMissionShipParams{
			OperationID: ship.OperationID, EventID: ship.EventID, CommanderID: ship.CommanderID, Fleet: ship.Fleet,
			Slot: ship.Slot, ShipID: ship.ShipID, TemplateID: ship.TemplateID, SkinID: ship.SkinID,
			Level: ship.Level, Efficiency: ship.Efficiency, DispatchedAt: ship.DispatchedAt,
		}); err != nil {
			return err
		}
	}
	state.ships = append(state.ships, ships...)
	bot.LastDispatch = t.now.Unix()
	t.done["fleets dispatched"]++
	return nil
}

// fightBoss is a bot's boss fight of the day (operation_daily_boss_count):
// boss_damage_percent of the boss's hp, never below boss_leave_hp_percent
// of it (the last blow is left to the commander). A boss defeated all the
// same (boss_leave_hp_percent 0) ends the operation as finishGuildBoss does.
func (t *guildBotsTick) fightBoss(bot *guildBotData, state *guildOperationState, member db.GuildOperationMember) error {
	op := &state.op
	if !op.BossActive || op.BossDamage >= op.BossHp || t.config.bossMax == 0 {
		return nil
	}
	if guildBossDaily(member, t.now) >= guildBossDailyCount {
		return nil
	}
	hp := uint64(op.BossHp)
	floor := hp * uint64(t.config.BossLeaveHPPercent) / 100
	left := uint64(op.BossHp - op.BossDamage)
	if left <= floor {
		return nil
	}
	percent := t.config.bossMin + rand.IntN(t.config.bossMax-t.config.bossMin+1)
	dealt := min(max(hp*uint64(percent)/100, 1), left-floor)
	op.BossDamage += uint32(dealt)
	ended := op.BossDamage >= op.BossHp
	ctx, queries := t.ctx, t.tx.Queries
	if err := queries.DamageGuildBoss(ctx, db.DamageGuildBossParams{BossDamage: op.BossDamage, Ended: ended, ID: op.ID}); err != nil {
		return err
	}
	if err := queries.SaveGuildBossFight(ctx, db.SaveGuildBossFightParams{
		BossDay: uint32(startOfDay(t.now).Unix()), BossCount: guildBossDaily(member, t.now) + 1,
		BossDamage: member.BossDamage + uint32(dealt), OperationID: op.ID, CommanderID: bot.id(),
	}); err != nil {
		return err
	}
	t.liveness(bot, guildBossLiveness)
	t.done["boss fights"]++
	t.done["boss damage"] += int(dealt)
	if !ended {
		return nil
	}
	rows, err := queries.ListGuildOperationMembers(ctx, op.ID)
	if err != nil {
		return err
	}
	var fighters []db.GuildOperationShip
	for _, row := range rows {
		if row.BossDamage > 0 {
			fighters = append(fighters, db.GuildOperationShip{CommanderID: row.CommanderID})
		}
	}
	t.done["boss defeated"]++
	return state.addReport(ctx, queries, guildReportBoss, op.BossID, guildScoreS, uint32(t.now.Unix()), fighters)
}

// chat has an online bot say a line now and then (chat_percent a tick,
// one line a tick at most).
func (t *guildBotsTick) chat() error {
	if t.config.ChatPercent == 0 || len(t.config.ChatLines) == 0 {
		return nil
	}
	for _, bot := range t.state.members() {
		if online, _ := t.config.presence(bot, t.now); !online || int64(bot.JoinTime) >= t.now.Unix() {
			continue
		}
		if rand.IntN(100) < t.config.ChatPercent {
			return t.say(bot, t.config.ChatLines[rand.IntN(len(t.config.ChatLines))])
		}
	}
	return nil
}

// say writes a bot's guild chat message, as handleGuildSendMsg does a
// member's.
func (t *guildBotsTick) say(bot *guildBotData, text string) error {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	row, err := t.tx.AddGuildChat(t.ctx, db.AddGuildChatParams{GuildID: t.guild.ID, CommanderID: bot.id(), Content: text, Time: uint32(t.now.Unix())})
	if err != nil {
		return err
	}
	if err := t.tx.TrimGuildChat(t.ctx, db.TrimGuildChatParams{GuildID: t.guild.ID, Keep: guildChatCount}); err != nil {
		return err
	}
	t.chats = append(t.chats, &protobuf.SC_60008{Chat: &protobuf.GUIDE_CHAT{
		Player: bot.playerInfoP60(), Content: proto.String(row.Content), Time: proto.Uint32(row.Time),
	}})
	t.done["chat lines"]++
	return nil
}

// presence marks the bots whose online state changed since the commander
// was last told.
func (t *guildBotsTick) presence() {
	for _, bot := range t.state.members() {
		if online, _ := t.config.presence(bot, t.now); online != bot.Online {
			bot.Online = online
			t.changed[bot.key()] = true
		}
	}
}

// flushExp gives the guild the exp of the tick's liveness, levelling it up
// (SC_60032).
func (t *guildBotsTick) flushExp() error {
	if t.exp == 0 {
		return nil
	}
	notices := &guildNotices{}
	if err := t.tx.addGuildExp(t.guild.ID, t.exp, notices); err != nil {
		return err
	}
	t.levels = notices.everyone
	t.done["guild exp"] = int(t.exp)
	return nil
}

// messages are the tick's pushes: the members first (a new bot is known
// before it chats), then donations, levels and chat.
func (t *guildBotsTick) messages() []proto.Message {
	update := &protobuf.SC_60031{LogList: t.logs}
	for _, bot := range t.state.members() {
		if t.changed[bot.key()] {
			update.MemberList = append(update.MemberList, guildBotMemberInfo(bot, t.now))
		}
	}
	update.MemberList = append(update.MemberList, t.left...)
	var msgs []proto.Message
	if len(update.MemberList)+len(update.LogList) > 0 {
		msgs = append(msgs, update)
	}
	msgs = append(msgs, t.pushes...)
	msgs = append(msgs, t.levels...)
	return append(msgs, t.chats...)
}
