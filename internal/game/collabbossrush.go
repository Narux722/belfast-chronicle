package game

// The DATE A LANE collab boss rush (ACTIVITY_TYPE_BOSS_RUSH_DAL_COLLAB, 132;
// r10's 50256). Its config_data are six sectors
// (extraenemy_series_template, CollabrateBossRushSeriesData), each with a
// Normal and a Hard series (activity_series_enemy_id[diff]) fought as a boss
// rush's (bossrush.go), with the same requests [client:
// controller/command/activity/bossrushtracingcommand.lua,
// bossrushsettlementcommand.lua]:
//
//  1. CS_11202 cmd 1: arg1 the series of the difficulty chosen
//     (GetActivitySeriesID: 4001 is sector 1's Normal), arg2 the mode,
//     arg_list the fleets. The sector must be unlocked as the page shows it
//     (IsPlayerUnlock): the bosses of the sectors before it (pre_chapter)
//     dead and each of them cleared at least once by the commander.
//  2. Each battle is a CS_40001 / CS_40003 of system 18
//     (SYSTEM_BOSS_RUSH_COLLABRATE, BattleGateBossRushCollabrate), which
//     costs and gives what system 12 does: battle_cost_template 18 has the
//     same oil_cost, enter_energy_cost, ship_exp_award, user_exp_award and
//     cat_exp_award as 12 (bossRushPaysCosts).
//  3. CS_11202 cmd 2: SC_40009 with system 18 and arg1 the series traced
//     (ConcludeEXP looks the sector up by it), then the reply's award_list
//     (pass_awards_display, plus additional_awards_display with several
//     fleets). On a win the client adds the sector to data1_list
//     (CollabrateBossRushActivity:AddPassSeries; AddUsedBonus is for the
//     other boss rushes only), which the server stores the same way: the
//     sectors' boss HP count those wins (handleCollabBossRushData) and the
//     page reads the commander's own clears from it (HasPlayerDefeatSeries).
//     No sortie count (count 0) and no data2: data2 1 would make the main
//     scene settle at login (HasAwards, MainReceiveBossRushAwardsSequence).
//
// The pass awards carry the event's PT: Battle Contributions (resource 588,
// the PT ranking 50258) and the Nightmare Rhapsody page's Trust (587, the PT
// page 50253), which grantDrops credits as any resource PT (creditResourcePT).
//
// "Seize full control of Anomalous Area - Sector N" (sub_type 426,
// TASK_SUB_TYPE_COLLAB_BOSS_RUSH_DEFEAT, 50252's 24702-24707) is counted by
// the client: 1 once the sector whose boss is target_id has a death time
// [client: model/vo/task/task.lua getProgress, GetBossTimeStamp ~= 0]; the
// server works it out the same way when it is claimed (clienttaskprogress.go).
//
// The gametip dal_chapter_tip says the control bars fall with the Battle
// Contributions the server's players earn, the seized sector's reward goes
// by mail to who took part (extraenemy_template reward) and, to who never
// cleared it, as a mission (replace_task). Here the bars fall one HP per
// clear, as handleCollabBossRushData counts them, so the commander always
// took part: the clear that seizes a sector mails its reward
// (collabsectormail.go).

import (
	"context"
	"slices"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// const.lua SYSTEM_BOSS_RUSH_COLLABRATE: a collab series' battle
const systemBossRushCollab = 18

// TaskSubCollabBossDefeat is TASK_SUB_TYPE_COLLAB_BOSS_RUSH_DEFEAT: 1 once
// the collab sector whose boss is target_id (extraenemy_template) died.
const TaskSubCollabBossDefeat = 426

var errCollabSectorLocked error = refusal{"sector locked: a sector before it not seized or never cleared", resultFailed}

// bossRushPaysCosts tells whether a series' battle of system costs oil and
// morale and gives exp, drops and meowfficer exp: 12 and 18 do, 13 doesn't
// [client: sharecfg/battle_cost_template.lua 12, 13 and 18].
func bossRushPaysCosts(system uint32) bool {
	return system == systemBossRush || system == systemBossRushCollab
}

// collabSectorOf is the sector (a config_data entry) of the collab activity
// whose Normal or Hard series is series [client:
// bossrushsettlementcommand.lua ConcludeEXP, activity_series_enemy_id].
func collabSectorOf(config activityConfig, series uint32) (uint32, bool) {
	for _, sector := range gamedata.IDs(config.ConfigData) {
		if slices.Contains(extraEnemySeriesConfigs[sector].ActivitySeriesEnemyID, series) {
			return sector, true
		}
	}
	return 0, false
}

// collabBossRates are the HP left of each sector's boss (bossHpRate), by
// sector of the activity's config_data: one HP per clear of the sector by any
// commander of the server, the sectors listed in data1_list (see
// activitybosses.go). no source:
// the gametip dal_chapter_tip speaks of Battle Contributions, in a unit the
// client doesn't give.
func collabBossRates(ctx context.Context, q *db.Queries, config activityConfig) (map[uint32]uint32, error) {
	lists, err := q.ListActivityData1Lists(ctx, config.ID)
	if err != nil {
		return nil, err
	}
	wins := map[uint32]uint32{}
	for _, list := range lists {
		for _, sector := range list {
			wins[sector]++
		}
	}
	rates := map[uint32]uint32{}
	for _, sector := range gamedata.IDs(config.ConfigData) {
		boss := extraEnemySeriesConfigs[sector].BossID
		if len(boss) == 0 {
			continue
		}
		hp := extraEnemyConfigs[boss[0]].HP
		rates[sector] = bossHpRate(hp, collabClearsExt(hp, wins[sector])) // motor: an extension point (motor_ext.go), collab_boss_rush.json
	}
	return rates, nil
}

// collabBossesDead are the sectors whose boss died: its HP at 0, or a death
// time already given to the client (SC_26082 death, which the page and task
// 426 read: CollabrateBossRushSeriesData:IsPass, GetBossTimeStamp).
func collabBossesDead(ctx context.Context, q *db.Queries, config activityConfig) (map[uint32]bool, error) {
	rates, err := collabBossRates(ctx, q, config)
	if err != nil {
		return nil, err
	}
	marks, err := q.ListActivityBossMarks(ctx, config.ID)
	if err != nil {
		return nil, err
	}
	dead := map[uint32]bool{}
	for sector, rate := range rates {
		boss := extraEnemySeriesConfigs[sector].BossID[0]
		dead[sector] = rate == 0 || slices.ContainsFunc(marks, func(m db.ActivityBossMark) bool {
			return m.BossID == boss && m.Mark == 0
		})
	}
	return dead, nil
}

// collabSectorUnlocked tells whether the commander may fight sector
// (CollabrateBossRushSeriesData:IsPlayerUnlock): no sector before it, or
// each one's boss dead and cleared by the commander (in its data1_list).
func collabSectorUnlocked(ctx context.Context, q *db.Queries, commanderID uint32, config activityConfig, sector uint32) (bool, error) {
	pre := extraEnemySeriesConfigs[sector].PreChapter
	if len(pre) == 0 || pre[0] == 0 {
		return true, nil
	}
	dead, err := collabBossesDead(ctx, q, config)
	if err != nil {
		return false, err
	}
	state, err := activityState(ctx, q, commanderID, config)
	if err != nil {
		return false, err
	}
	for _, id := range pre {
		if !dead[id] || !slices.Contains(state.Data1List, id) {
			return false, nil
		}
	}
	return true, nil
}

// collabBossRushTrace starts a sector's series (cmd 1).
func (game *Game) collabBossRushTrace(client *connection.Client, config activityConfig, req *protobuf.CS_11202, tables *bossRushTables) error {
	id, mode := req.GetArg1(), req.GetArg2()
	sector, inActivity := collabSectorOf(config, id)
	series, ok := tables.series[id]
	switch {
	case !inActivity || !ok || len(series.ExpeditionID) == 0:
		return errBossRushSeries
	case (mode != bossRushSingle && mode != bossRushMultiple) || len(req.GetArgList()) == 0:
		return errBossRushMode
	}
	err := game.tx(context.Background(), client, func(tx *Tx) error {
		unlocked, err := collabSectorUnlocked(tx.ctx, tx.Queries, tx.commanderID, config, sector)
		if err != nil {
			return err
		}
		if !unlocked {
			return errCollabSectorLocked
		}
		return tx.spendOilUpTo(series.Oil)
	})
	if err != nil {
		return err
	}
	bossRushRuns[client.CommanderID] = &bossRushRun{
		activity: config.ID, series: id, mode: mode, system: systemBossRushCollab,
		expeditions: series.ExpeditionID, shipTypes: map[uint32]bool{},
	}
	logger.WithFields("BossRush", logger.FieldValue("act_id", config.ID), logger.FieldValue("sector", sector),
		logger.FieldValue("series", id), logger.FieldValue("mode", mode),
	).Info("collab series started")
	return nil
}

// collabBossRushSettle ends the sector's series being fought (cmd 2):
// SC_40009 with its battles goes ahead of the reply and, when the last
// battle was won, the sector joins data1_list, the series' end-of-battle oil
// is taken and its awards given. The clear that empties the sector's boss
// HP is its death time.
func (game *Game) collabBossRushSettle(client *connection.Client, config activityConfig, tables *bossRushTables) ([]*protobuf.DROPINFO, error) {
	run := bossRushRuns[client.CommanderID]
	if run == nil || run.activity != config.ID || len(run.battles) == 0 {
		return nil, errBossRushNoSeries
	}
	sector, _ := collabSectorOf(config, run.series)
	series := tables.series[run.series]
	passed := run.won && len(run.battles) == len(run.expeditions)
	var awards []*protobuf.DROPINFO
	now := time.Now()
	err := game.tx(context.Background(), client, func(tx *Tx) error {
		results := make([]*protobuf.SC_40004, len(run.battles))
		for i, battle := range run.battles {
			results[i] = battle.result
		}
		// ActivityProxy's 40009 listener keeps it for the settlement
		tx.push(&protobuf.SC_40009{Re40004: results, System: proto.Uint32(run.system), Arg1: proto.Uint32(run.series)})
		if !passed || sector == 0 {
			return nil
		}
		awards = bossRushAwards(series.PassAwards, nil)
		if run.mode == bossRushMultiple {
			awards = bossRushAwards(series.ExtraAwards, awards)
		}
		// twice the trust with Kurumi afloat, in the last fleet when there are
		// several (JP notice of 2025-11-20; eventshipbonus.go)
		awards = fleetTrust(awards, run.battles[len(run.battles)-1].fleet, now)
		if err := tx.grantDrops(awards); err != nil {
			return err
		}
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		state.Data1List = append(state.Data1List, sector)
		if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
			return err
		}
		oil := uint32(0)
		for _, battle := range run.battles {
			oil += battle.endOil
		}
		if err := tx.spendOilUpTo(oil); err != nil {
			return err
		}
		boss := extraEnemySeriesConfigs[sector].BossID
		if len(boss) == 0 {
			return nil
		}
		rates, err := collabBossRates(tx.ctx, tx.Queries, config)
		if err != nil {
			return err
		}
		reached, err := tx.reachBossMarks(config.ID, boss[0], rates[sector], []uint32{0}, now)
		if err != nil {
			return err
		}
		return tx.collabSectorMail(config, sector, boss[0], reached, now)
	})
	if err != nil {
		return nil, err
	}
	delete(bossRushRuns, client.CommanderID)
	logger.WithFields("BossRush", logger.FieldValue("act_id", config.ID), logger.FieldValue("sector", sector),
		logger.FieldValue("series", run.series), logger.FieldValue("battles", len(run.battles)),
		logger.FieldValue("passed", passed), logger.FieldValue("awards", len(awards)),
	).Info("collab series settled")
	return awards, nil
}

// collabBossDefeatProgress is a TaskSubCollabBossDefeat task's progress as
// the client counts it: 1 when the running collab activity's sector whose
// boss is target_id died, 0 otherwise or without the activity.
func collabBossDefeatProgress(ctx context.Context, q *db.Queries, config taskConfig, now time.Time) (uint32, error) {
	target := gamedata.IDs(config.TargetID)
	if len(target) == 0 {
		return 0, nil
	}
	for _, activity := range openActivities(now) {
		if activity.Type != activityTypeBossRushDalCollab {
			continue
		}
		for _, sector := range gamedata.IDs(activity.ConfigData) {
			boss := extraEnemySeriesConfigs[sector].BossID
			if len(boss) == 0 || boss[0] != target[0] {
				continue
			}
			dead, err := collabBossesDead(ctx, q, activity)
			if err != nil || !dead[sector] {
				return 0, err
			}
			return 1, nil
		}
	}
	return 0, nil
}
