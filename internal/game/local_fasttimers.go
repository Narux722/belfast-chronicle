//go:build !core

package game

// Fast timers (local, single-player): the waits of the game made short, by
// system. Every duration the server decides (a build, a lesson, a research,
// a commission...) goes through fastTime, which caps it at `seconds` and/or
// scales it by `factor`; never longer than it was, never under 1 second
// (0 means "no timer" to several of them).
//
// Where the client counts a wait down from its own table instead of the
// time the server sent, the server's state is pushed again right after the
// reply (commissions SC_13011, academy fields SC_22001, fleet technology
// SC_64000, the Dev. Dock's cold time SC_63100), and the research ships'
// tasks, which open at start_time + their table delay, get a start in the
// past. Timers already running at login are shortened the same way
// (shortenRunningTimers), before the login packets read them.
//
// <data dir>/<region>/server/fast_timers.json (off without it):
//
//	{"enabled": true, "seconds": 5, "factor": 0, "shorten_running": true,
//	 "systems": {"commission": {"seconds": 30}, "guild_mission": {"enabled": false}}}
//
// A system's entry replaces the global enabled / seconds / factor it names.

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// The systems fast_timers.json names.

var fastSystems = []string{
	timerBuild, timerLesson, timerResearch, timerBlueprint, timerBlueprintCold, timerFleetTech,
	timerCommission, timerMeowfficerBox, timerAcademyField, timerHandover, timerWorldHandover,
	timerWorldBossAuto, timerGuildMission, timerIslandPlant, timerIslandGather, timerIslandDelegation,
	timerIslandRestaurant, timerIslandOrder, timerIslandShipOrder, timerPlayRoomBots,
}

// fastTimersDefaultSeconds is the cap when the file sets neither seconds nor
// factor.
const fastTimersDefaultSeconds = 5

// blueprintColdSeconds is blueprintColdTime in seconds.
const blueprintColdSeconds = int64(blueprintColdTime / time.Second)

type fastTimerEntry struct {
	Enabled *bool    `json:"enabled"`
	Seconds *uint32  `json:"seconds"`
	Factor  *float64 `json:"factor"`
}

type fastTimersFile struct {
	Enabled        bool                      `json:"enabled"`
	Seconds        uint32                    `json:"seconds"`
	Factor         float64                   `json:"factor"`
	ShortenRunning *bool                     `json:"shorten_running"`
	Systems        map[string]fastTimerEntry `json:"systems"`
}

// fastTimerRule is a system's resolved setting: a cap (0 none) and a factor
// (0 none, 1 the official wait).
type fastTimerRule struct {
	on      bool
	seconds uint32
	factor  float64
}

var fastTimers struct {
	rules          map[string]fastTimerRule
	shortenRunning bool
}

// loadFastTimers reads server/fast_timers.json (off without it).
func loadFastTimers() error {
	fastTimers.rules, fastTimers.shortenRunning = nil, false
	raw, err := gamedata.ServerFile("fast_timers.json")
	if err != nil || raw == nil {
		return err
	}
	var file fastTimersFile
	if err := gamedata.DecodeStrict(raw, &file); err != nil {
		return fmt.Errorf("server/fast_timers.json: %w", err)
	}
	for name := range file.Systems {
		if !slices.Contains(fastSystems, name) {
			logger.WithFields("FastTimers", logger.FieldValue("system", name)).Warn("unknown system, ignored (known: " + strings.Join(fastSystems, ", ") + ")")
		}
	}
	global := fastTimerRule{on: file.Enabled, seconds: file.Seconds, factor: file.Factor}
	rules := map[string]fastTimerRule{}
	var on []string
	for _, name := range fastSystems {
		rule := global
		if entry, ok := file.Systems[name]; ok {
			if entry.Enabled != nil {
				rule.on = *entry.Enabled
			}
			if entry.Seconds != nil {
				rule.seconds = *entry.Seconds
			}
			if entry.Factor != nil {
				rule.factor = *entry.Factor
			}
		}
		if rule.factor < 0 || rule.factor > 1 {
			if rule.factor != 0 {
				logger.WithFields("FastTimers", logger.FieldValue("system", name), logger.FieldValue("factor", rule.factor)).Warn("factor must be between 0 and 1, ignored")
			}
			rule.factor = 0
		}
		if rule.on && rule.seconds == 0 && rule.factor == 0 {
			rule.seconds = fastTimersDefaultSeconds
		}
		if rule.on {
			rules[name] = rule
			on = append(on, rule.describe(name))
		}
	}
	if len(rules) == 0 {
		return nil
	}
	fastTimers.rules = rules
	fastTimers.shortenRunning = file.ShortenRunning == nil || *file.ShortenRunning
	logger.WithFields("FastTimers").Info(fmt.Sprintf("on (timers running at login shortened: %v): %s", fastTimers.shortenRunning, strings.Join(on, ", ")))
	return nil
}

func (rule fastTimerRule) describe(name string) string {
	var parts []string
	if rule.factor > 0 {
		parts = append(parts, fmt.Sprintf("x%g", rule.factor))
	}
	if rule.seconds > 0 {
		parts = append(parts, fmt.Sprintf("<=%ds", rule.seconds))
	}
	return name + " " + strings.Join(parts, " ")
}

// fastOn tells whether a system's waits are shortened.
func fastOn(system string) bool {
	_, ok := fastTimers.rules[system]
	return ok
}

// fastTime64 is how long a wait of seconds of system takes: as is when the
// system isn't shortened, else scaled and capped, at least a second.
func fastTime64(system string, seconds int64) int64 {
	rule, ok := fastTimers.rules[system]
	if !ok || seconds <= 1 {
		return seconds
	}
	out := seconds
	if rule.factor > 0 {
		out = int64(math.Ceil(float64(seconds) * rule.factor))
	}
	if rule.seconds > 0 {
		out = min(out, int64(rule.seconds))
	}
	return max(min(out, seconds), 1)
}

// fastTime is fastTime64 for the uint32 times of the tables.
func fastTime(system string, seconds uint32) uint32 {
	return uint32(fastTime64(system, int64(seconds)))
}

// fastDuration is fastTime64 for a time.Duration, rounded up to the second.
func fastDuration(system string, d time.Duration) time.Duration {
	if !fastOn(system) || d <= time.Second {
		return d
	}
	seconds := int64((d + time.Second - 1) / time.Second)
	return min(time.Duration(fastTime64(system, seconds))*time.Second, d)
}

// shortenRunningTimers brings the commander's running timers to what fast
// timers would have made them, before the login packets read them: timers
// started before fast timers were on, and those the client keeps its own
// countdown of. A timer whose start is stored (builds, lessons, cat boxes)
// ends its shortened time after its start; one whose start isn't
// (commissions, academy fields, research, fleet technology, handovers, the
// Dev. Dock) ends at the latest its shortened full time from now. Nothing
// ever ends later than it did. Island, guild and Dossier timers are left
// alone (only the new ones are short).
func (game *Game) shortenRunningTimers(ctx context.Context, commanderID uint32) error {
	if len(fastTimers.rules) == 0 || !fastTimers.shortenRunning {
		return nil
	}
	var changed int
	err := game.DB.InTx(ctx, func(queries *db.Queries) error {
		tx := newTx(ctx, queries, commanderID)
		now := time.Now()
		changed = 0
		for _, shorten := range []func(*Tx, time.Time) (int, error){
			shortenBuilds, shortenLessons, shortenMeowfficerBoxes, shortenCommissions,
			shortenAcademyFields, shortenResearch, shortenFleetTech, shortenBlueprints, shortenHandovers,
		} {
			n, err := shorten(tx, now)
			if err != nil {
				return err
			}
			changed += n
		}
		return nil
	})
	if err == nil && changed > 0 {
		logger.WithFields("FastTimers", logger.FieldValue("commander", commanderID)).Info(fmt.Sprintf("shortened %d running timers at login", changed))
	}
	return err
}

// shortenBuilds gives the builds their shortened time (from buildTimes, the
// time they were drawn with) and moves the queued ones up behind them, as
// rescheduleBuilds does.
func shortenBuilds(tx *Tx, now time.Time) (int, error) {
	if !fastOn(timerBuild) {
		return 0, nil
	}
	builds, err := tx.ListBuilds(tx.ctx, tx.commanderID)
	if err != nil {
		return 0, err
	}
	unix := now.Unix()
	var placed []db.Build
	changed := 0
	for _, build := range builds {
		if build.FinishTime > unix {
			full := build.Duration
			if t, ok := buildTimes[build.TemplateID]; ok {
				full = t
			}
			duration := min(build.Duration, fastTime(timerBuild, full))
			finish := buildStartTime(build) + int64(duration)
			if buildStartTime(build) > unix {
				finish = buildStart(placed, unix) + int64(duration)
			}
			finish = min(finish, build.FinishTime)
			if duration != build.Duration || finish != build.FinishTime {
				if err := tx.SetBuildTimes(tx.ctx, build.ID, duration, finish); err != nil {
					return changed, err
				}
				build.Duration, build.FinishTime = duration, finish
				changed++
			}
		}
		placed = append(placed, build)
	}
	return changed, nil
}

// shortenLessons ends the lessons their book's shortened time after they
// started; endLesson then gives their whole exp.
func shortenLessons(tx *Tx, now time.Time) (int, error) {
	if !fastOn(timerLesson) {
		return 0, nil
	}
	lessons, err := tx.ListSkillClasses(tx.ctx, tx.commanderID)
	if err != nil {
		return 0, err
	}
	changed := 0
	for _, lesson := range lessons {
		book, ok := lessonBooks[lesson.ItemID]
		if !ok || lesson.FinishTime <= now.Unix() {
			continue
		}
		finish := lesson.StartTime + fastTime64(timerLesson, int64(book.time))
		if finish < lesson.FinishTime {
			if err := tx.ProgressSetLessonFinish(tx.ctx, db.ProgressSetLessonFinishParams{FinishTime: finish, CommanderID: tx.commanderID, RoomID: lesson.RoomID}); err != nil {
				return changed, err
			}
			changed++
		}
	}
	return changed, nil
}

// shortenMeowfficerBoxes gives the cat boxes their cat's shortened training
// time from their begin time, the queued ones moving up (rescheduleBoxes).
func shortenMeowfficerBoxes(tx *Tx, now time.Time) (int, error) {
	if !fastOn(timerMeowfficerBox) {
		return 0, nil
	}
	boxes, err := tx.ListMeowfficerBoxes(tx.ctx, tx.commanderID)
	if err != nil {
		return 0, err
	}
	unix := now.Unix()
	queue := boxQueue(boxes)
	changed := 0
	for i, box := range queue {
		full, ok := meowfficerTimes[box.TemplateID]
		if !ok || box.FinishTime <= unix {
			continue
		}
		if finish := box.BeginTime + fastTime64(timerMeowfficerBox, int64(full)); finish < box.FinishTime {
			queue[i].FinishTime = finish
			changed++
		}
	}
	if changed == 0 {
		return 0, nil
	}
	return changed, rescheduleBoxes(tx, queue, unix)
}

// shortenCommissions ends the running commissions at the latest their
// shortened collect_time from now.
func shortenCommissions(tx *Tx, now time.Time) (int, error) {
	if !fastOn(timerCommission) {
		return 0, nil
	}
	rows, err := tx.ListCommissions(tx.ctx, tx.commanderID)
	if err != nil {
		return 0, err
	}
	unix := now.Unix()
	changed := 0
	for _, row := range rows {
		config, ok := commissionConfigs[row.CollectionID]
		if !ok || int64(row.FinishTime) <= unix {
			continue
		}
		if finish := unix + fastTime64(timerCommission, int64(config.CollectTime)); finish < int64(row.FinishTime) {
			if err := tx.SetCommissionFinishTime(tx.ctx, db.SetCommissionFinishTimeParams{FinishTime: uint32(finish), CommanderID: tx.commanderID, CollectionID: row.CollectionID}); err != nil {
				return changed, err
			}
			changed++
		}
	}
	return changed, nil
}

// shortenAcademyFields ends the academy fields' upgrades at the latest their
// shortened time from now. Never before now + 1: the login's settle has
// already read the commander, and SC_22001 must not send an end already
// passed (navalAcademy); the client levels the field up when it runs out.
func shortenAcademyFields(tx *Tx, now time.Time) (int, error) {
	if !fastOn(timerAcademyField) {
		return 0, nil
	}
	commander, err := tx.GetCommander(tx.ctx, tx.commanderID)
	if err != nil {
		return 0, err
	}
	unix := now.Unix()
	changed := 0
	for _, effect := range []string{effectOilFieldLevel, effectGoldFieldLevel, effectClassFieldLevel} {
		level, upgradeAt := fieldLevel(commander, effect)
		row, ok := fieldUpgrades[effect].rows[level]
		if !ok || upgradeAt <= unix {
			continue
		}
		if end := max(unix+fastTime64(timerAcademyField, row.Time), unix+1); end < upgradeAt {
			if err := tx.setFieldLevel(effect, level, end); err != nil {
				return changed, err
			}
			changed++
		}
	}
	return changed, nil
}

// shortenResearch ends the queued projects one after the other, each at the
// latest its shortened time after the one before (now for the first), then
// the running project after them, as handleStartResearch chains them.
func shortenResearch(tx *Tx, now time.Time) (int, error) {
	if !fastOn(timerResearch) {
		return 0, nil
	}
	queue, err := tx.ListTechnologyQueue(tx.ctx, tx.commanderID)
	if err != nil {
		return 0, err
	}
	offers, err := tx.ListTechnologyOffers(tx.ctx, tx.commanderID)
	if err != nil {
		return 0, err
	}
	unix := now.Unix()
	previous := unix
	changed := 0
	for _, entry := range queue {
		config, ok := researchProjects[entry.TechID]
		if !ok || entry.FinishAt <= unix {
			continue
		}
		finish := min(entry.FinishAt, previous+fastTime64(timerResearch, int64(config.Time)))
		previous = finish
		if finish < entry.FinishAt {
			if err := tx.ProgressSetResearchQueueFinish(tx.ctx, db.ProgressSetResearchQueueFinishParams{FinishAt: finish, ID: entry.ID, CommanderID: tx.commanderID}); err != nil {
				return changed, err
			}
			changed++
		}
	}
	for _, offer := range offers {
		config, ok := researchProjects[offer.TechID]
		if !ok || offer.FinishAt <= unix {
			continue
		}
		if finish := min(offer.FinishAt, previous+fastTime64(timerResearch, int64(config.Time))); finish < offer.FinishAt {
			if err := tx.SetTechnologyOfferFinish(tx.ctx, db.SetTechnologyOfferFinishParams{FinishAt: finish, CommanderID: tx.commanderID, Pos: offer.Pos}); err != nil {
				return changed, err
			}
			changed++
		}
	}
	return changed, nil
}

// shortenFleetTech ends the Fleet Technology research at the latest its
// level's shortened time from now (SC_64000 at login sends it, the client
// finishes it itself once it runs out).
func shortenFleetTech(tx *Tx, now time.Time) (int, error) {
	if !fastOn(timerFleetTech) {
		return 0, nil
	}
	techs, err := tx.ListFleetTechs(tx.ctx, tx.commanderID)
	if err != nil {
		return 0, err
	}
	unix := now.Unix()
	changed := 0
	for _, tech := range techs {
		level, ok := fleetTechLevels[tech.StudyTechID]
		if tech.StudyTechID == 0 || !ok || tech.StudyFinishAt <= unix {
			continue
		}
		if finish := unix + fastTime64(timerFleetTech, int64(level.Time)); finish < tech.StudyFinishAt {
			tech.StudyFinishAt = finish
			if err := tx.saveFleetTech(tech); err != nil {
				return changed, err
			}
			changed++
		}
	}
	return changed, nil
}

// blueprintShift is how far back a research ship's start goes for its last
// task to open within its shortened delay: the client opens each task at
// start_time + its unlock_task delay (ShipBluePrint:getTaskOpenTimeStamp),
// its own table, so only the start can move.
func blueprintShift(config blueprintConfig) int64 {
	if !fastOn(timerBlueprint) {
		return 0
	}
	var last int64
	for _, task := range config.UnlockTask {
		last = max(last, int64(task[1]))
	}
	return last - fastTime64(timerBlueprint, last)
}

// shortenBlueprints moves the running research ship's start back so its
// tasks open within their shortened delays from now, and ends the Dev.
// Dock's cold time at the latest its shortened 24 hours from now.
func shortenBlueprints(tx *Tx, now time.Time) (int, error) {
	if !fastOn(timerBlueprint) && !fastOn(timerBlueprintCold) {
		return 0, nil
	}
	unix := now.Unix()
	changed := 0
	if fastOn(timerBlueprint) {
		rows, err := tx.ListBlueprints(tx.ctx, tx.commanderID)
		if err != nil {
			return 0, err
		}
		for _, row := range rows {
			config, ok := blueprintConfigs[row.BlueprintID]
			if !ok || row.ShipID != 0 || row.StartTime == 0 {
				continue
			}
			if start := unix - blueprintShift(config); start < row.StartTime {
				row.StartTime = start
				if err := tx.saveBlueprint(row); err != nil {
					return changed, err
				}
				changed++
			}
		}
	}
	if fastOn(timerBlueprintCold) {
		state, err := blueprintState(tx.ctx, tx.Queries, tx.commanderID, now)
		if err != nil {
			return changed, err
		}
		if cold := unix + fastTime64(timerBlueprintCold, blueprintColdSeconds); cold < state.ColdTime {
			state.ColdTime = cold
			if err := tx.saveBlueprintState(state); err != nil {
				return changed, err
			}
			changed++
		}
	}
	return changed, nil
}

// shortenHandovers ends the running handover's sorties one after the other,
// each at the latest its shortened seconds after the one before (now for
// the first not finished). Their seconds stay: the day's handover time is
// counted with them (AddCostTime).
func shortenHandovers(tx *Tx, now time.Time) (int, error) {
	if !fastOn(timerHandover) && !fastOn(timerWorldHandover) {
		return 0, nil
	}
	battles, err := tx.ListChapterAutoBattles(tx.ctx, tx.commanderID)
	if err != nil {
		return 0, err
	}
	unix := now.Unix()
	previous := unix
	changed := 0
	for _, battle := range battles {
		system := timerHandover
		if battle.Type == chapterAutoWorld {
			system = timerWorldHandover
		}
		if !fastOn(system) || battle.FinishAt <= unix {
			continue
		}
		finish := min(battle.FinishAt, previous+fastTime64(system, int64(battle.Seconds)))
		previous = finish
		if finish < battle.FinishAt {
			if err := tx.ProgressSetAutoBattleFinish(tx.ctx, db.ProgressSetAutoBattleFinishParams{FinishAt: finish, CommanderID: tx.commanderID, Seq: battle.Seq}); err != nil {
				return changed, err
			}
			changed++
		}
	}
	return changed, nil
}

// localSendFleetTech sends CS_64001's reply (handleStartFleetTech's hook)
// and, on result 0 with fast timers, the state again behind it (SC_64000):
// StartCampTecCommand counts its own table's time down; the state brings the
// server's shortened finish and arms TechnologyNationProxy:setTimer with it.
func (game *Game) localSendFleetTech(client *connection.Client, reply *protobuf.SC_64002, err error) error {
	if err := client.Send(reply); err != nil {
		return err
	}
	if err == nil && fastOn(timerFleetTech) {
		return game.pushFleetTechState(client)
	}
	return nil
}

// localOldFleetTechTimer answers CS_64003 refused (handleFinishFleetTech's
// hook) with fast timers: the client's first timer, armed
// with its table's time before SC_64000 brought the short one (onDelayTick
// can't be stopped), still fires later, for a research the server already
// finished: answered 0 rather than an error tip, the server's state pushed
// right after puts back what that 0 made the client assume. It tells
// whether it answered.
func (game *Game) localOldFleetTechTimer(client *connection.Client, err error) (bool, error) {
	if !refused(err) || !fastOn(timerFleetTech) {
		return false, nil
	}
	if err := client.Send(&protobuf.SC_64004{Result: result(nil)}); err != nil {
		return true, err
	}
	return true, game.pushFleetTechState(client)
}

// pushFleetTechState sends SC_64000 after the reply.
func (game *Game) pushFleetTechState(client *connection.Client) error {
	state, err := fleetTechState(context.Background(), game.DB.Queries, client.CommanderID)
	if err != nil {
		return err
	}
	return client.PushAfterReply(state)
}

// localSendStartCommission sends CS_13003's reply (handleStartCommission's
// hook) and, on result 0 with fast timers, the commission again behind it
// (SC_13011, EventProxy:updateInfoList): EventStartCommand.OnStart sets the
// finish time to now + its own collect_time, the push brings the server's.
func (game *Game) localSendStartCommission(client *connection.Client, reply *protobuf.SC_13004, err error, req *protobuf.CS_13003) error {
	if err := client.Send(reply); err != nil {
		return err
	}
	if err != nil || !fastOn(timerCommission) {
		return nil
	}
	row, err := game.DB.GetCommission(context.Background(), db.GetCommissionParams{CommanderID: client.CommanderID, CollectionID: req.GetId()})
	if err != nil {
		return err
	}
	return client.PushAfterReply(&protobuf.SC_13011{Collection: []*protobuf.COLLECTIONINFO{commissionInfo(row, req.GetShipIdList())}})
}

// localGuildMissionSpeed is a guild mission's work speed
// (guildMissionSpeed's hook): with fast timers, fast enough for the mission
// to be done in its shortened time.
func localGuildMissionSpeed(event guildBaseEventConfig, speed float64) float64 {
	if fastOn(timerGuildMission) && speed > 0 && event.Workload > 0 {
		natural := int64(math.Ceil(float64(event.Workload) / speed))
		if short := fastTime64(timerGuildMission, natural); short < natural {
			speed = float64(event.Workload) / float64(short)
		}
	}
	return speed
}

// localAfterAcademyUpgrade pushes the academy again behind CS_16001's reply
// (handleShopping's hook) when an academy field was upgraded with fast
// timers: ExtendCommand starts the field's timer with its own table's time
// (NavalAcademyProxy:StartUpGradeSuccess); the academy (SC_22001) brings the
// server's shortened end and rearms the timer (AddResFieldListener stops
// the old one).
func (game *Game) localAfterAcademyUpgrade(client *connection.Client, id uint32, err error) error {
	goods := shopTemplate[id]
	if err != nil || goods.Type != 0 || !fastOn(timerAcademyField) {
		return nil
	}
	if _, field := fieldUpgrades[goods.effect]; !field {
		return nil
	}
	ctx := context.Background()
	commander, err := game.DB.GetCommander(ctx, client.CommanderID)
	if err != nil {
		return err
	}
	academy, err := navalAcademy(ctx, game.DB.Queries, commander, time.Now())
	if err != nil {
		return err
	}
	return client.PushAfterReply(academy)
}

// localQuickFinishLate answers a Quick Finisher request whose builds had all
// finished already (CS_12008): with builds of a few seconds the server ends
// them before the client's own timer does, and the client asks to finish them
// (BuildShipImmediatelyCommand only skips the ones it sees finished). With
// fast builds that is done, nothing spent (an empty pos_list: the client takes
// no item and runs its callback); otherwise refused, as before. picked is how
// many of the request's positions were builds.
func localQuickFinishLate(picked int) error {
	if picked > 0 && fastOn(timerBuild) {
		return nil
	}
	return errRefused
}

// The waits are shortened through the engine's extension points.
func init() {
	timerExt = fastTime64
	quickFinishLateExt = localQuickFinishLate
	startCommissionReplyExt = (*Game).localSendStartCommission
	fleetTechReplyExt = (*Game).localSendFleetTech
	fleetTechRefusalExt = (*Game).localOldFleetTechTimer
	guildMissionSpeedExt = localGuildMissionSpeed
	loginTimersExt = (*Game).shortenRunningTimers
	shoppingReplyExt = (*Game).localAfterAcademyUpgrade
}
