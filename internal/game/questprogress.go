package game

// Missions that never moved (motor; added 2026-11-29).
//
// A review of every task the login sends (SC_20001, SC_20201) against what
// the server counts found 136 open ones that could never progress: their
// sub_type is neither counted by the server nor worked out by the client
// (Task:getProgress only does items, PT, resources, stories and a few
// more, task.lua). The official server counts them. Here it does too, always
// (quests.json's live_counters and derived can't turn them off
// any more):
//
//   - live counters: the actions record their sub type when they happen
//     (tx.event, pushed like any progress): 502 entering the Private
//     Quarters (CS_28017, the dorm sign-ins 7501/7502/7505), 350 entering
//     the island (CS_21202, 7503), 71 a tactical training started
//     (CS_22201), 170 a meowfficer box trained (CS_25002), 34 a ship
//     enhanced (CS_12017), 60 the dorm food supplied (its amount), 400 a
//     guild operation joined, and 182 a Hard Mode stage cleared (with
//     185: its three tasks all name 10101, "Clear any Hard Mode stage");
//   - derived progress: the sub types that are a state are worked out from it, at
//     login (SC_20001 / SC_20201 progress) and on a claim
//     (clientTaskProgress): 1021 the target chapter with its three stars,
//     1017 the ships of the target types (any when empty) at level
//     target_id_2 or more, 36 a ship at level target_id or more, 1010 a
//     ship at 100 affinity, 1012 the affinity of the target ship group, 37
//     the best skill level of the target ship groups;
//
// The local layer can take the Commander's Manual's steps nothing counts as
// done (quests.json manual_autocomplete).
//
// A state reached in the middle of a session shows at the next login (the
// claim checks it anyway); the three stars also come with the retreat's
// SC_13001 (chapterstars.go).

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

// task sub types of this file
const (
	taskSubWinWithShip      = 18 // battles won with a ship of the target_id groups in the fleet
	taskSubShipEnhance      = 34
	taskSubShipLevelAny     = 36   // a ship at level target_id or more
	taskSubSkillLevel       = 37   // the best skill level of the target_id ship groups
	taskSubDormFoodTotal    = 60   // dorm food supplied (the amount)
	taskSubTacticalTraining = 71   // tactical trainings started
	taskSubMeowfficerBox    = 170  // meowfficer boxes trained
	taskSubHardAny          = 182  // Hard Mode stages cleared (target 10101)
	taskSubIslandEnter      = 350  // the island entered
	taskSubGuildOperation   = 400  // guild operations joined
	taskSubPrivateQuarters  = 502  // the Private Quarters entered
	taskSubLectureLevel     = 84   // Lecture Hall level (local)
	taskSubAcademyLevel     = 85   // Canteen or Merchant level (local)
	taskSubOwnPRShip        = 211  // Own PR/DR ship (local)
	taskSubAffinityAny      = 1010 // a ship at 100 affinity
	taskSubAffinityShip     = 1012 // the affinity of the target_id ship group (or any when empty)
	taskSubMaxShipLevel     = 1013 // highest ship level owned (local)
	taskSubShipsAtLevel     = 1017 // ships of target_id types at level target_id_2
	taskSubChapterStars     = 1021 // the target_id chapter with its three stars
	taskSubCampaignStars    = 1026 // total stars across Main Campaign stages (local)
	taskSubLimitBreakCount  = 1027 // ships at Limit Break stage (local)

	taskTypeManual   = 17    // the Commander's Manual
	taskHardAnyStage = 10101 // what every 182 task names
	affinityMax      = 10000 // 100 affinity
)

// questEvents are the live counters' events (motor: always counted).
func questEvents(events ...TaskEvent) []TaskEvent {
	return events
}

// questRecord records live counters' events for a request that has no
// transaction of its own (entering the Private Quarters or the island). A
// failure is logged, never the request's.
func (game *Game) questRecord(client *connection.Client, events ...TaskEvent) {
	events = questEvents(events...)
	if len(events) == 0 {
		return
	}
	err := game.tx(context.Background(), client, func(tx *Tx) error {
		tx.event(events...)
		return nil
	})
	if err != nil {
		logger.WithFields("Quests", logger.FieldValue("commander", client.CommanderID)).Warn(fmt.Sprintf("counting %v: %v", events, err))
	}
}

// questShipWins are a won battle's sub type 18 events, one per ship group
// of the fleet ("Win 1 battle with a Universal Bulin or Prototype Bulin MKII
// in the fleet", target_id the groups); storied are the ships whose win counts
// for their story too (storyShips).
func questShipWins(ships map[uint32]db.Ship, storied map[uint32]bool) []TaskEvent {
	wins := map[uint32]int{}
	var events []TaskEvent
	for id, ship := range ships {
		group := shipGroup(ship.TemplateID)
		at, seen := wins[group]
		if !seen {
			at = len(events)
			wins[group] = at
			events = append(events, TaskEvent{SubType: taskSubWinWithShip, Target: group, Count: 1})
		}
		events[at].Story = events[at].Story || storied[id]
	}
	return questEvents(events...)
}

// questState reads what the derived sub types need, once per request.
type questState struct {
	ctx         context.Context
	queries     *db.Queries
	commanderID uint32

	ships     []db.Ship
	shared    *commanderShips // the ships another pass of the same request read, if any
	skills    []db.ShipSkill
	chapters  map[uint32]db.ChapterProgress
	commander db.Commander
	read      map[string]bool

	shipGroups []db.CommanderShipGroup // motor: the archives' entries

	// motor: the frontier town open when the state first needed it, with the
	// commander's, and that moment (townProgress)
	townTables frontierData
	town       frontierState
	townOpen   bool
	townErr    error
	townAt     time.Time
	// motor: the claimed tasks, the activities' lists and the open
	// activities, read once too (questmore.go)
	claimed []db.ListSubmittedTasksRow
	lists   activityLists
	open    []activityConfig
}

// townProgress is the progress of a task of the frontier town
// (frontierTaskProgress), with the town read once for all the tasks the
// state works out: every one of them looked for the open town among the
// activities and read its state again.
func (s *questState) townProgress(config taskConfig) (uint32, bool, error) {
	if !s.read["town"] {
		s.townAt = time.Now()
		s.townTables, s.town, s.townOpen, s.townErr = openFrontier(s.ctx, s.queries, s.commanderID, s.townAt)
		s.read["town"] = true
	}
	return frontierProgressIn(config, s.townTables, s.town, s.townOpen, s.townErr, s.townAt)
}

func newQuestState(ctx context.Context, queries *db.Queries, commanderID uint32) *questState {
	return &questState{ctx: ctx, queries: queries, commanderID: commanderID, read: map[string]bool{}}
}

func (s *questState) loadCommander() (db.Commander, error) {
	if !s.read["commander"] {
		cmdr, err := s.queries.GetCommander(s.ctx, s.commanderID)
		if err != nil {
			return db.Commander{}, err
		}
		s.commander, s.read["commander"] = cmdr, true
	}
	return s.commander, nil
}

func (s *questState) loadShips() ([]db.Ship, error) {
	if !s.read["ships"] {
		ships, err := dockShips(s.ctx, s.queries, s.commanderID, s.shared)
		if err != nil {
			return nil, err
		}
		s.ships, s.read["ships"] = ships, true
	}
	return s.ships, nil
}

func (s *questState) loadSkills() ([]db.ShipSkill, error) {
	if !s.read["skills"] {
		skills, err := s.queries.ListShipSkillsByCommander(s.ctx, s.commanderID)
		if err != nil {
			return nil, err
		}
		s.skills, s.read["skills"] = skills, true
	}
	return s.skills, nil
}

// loadShipGroups are the entries of the commander's archives.
func (s *questState) loadShipGroups() ([]db.CommanderShipGroup, error) {
	if !s.read["shipGroups"] {
		groups, err := s.queries.ListShipGroups(s.ctx, s.commanderID)
		if err != nil {
			return nil, err
		}
		s.shipGroups, s.read["shipGroups"] = groups, true
	}
	return s.shipGroups, nil
}

func (s *questState) loadChapters() (map[uint32]db.ChapterProgress, error) {
	if !s.read["chapters"] {
		rows, err := s.queries.ListChapterProgress(s.ctx, s.commanderID)
		if err != nil {
			return nil, err
		}
		s.chapters = make(map[uint32]db.ChapterProgress, len(rows))
		for _, row := range rows {
			s.chapters[row.ChapterID] = row
		}
		s.read["chapters"] = true
	}
	return s.chapters, nil
}

// threeStars tells whether a chapter's three stars are achieved: each
// counter at what achieves its star (starNeed), the ones it doesn't have
// counting as met.
func threeStars(chapterID uint32, progress db.ChapterProgress) bool {
	if progress.Progress < 100 {
		return false
	}
	rules, ok := chapterStarRules()[chapterID]
	if !ok {
		return true
	}
	counters := [3]uint32{progress.KillBossCount, progress.KillEnemyCount, progress.TakeBoxCount}
	for i, rule := range rules {
		if rule[0] != 0 && counters[i] < starNeed(rule[0], rule[1]) {
			return false
		}
	}
	return true
}

// progress is a task's progress worked out from the commander's state, ok
// false when its sub type isn't one of these.
func (s *questState) progress(config taskConfig) (uint32, bool, error) {
	if value, ok, err := s.storyProgress(config); ok || err != nil { // motor: a secretary's story (personaltasks.go)
		return value, ok, err
	}
	if manualStepDoneExt(config) { // motor: an extension point (motor_ext.go)
		return config.TargetNum, true, nil
	}
	if value, ok, err := s.manualProgress(config); ok || err != nil { // motor: the Manual's steps that are a state (manualsteps.go)
		return value, ok, err
	}
	if value, ok, err := s.moreProgress(config); ok || err != nil { // motor: the event missions' sub types (questmore.go)
		return value, ok, err
	}
	ids := gamedata.IDs(config.TargetID)
	switch config.SubType {
	case TaskSubTownLevel, TaskSubTownPlace: // motor: the frontier town's level and its worksites' (frontiertown.go)
		return s.townProgress(config) // motor: the town read once for the state's tasks
	case taskSubChapterStars:
		chapters, err := s.loadChapters()
		if err != nil || len(ids) == 0 {
			return 0, true, err
		}
		done := uint32(0)
		for _, id := range ids {
			if row, ok := chapters[id]; ok && threeStars(id, row) {
				done++
			}
		}
		return done, true, nil
	case taskSubShipsAtLevel:
		ships, err := s.loadShips()
		if err != nil {
			return 0, true, err
		}
		levels := gamedata.IDs(config.TargetID2)
		if len(levels) == 0 {
			return 0, true, nil
		}
		count := uint32(0)
		for _, ship := range ships {
			if ship.Level >= levels[0] && (len(ids) == 0 || slices.Contains(ids, shipStatistics[ship.TemplateID].Type)) {
				count++
			}
		}
		return count, true, nil
	case taskSubShipLevelAny:
		ships, err := s.loadShips()
		if err != nil || len(ids) == 0 {
			return 0, true, err
		}
		for _, ship := range ships {
			if ship.Level >= ids[0] {
				return config.TargetNum, true, nil
			}
		}
		return 0, true, nil
	case taskSubAffinityAny:
		ships, err := s.loadShips()
		if err != nil {
			return 0, true, err
		}
		for _, ship := range ships {
			if ship.Intimacy >= affinityMax {
				return config.TargetNum, true, nil
			}
		}
		return 0, true, nil
	case taskSubAffinityShip:
		ships, err := s.loadShips()
		if err != nil {
			return 0, true, err
		}
		best := uint32(0)
		for _, ship := range ships {
			if len(ids) == 0 || slices.Contains(ids, shipGroup(ship.TemplateID)) {
				best = max(best, ship.Intimacy)
			}
		}
		return best, true, nil
	case taskSubSkillLevel:
		ships, err := s.loadShips()
		if err != nil {
			return 0, true, err
		}
		skills, err := s.loadSkills()
		if err != nil {
			return 0, true, err
		}
		wanted := map[uint32]bool{}
		for _, ship := range ships {
			if len(ids) == 0 || slices.Contains(ids, shipGroup(ship.TemplateID)) {
				wanted[ship.ID] = true
			}
		}
		best := uint32(0)
		for _, skill := range skills {
			if wanted[skill.ShipID] {
				best = max(best, skill.Level)
			}
		}
		return best, true, nil
	case TaskSubLevel: // motor: commander level
		cmdr, err := s.loadCommander()
		if err != nil {
			return 0, true, err
		}
		return cmdr.Level, true, nil
	case TaskSubClearStage: // motor: chapter cleared (Progress >= 100)
		chapters, err := s.loadChapters()
		if err != nil || len(ids) == 0 {
			return 0, true, err
		}
		done := uint32(0)
		for _, id := range ids {
			if row, ok := chapters[id]; ok && row.Progress >= 100 {
				done++
			}
		}
		return done, true, nil
	case taskSubAcademyLevel: // motor: fixes Canteen / Merchant Lv.X tasks (22013, 23043...)
		cmdr, err := s.loadCommander()
		if err != nil {
			return 0, true, err
		}
		return max(cmdr.OilFieldLevel, cmdr.GoldFieldLevel), true, nil
	case taskSubLectureLevel: // motor: fixes Lecture Hall Lv.X task (23095)
		cmdr, err := s.loadCommander()
		if err != nil {
			return 0, true, err
		}
		return cmdr.ClassFieldLevel, true, nil
	case taskSubMaxShipLevel: // motor: fixes "Possess 1 Lv.X+ shipgirl" (22021...)
		ships, err := s.loadShips()
		if err != nil {
			return 0, true, err
		}
		best := uint32(0)
		for _, ship := range ships {
			// motor, 2026-11-30: a target_id names the ship groups ("Get
			// Portland to Level 30"); any ship counted before
			if len(ids) == 0 || slices.Contains(ids, shipGroup(ship.TemplateID)) {
				best = max(best, ship.Level)
			}
		}
		return best, true, nil
	case taskSubCampaignStars: // motor: fixes "Gain N stars across Main Campaign stages" (22018...)
		chapters, err := s.loadChapters()
		if err != nil {
			return 0, true, err
		}
		if lax, ok := taskStarsCountExt(chapters); ok { // motor: an extension point (motor_ext.go)
			return lax, true, nil
		}
		// motor: the stars achieved (Chapter:Ctor, ChapterConst.IsAchieved) on
		// the Main Campaign's normal maps only (Map.SCENARIO), as the task
		// says; a chapter without star rules has none
		total := uint32(0)
		for id, row := range chapters {
			if chapterQuotaRules()[id].mapType != mapTypeScenario {
				continue
			}
			total += chapterStarsAchieved(id, row)
		}
		return total, true, nil
	case taskSubLimitBreakCount: // motor: fixes "Possess N shipgirls at Limit Break stage X" (22031...)
		ships, err := s.loadShips()
		if err != nil {
			return 0, true, err
		}
		if lax, ok := taskLimitBreaksCountExt(ships); ok { // motor: an extension point (motor_ext.go)
			return lax, true, nil
		}
		// motor: target_id 3, 4 and 5 are Limit Break stages 1, 2 and 3 (the
		// four 1027 tasks of task_data_template: 22031 "stage 1" target 3,
		// 22044 "stage 2" 4, 22051 and 22061 "stage 3" 5), the stage X ship
		// has template % 10 = X + 1
		minStage := uint32(2)
		if len(ids) > 0 && ids[0] >= 3 {
			minStage = ids[0] - 1
		}
		count := uint32(0)
		for _, ship := range ships {
			if ship.TemplateID%10 >= minStage {
				count++
			}
		}
		return count, true, nil
	case TaskSubShipGroups: // motor: the ships registered in the Library (blueprintresearch.go); before, only the login counted them
		groups, err := s.loadShipGroups()
		return shipGroupsCounted(config, groups), true, err
	case taskSubOwnPRShip: // motor: fixes "Obtain any PR/DR shipgirl" (22068...)
		ships, err := s.loadShips()
		if err != nil {
			return 0, true, err
		}
		count := uint32(0)
		for _, ship := range ships {
			if researchBlueprintItems[shipGroup(ship.TemplateID)] != 0 {
				count++
			}
		}
		return count, true, nil
	}
	return 0, false, nil
}

// questListProgress is the progress SC_20001 / SC_20201 show for a task: the
// stored one, or the derived one when higher (up to the target).
func (s *questState) questListProgress(config taskConfig, stored uint32) uint32 {
	derived, ok, err := s.progress(config)
	if err != nil || !ok || derived <= stored {
		return stored
	}
	return min(derived, config.TargetNum)
}
