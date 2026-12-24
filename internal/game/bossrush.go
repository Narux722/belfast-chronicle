package game

// Boss rush (local): ACTIVITY_TYPE_BOSSRUSH (93, Veritas Academy's 51402),
// its EX ranking (EXTRA_BOSSRUSH_RANK, 94, 51403), the PT ranking
// (PT_RANK, 16, 51407) and the story battles of its story mode
// (SYSTEM_PERFORM). Nothing was captured: everything here follows the EN
// Lua (AzurLaneTools/AzurLaneLuaScripts) and the tables.
//
// A series (activity_series_enemy, the activity's config_data) is a chain
// of battles, one per expedition_id, fought one after the other:
//
//  1. BossRushTracingCommand sends CS_11202 cmd 1: arg1 the series, arg2
//     the mode (BossRushSeriesData.MODE: 1 one fleet for every battle, 2 a
//     fleet per battle, the "Coalition Battle"), arg_list the main fleets,
//     arg_list2 the submarine one. On result 0 the client takes the series'
//     oil itself and keeps the series being fought in memory
//     (ActivityProxy:GetBossRushRuntime). The series must be unlocked
//     (pre_chapter passed) and an S.P. series have sorties left today
//     (count a day, data1_list).
//  2. Each battle is a CS_40001 / CS_40003 of system 12 (13 for an EX
//     series, type 3) whose data is the next expedition. BattleGateBossRush
//     only reads mvp and result from SC_40004: the exp, the drops and the
//     commander exp of every battle come together, once the series is over,
//     in SC_40009 (re40004, one SC_40004 per battle in order, system, arg1
//     the series), which ConcludeEXP adds to the ships, the bag and the
//     player. Belfast stores them at each CS_40003 and sends the list ahead
//     of the settlement's reply. An EX battle is only sent when won, and
//     each one's score is pushed in SC_24100 (act_id the boss rush), which
//     the EX ranking activity keeps the best total of (data1).
//  3. BossRushSettlementCommand sends CS_11202 cmd 2 when the series ends (a
//     loss, or the last battle won; an EX loss isn't settled). On result 0
//     the client reads the SC_40009 it got (settlementData) and, when the
//     last battle was won, marks the series passed (data2_list with one
//     fleet, data3_list with several), counts a sortie of the day
//     (data1_list, by config_data index) and shows award_list:
//     pass_awards_display, plus additional_awards_display with several
//     fleets (the entries of count 0 only show what the battles drop).
//     number[1] would be the Operational Handover record of the series: 0,
//     belfast has no handover for boss rushes.
//
// The battles count for the event's missions: wins and bosses with the
// expedition as target (25751, 25753-25755: "Clear stages in ..."), the
// enemies sunk by template id (sub type 12, 25752), the first EX battle
// (108, 29206) and a series cleared with several fleets without some ship
// types (107, 29201-29205: target [[the types], series]). The story mode's
// battles (SYSTEM_PERFORM, stages 2079601/2079602) count as wins too; its
// stories are read with CS_11017 like any other.
//
// The PT (Romantic Grail) comes from the pass awards; the battles drop
// their expedition's award_display (coins, a design, a gear part).

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"math/rand/v2"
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

// ActivityConst.ACTIVITY_TYPE_* of this file
const (
	activityTypePtRank            = 16 // PT_RANK: data1 the PT earned
	activityTypeBossRank          = 46 // BOSS_RANK: data1 the contribution, the resource config_id
	activityTypeExtraBossRushRank = 94 // EXTRA_BOSSRUSH_RANK: data1 the best EX score
)

// const.lua SYSTEM_* of this file
const (
	systemPerform    = 7  // a story mode battle (BattleGatePerform)
	systemBossRush   = 12 // a series' battle (BattleGateBossRush)
	systemBossRushEX = 13 // an EX series' battle (BattleGateBossRushEX)
)

// task sub types of this file
const (
	TaskSubDefeatEnemyID = 12  // enemies sunk, target: the enemy template id (kill_id_list)
	TaskSubBossRushMulti = 107 // a series cleared with several fleets, target [[ship types not used], series]
	TaskSubBossRushEX    = 108 // an EX battle won, target: its number in the series
)

// BossRushSeriesData.MODE and .TYPE
const (
	bossRushSingle   = 1
	bossRushMultiple = 2
	bossRushTypeSP   = 2
	bossRushTypeEX   = 3
)

// PowerRank.TYPE_* of the rankings this file answers
const (
	rankPT       = 3
	rankActBoss  = 7
	rankBossRush = 10
)

// a boss rush activity's key-value lists
const (
	bossRushPassedSingle = 1 // the series passed with one fleet: data2_list
	bossRushPassedMulti  = 2 // with several fleets: data3_list
	bossRushSorties      = 3 // the day's sorties of each series, item 0 the day (unix): data1_list
)

// activity_series_enemy row (BossRushSeriesData)
type bossRushSeriesRow struct {
	Type         uint32          `json:"type"`
	PreChapter   uint32          `json:"pre_chapter"`
	Count        uint32          `json:"count"` // an S.P. series' sorties a day
	Oil          uint32          `json:"oil"`   // what the client takes on cmd 1
	ExpeditionID []uint32        `json:"expedition_id"`
	PassAwards   json.RawMessage `json:"pass_awards_display"`
	ExtraAwards  json.RawMessage `json:"additional_awards_display"`
	OilLimit     json.RawMessage `json:"use_oil_limit"` // [main, submarine], 0 none
	ExCount      json.RawMessage `json:"ex_count"`      // an EX series' score parameters
}

// bossRushTables are activity_series_enemy and its expeditions' drops, read
// on first use.
type bossRushTables struct {
	series map[uint32]bossRushSeriesRow
	drops  map[uint32][][]uint32 // expedition_data_template award_display
}

var bossRushData = sync.OnceValues(func() (*bossRushTables, error) {
	tables := &bossRushTables{drops: map[uint32][][]uint32{}}
	var expeditions map[uint32]struct {
		AwardDisplay json.RawMessage `json:"award_display"`
	}
	err := gamedata.LoadAll(
		gamedata.Load("activity_series_enemy", &tables.series),
		gamedata.Load("expedition_data_template", &expeditions),
	)
	if err != nil {
		return nil, err
	}
	for _, series := range tables.series {
		for _, id := range series.ExpeditionID {
			var drops [][]uint32
			if json.Unmarshal(expeditions[id].AwardDisplay, &drops) == nil {
				tables.drops[id] = drops
			}
		}
	}
	return tables, nil
})

// bossRushTablesOrLog is bossRushData, nil (logged) when it can't be read.
func bossRushTablesOrLog() *bossRushTables {
	tables, err := bossRushData()
	if err != nil {
		logger.WithFields("BossRush").Warn(err.Error())
		return nil
	}
	return tables
}

// bossRushBattle is a battle of the series being fought.
type bossRushBattle struct {
	result *protobuf.SC_40004 // as SC_40009 re40004 lists it
	endOil uint32             // the oil the client takes for it once the series is won
	fleet  companionFleet     // motor: who fought it, for the series' points (eventshipbonus.go)
}

// bossRushRun is the series a commander is fighting, from cmd 1 to cmd 2
// (the client keeps it in memory too: ActivityProxy:GetBossRushRuntime).
type bossRushRun struct {
	activity, series, mode, system uint32
	expeditions                    []uint32
	battles                        []bossRushBattle
	won                            bool     // the last battle was won
	main                           []uint32 // the ships of the battle begun (CS_40001)
	shipTypes                      map[uint32]bool
	exScore                        uint32    // the EX scores of this run
	started                        time.Time // motor: the handover's record (bossrushauto.go)
}

// next is the expedition of the battle to fight, 0 when the series is over.
func (run *bossRushRun) next() uint32 {
	if len(run.battles) >= len(run.expeditions) || (len(run.battles) > 0 && !run.won) {
		return 0
	}
	return run.expeditions[len(run.battles)]
}

// bossRushRuns are the series being fought, by commander; bossRushMu guards
// them and serializes the boss rush requests.
var (
	bossRushMu   sync.Mutex
	bossRushRuns = map[uint32]*bossRushRun{}
)

var (
	errBossRushSeries   error = refusal{"not a series of the activity", resultFailed}
	errBossRushMode     error = refusal{"unknown mode or no fleet", resultFailed}
	errBossRushLocked   error = refusal{"series locked: pre_chapter not passed", resultFailed}
	errBossRushSorties  error = refusal{"no S.P. sortie left today", resultFailed}
	errBossRushNoSeries error = refusal{"no series being fought", resultFailed}
	errBossRushStage    error = refusal{"not the series' next battle", resultFailed}
)

// bossRushOperation answers a boss rush's CS_11202: cmd 1 starts a series,
// cmd 2 settles it.
func (game *Game) bossRushOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	bossRushMu.Lock()
	defer bossRushMu.Unlock()
	tables := bossRushTablesOrLog()
	var err error
	reply := &protobuf.SC_11203{Result: result(nil)}
	switch {
	case tables == nil:
		err = errEventPageData
	case req.GetCmd() == 1:
		err = game.bossRushTrace(client, config, req, tables)
	case req.GetCmd() == 2:
		reply.AwardList, err = game.bossRushSettle(client, config, tables)
		reply.Number = takeBossRushRecord(client.CommanderID) // motor: the handover's record (bossrushauto.go)
	default:
		err = errEventPageCmd
	}
	if refused(err) {
		logActivityRefusal(req, config, true, err)
		return client.Send(&protobuf.SC_11203{Result: result(err)})
	}
	if err != nil {
		return err
	}
	return client.Send(reply)
}

// bossRushTrace starts a series (cmd 1).
func (game *Game) bossRushTrace(client *connection.Client, config activityConfig, req *protobuf.CS_11202, tables *bossRushTables) error {
	if config.Type == activityTypeBossRushDalCollab { // motor: the DATE A LANE collab's sectors (collabbossrush.go)
		return game.collabBossRushTrace(client, config, req, tables)
	}
	id, mode := req.GetArg1(), req.GetArg2()
	series, ok := tables.series[id]
	switch {
	case !slices.Contains(gamedata.IDs(config.ConfigData), id) || !ok || len(series.ExpeditionID) == 0:
		return errBossRushSeries
	case (mode != bossRushSingle && mode != bossRushMultiple) || len(req.GetArgList()) == 0:
		return errBossRushMode
	}
	now := time.Now()
	err := game.tx(context.Background(), client, func(tx *Tx) error {
		passed, err := bossRushPassed(tx.ctx, tx.Queries, tx.commanderID, config.ID)
		if err != nil {
			return err
		}
		if series.PreChapter != 0 && !passed[series.PreChapter] {
			return errBossRushLocked
		}
		if series.Type == bossRushTypeSP && series.Count > 0 {
			sorties, err := bossRushSortiesToday(tx.ctx, tx.Queries, tx.commanderID, config.ID, now)
			if err != nil {
				return err
			}
			if sorties[id] >= series.Count {
				return errBossRushSorties
			}
		}
		// motor: a coalition replayed from the War Archives costs its
		// tickets, as the client takes them (coalitiontickets.go)
		if err := tx.chargeCoalition(config.ID, id); err != nil {
			return err
		}
		return tx.spendOilUpTo(series.Oil)
	})
	if err != nil {
		return err
	}
	system := uint32(systemBossRush)
	if series.Type == bossRushTypeEX {
		system = systemBossRushEX
	}
	bossRushRuns[client.CommanderID] = &bossRushRun{
		activity: config.ID, series: id, mode: mode, system: system,
		expeditions: series.ExpeditionID, shipTypes: map[uint32]bool{},
		started: now, // motor: (bossrushauto.go)
	}
	logger.WithFields("BossRush", logger.FieldValue("act_id", config.ID), logger.FieldValue("series", id),
		logger.FieldValue("mode", mode), logger.FieldValue("fleets", len(req.GetArgList())+len(req.GetArgList2())),
	).Info("series started")
	return nil
}

// spendOilUpTo takes amount oil, or nothing when the commander has less:
// the client checks its own oil before it asks, a server short of it (out
// of step with the client) mustn't block the series.
func (tx *Tx) spendOilUpTo(amount uint32) error {
	if err := tx.SpendResource(ResourceOil, amount); err != nil && !errors.Is(err, ErrNotEnough) {
		return err
	}
	return nil
}

// bossRushPassed are the series passed of a boss rush activity, with any
// number of fleets.
func bossRushPassed(ctx context.Context, q *db.Queries, commanderID, activityID uint32) (map[uint32]bool, error) {
	passed := map[uint32]bool{}
	for _, list := range []uint32{bossRushPassedSingle, bossRushPassedMulti} {
		rows, err := q.ActivityKeyList(ctx, commanderID, activityID, list)
		if err != nil {
			return nil, err
		}
		for id := range rows {
			passed[id] = true
		}
	}
	return passed, nil
}

// bossRushSortiesToday are the series' sorties of the server day (the
// client zeroes data1_list at midnight, ZeroHourCommand).
func bossRushSortiesToday(ctx context.Context, q *db.Queries, commanderID, activityID uint32, now time.Time) (map[uint32]uint32, error) {
	rows, err := q.ActivityKeyList(ctx, commanderID, activityID, bossRushSorties)
	if err != nil {
		return nil, err
	}
	if int64(rows[0]) != startOfDay(now).Unix() {
		return map[uint32]uint32{}, nil
	}
	delete(rows, 0)
	return rows, nil
}

// addBossRushSortie counts a series' sortie of the day.
func (tx *Tx) addBossRushSortie(activityID, series uint32, now time.Time) error {
	sorties, err := bossRushSortiesToday(tx.ctx, tx.Queries, tx.commanderID, activityID, now)
	if err != nil {
		return err
	}
	if len(sorties) == 0 {
		// a new day: the counts start again
		rows, err := tx.ActivityKeyList(tx.ctx, tx.commanderID, activityID, bossRushSorties)
		if err != nil {
			return err
		}
		for key := range rows {
			if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, activityID, bossRushSorties, key, 0); err != nil {
				return err
			}
		}
		if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, activityID, bossRushSorties, 0, uint32(startOfDay(now).Unix())); err != nil {
			return err
		}
	}
	return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, activityID, bossRushSorties, series, sorties[series]+1)
}

// bossRushRunFor is the commander's series being fought whose next battle is
// expedition of system, nil if there is none.
func bossRushRunFor(commanderID, system, expedition uint32) *bossRushRun {
	run := bossRushRuns[commanderID]
	if run == nil || run.system != system || run.next() == 0 || run.next() != expedition {
		return nil
	}
	return run
}

// beginBossRush starts a series' battle (BattleGateBossRush.Entrance,
// CS_40001 system 12 / 13): data must be the series' next expedition. A
// system 12 battle costs the main fleet's start oil and the ships' morale
// (battle_cost_template 12 oil_cost and enter_energy_cost; 13 has neither),
// as the client takes them on result 0.
func (game *Game) beginBossRush(client *connection.Client, req *protobuf.CS_40001) error {
	bossRushMu.Lock()
	defer bossRushMu.Unlock()
	ctx := context.Background()
	run := bossRushRunFor(client.CommanderID, req.GetSystem(), req.GetData())
	if run == nil {
		logger.WithFields("BossRush", logger.FieldValue("system", req.GetSystem()), logger.FieldValue("expedition", req.GetData())).Warn("battle refused: " + errBossRushStage.Error())
		return client.Send(&protobuf.SC_40002{Result: result(errBossRushStage)})
	}
	byID, err := shipsByID(ctx, game.DB.Queries, client.CommanderID, req.GetShipIdList())
	if err != nil {
		return err
	}
	if bossRushPaysCosts(req.GetSystem()) { // motor: and the collab's system 18 (collabbossrush.go)
		err = game.tx(ctx, client, func(tx *Tx) error {
			if err := tx.spendOilUpTo(battleStartOil(byID)); err != nil {
				return err
			}
			for _, id := range req.GetShipIdList() {
				ship, ok := byID[id]
				if !ok {
					continue
				}
				ship.Energy -= min(ship.Energy, battleConsumeEnergy)
				if err := saveShipBattleState(tx, ship); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	run.main = nil
	for _, id := range req.GetShipIdList() {
		if ship, ok := byID[id]; ok {
			run.main = append(run.main, id)
			run.shipTypes[ownableShips[ship.TemplateID].Type] = true
		}
	}
	return client.Send(&protobuf.SC_40002{Result: result(nil), Key: proto.Uint32(rand.Uint32N(10000))})
}

// finishBossRush settles a series' battle (BattleGateBossRush.Exit,
// CS_40003 system 12 / 13). Its exp (system 12 only), drops (a win) and
// meowfficer exp are given now and kept for SC_40009; the reply only
// carries the MVP, which is all the gate reads. An EX win pushes its score
// (SC_24100) and raises the EX ranking's best.
func (game *Game) finishBossRush(client *connection.Client, req *protobuf.CS_40003) error {
	bossRushMu.Lock()
	defer bossRushMu.Unlock()
	ctx := context.Background()
	run := bossRushRunFor(client.CommanderID, req.GetSystem(), req.GetData())
	expedition, known := expeditionTemplates[req.GetData()]
	tables := bossRushTablesOrLog()
	if run == nil || !known || tables == nil {
		logger.WithFields("BossRush", logger.FieldValue("system", req.GetSystem()), logger.FieldValue("expedition", req.GetData())).Warn("battle result refused: " + errBossRushStage.Error())
		return client.Send(&protobuf.SC_40004{Result: result(errBossRushStage)})
	}
	stage := uint32(len(run.battles) + 1)
	score := min(req.GetScore(), scoreS)
	win := score > scoreC

	statShips := make([]uint32, len(req.GetStatistics()))
	for i, stat := range req.GetStatistics() {
		statShips[i] = stat.GetShipId()
	}
	byID, err := shipsByID(ctx, game.DB.Queries, client.CommanderID, statShips)
	if err != nil {
		return err
	}
	commander, err := game.DB.GetCommander(ctx, client.CommanderID)
	if err != nil {
		return err
	}
	for _, ship := range byID {
		run.shipTypes[ownableShips[ship.TemplateID].Type] = true
	}

	events := bossRushWinEvents(req, expedition, score, stage)
	mvp := battleMVP(req.GetStatistics(), byID)
	flagship := uint32(0)
	if len(run.main) > 0 {
		flagship = run.main[0]
	}
	if mvp == 0 {
		// an EX battle's CS_40003 has no statistics: the flagship, whose
		// painting the EX result shows (BossRushEXBattleResultLayer)
		mvp = flagship
	}
	outcome := &protobuf.SC_40004{Result: result(nil), Mvp: proto.Uint32(mvp), PlayerExp: proto.Uint32(0)}
	var ships battleShips
	if bossRushPaysCosts(req.GetSystem()) { // motor: and the collab's system 18 (collabbossrush.go)
		skillExp, err := battleExpSkills(ctx, game.DB.Queries, client.CommanderID, byID) // motor: the EXP skills of the ships that fought (expskills.go)
		if err != nil {
			return err
		}
		ships = settleBattleShips(req.GetStatistics(), byID, func(ship db.Ship) uint32 {
			return shipBattleExp(expedition, 1+skillExp(ship)/100, score, ship, ship.ID == flagship, ship.ID == mvp)
		}, win, mvp)
		events = append(events, ships.events...)
		outcome.ShipExpList = ships.exps
		outcome.PlayerExp = proto.Uint32(playerBattleExpExt(expedition.Level, score, battleExpOfFleet(uint32(len(ships.updated))), commander.Level, battleExp.playerGaps, 1)) // motor: an extension point (motor_ext.go)
		if win {
			outcome.DropInfo = bossRushDrops(tables.drops[req.GetData()], expedition)
		}
	}
	endOil := bossRushEndOil(tables.series[run.series], run.main, byID)
	var exScore uint32
	err = game.tx(ctx, client, func(tx *Tx) error {
		tx.newShipsAfterReply = true
		tx.event(events...)
		if ships.techLevel {
			tx.techPointsChanged()
		}
		for _, ship := range ships.updated {
			if err := saveShipBattleState(tx, ship); err != nil {
				return err
			}
		}
		if err := addCommanderExp(tx, outcome.GetPlayerExp()); err != nil {
			return err
		}
		if win && bossRushPaysCosts(req.GetSystem()) { // motor: and the collab's system 18 (collabbossrush.go)
			group := &protobuf.GROUPINCHAPTER_P13{}
			for i, id := range req.GetCommanderIdList() {
				group.CommanderList = append(group.CommanderList, &protobuf.COMMANDERSINFO{Pos: proto.Uint32(uint32(i + 1)), Id: proto.Uint32(id)})
			}
			var err error
			if outcome.CommanderExp, err = tx.grantBattleMeowfficerExp(&chapterTemplate{}, expedition, group, ships.updated, 1); err != nil {
				return err
			}
		}
		if err := tx.grantDrops(outcome.DropInfo); err != nil {
			return err
		}
		if err := tx.addClassProficiency(ships.proficiency, time.Now()); err != nil {
			return err
		}
		if req.GetSystem() == systemBossRushEX && win {
			exScore = bossRushEXScore(tables.series[run.series], req.GetTotalTime())
			if err := tx.raiseEXRanking(run.exScore+exScore, time.Now()); err != nil {
				return err
			}
			// BossRushSeriesData:AddEXScore and BossRushRankActivity:Record
			tx.push(&protobuf.SC_24100{Score: proto.Uint32(exScore), ActId: proto.Uint32(run.activity)})
		}
		return nil
	})
	if err != nil {
		return err
	}
	run.exScore += exScore
	run.battles = append(run.battles, bossRushBattle{result: outcome, endOil: endOil, fleet: companionFleet{stats: req.GetStatistics(), byID: byID}})
	run.won = win
	logger.WithFields("BossRush", logger.FieldValue("series", run.series), logger.FieldValue("stage", stage),
		logger.FieldValue("expedition", req.GetData()), logger.FieldValue("score", score),
		logger.FieldValue("exp_ships", len(outcome.ShipExpList)), logger.FieldValue("drops", len(outcome.DropInfo)),
		logger.FieldValue("ex_score", exScore),
	).Info("battle settled")
	counts, err := mailCounts(ctx, game.DB.Queries, client.CommanderID)
	if err != nil {
		return err
	}
	if err := client.PushAfterReply(counts); err != nil {
		return err
	}
	return client.Send(&protobuf.SC_40004{Result: result(nil), Mvp: proto.Uint32(mvp)})
}

// bossRushWinEvents are what a won series battle counts for, the
// expedition being the target: a win (and by rank), a boss, the enemies sunk
// (in all and by template id) and, for an EX battle, its number.
func bossRushWinEvents(req *protobuf.CS_40003, expedition expeditionTemplate, score, stage uint32) []TaskEvent {
	if score <= scoreC {
		return nil
	}
	target := req.GetData()
	events := []TaskEvent{{SubType: TaskSubWin, Target: target, Count: 1}}
	if score >= scoreA {
		events = append(events, TaskEvent{SubType: TaskSubWinA, Count: 1})
	}
	if score >= scoreS {
		events = append(events, TaskEvent{SubType: TaskSubWinS, Count: 1})
	}
	if expedition.isBoss() {
		events = append(events, TaskEvent{SubType: TaskSubDefeatBoss, Target: target, Count: 1})
	}
	events = append(events, killEvents(req.GetKillIdList())...)
	if req.GetSystem() == systemBossRushEX {
		events = append(events, TaskEvent{SubType: TaskSubBossRushEX, Target: stage, Count: 1})
	}
	return events
}

// killEvents are the enemies of a battle's kill_id_list (their template
// ids, BattleDataProxy:AddScoreWhenEnemyDead): sunk in all, and by id.
func killEvents(kills []uint32) []TaskEvent {
	if len(kills) == 0 {
		return nil
	}
	events := []TaskEvent{{SubType: TaskSubDefeatEnemy, Count: uint32(len(kills))}}
	counts := map[uint32]uint32{}
	for _, id := range kills {
		counts[id]++
	}
	for _, id := range sortedKeys(counts) {
		events = append(events, TaskEvent{SubType: TaskSubDefeatEnemyID, Target: id, Count: counts[id]})
	}
	return events
}

// bossRushDrops are a won battle's drops: its expedition's award_display,
// the coins as a boss battle's (scenarioBossGold), each "Mystery" display
// drawn once from what it shows (dropPools), real items as they are.
func bossRushDrops(display [][]uint32, expedition expeditionTemplate) []*protobuf.DROPINFO {
	var drops []*protobuf.DROPINFO
	for _, entry := range display {
		if len(entry) < 2 {
			continue
		}
		kind, id := entry[0], entry[1]
		switch {
		case kind == dropTypeItem && id == vitemCoins:
			gold := uint32(scenarioGold)
			if expedition.isBoss() {
				gold = scenarioBossGold
			}
			drops = mergeDrop(drops, dropTypeResource, ResourceGold, gold)
		case len(dropPools[id]) > 0:
			ref := dropPools[id][rand.IntN(len(dropPools[id]))]
			drops = mergeDrop(drops, ref.kind, ref.id, 1)
		case kind == dropTypeItem && itemExists(id):
			drops = mergeDrop(drops, kind, id, 1)
		}
	}
	return drops
}

// vitemCoins is the "Coins" display (59001) of the award lists: the gold a
// battle drops.
const vitemCoins = 59001

// itemExists tells whether id is an item_data_statistics item.
func itemExists(id uint32) bool {
	_, ok := itemUses[id]
	return ok
}

// bossRushEndOil is the end-of-battle oil the client takes for a battle
// once the series is won (ConcludeEXP: each fleet's end cost, the
// series' use_oil_limit capping start + end of the main fleet and, the
// same way, of the submarines).
func bossRushEndOil(series bossRushSeriesRow, main []uint32, ships map[uint32]db.Ship) uint32 {
	mainShips, subShips := map[uint32]db.Ship{}, map[uint32]db.Ship{}
	subStart := uint32(0)
	for id, ship := range ships {
		if slices.Contains(main, id) {
			mainShips[id] = ship
			continue
		}
		subShips[id] = ship
		subStart += ownableShips[ship.TemplateID].OilAtStart
	}
	mainEnd, subEnd := battleEndOil(mainShips), battleEndOil(subShips)
	limits := gamedata.IDs(series.OilLimit)
	if len(limits) > 0 && limits[0] > 0 {
		mainStart := battleStartOil(mainShips)
		mainEnd = min(mainEnd, limits[0]-min(limits[0], mainStart))
		if len(limits) > 1 {
			subEnd = min(subEnd, limits[1]-min(limits[1], subStart))
		}
	}
	return mainEnd + subEnd
}

// bossRushEXScore is an EX battle's score. The official formula is
// server-side and unknown; this one (local) reads ex_count as [base, points
// lost a second, lowest share of base]: base - seconds x rate, at least
// base x share.
func bossRushEXScore(series bossRushSeriesRow, seconds uint32) uint32 {
	var params []float64
	if json.Unmarshal(series.ExCount, &params) != nil || len(params) < 3 || params[0] <= 0 {
		return 0
	}
	score := params[0] - params[1]*float64(seconds)
	return uint32(math.Round(max(score, params[0]*params[2])))
}

// raiseEXRanking keeps total as the open EX ranking activity's best score
// (BossRushRankActivity data1) when it beats it.
func (tx *Tx) raiseEXRanking(total uint32, now time.Time) error {
	for _, config := range openActivities(now) {
		if config.Type != activityTypeExtraBossRushRank {
			continue
		}
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		if total <= state.Data1 {
			continue
		}
		state.Data1 = total
		if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
			return err
		}
	}
	return nil
}

// bossRushSettle ends the series being fought (cmd 2): SC_40009 with its
// battles goes ahead of the reply and, when the last battle was won, the
// series is passed, its sortie counted, its end-of-battle oil taken and its
// awards given.
func (game *Game) bossRushSettle(client *connection.Client, config activityConfig, tables *bossRushTables) ([]*protobuf.DROPINFO, error) {
	if config.Type == activityTypeBossRushDalCollab { // motor: the DATE A LANE collab's sectors (collabbossrush.go)
		return game.collabBossRushSettle(client, config, tables)
	}
	run := bossRushRuns[client.CommanderID]
	if run == nil || run.activity != config.ID || len(run.battles) == 0 {
		return nil, errBossRushNoSeries
	}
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
		if !passed {
			return nil
		}
		awards = bossRushAwards(series.PassAwards, nil)
		if run.mode == bossRushMultiple {
			awards = bossRushAwards(series.ExtraAwards, awards)
		}
		if err := tx.grantDrops(awards); err != nil {
			return err
		}
		list := uint32(bossRushPassedSingle)
		if run.mode == bossRushMultiple {
			list = bossRushPassedMulti
		}
		if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, list, run.series, 1); err != nil {
			return err
		}
		if err := tx.addBossRushSortie(config.ID, run.series, now); err != nil {
			return err
		}
		if err := tx.recordBossRushAuto(run.series, run.started, now); run.system == systemBossRush && err != nil { // motor: (bossrushauto.go)
			return err
		}
		oil := uint32(0)
		for _, battle := range run.battles {
			oil += battle.endOil
		}
		if run.system == systemBossRush {
			if err := tx.spendOilUpTo(oil); err != nil {
				return err
			}
		}
		if run.mode == bossRushMultiple {
			return tx.recordCoalitionClear(run.series, run.shipTypes, now)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	delete(bossRushRuns, client.CommanderID)
	logger.WithFields("BossRush", logger.FieldValue("act_id", config.ID), logger.FieldValue("series", run.series),
		logger.FieldValue("battles", len(run.battles)), logger.FieldValue("passed", passed), logger.FieldValue("awards", len(awards)),
	).Info("series settled")
	return awards, nil
}

// bossRushAwards adds an awards display's entries to drops, but the ones of
// count 0 (shown as "may drop": what the battles drop). motor: a mystery item
// among them is drawn (mysterydrops.go).
func bossRushAwards(raw json.RawMessage, drops []*protobuf.DROPINFO) []*protobuf.DROPINFO {
	var entries [][]uint32
	if json.Unmarshal(raw, &entries) != nil {
		return drops
	}
	for _, entry := range entries {
		if len(entry) >= 3 && entry[2] > 0 {
			drops = resolveContent(drops, entry[0], entry[1], entry[2])
		}
	}
	return drops
}

// recordCoalitionClear counts a series cleared with several fleets for the
// running activity tasks of TaskSubBossRushMulti whose target is the series
// and none of whose ship types were used (the target's first list): the
// tasks differ only by those types, so they are counted here rather than
// through a TaskEvent, which would count them all.
func (tx *Tx) recordCoalitionClear(series uint32, used map[uint32]bool, now time.Time) error {
	activities := openTaskActivities(now)
	if err := activityTaskProgress(tx.ctx, tx.Queries, tx.commanderID, activities); err != nil {
		return err
	}
	progress := &protobuf.SC_20202{}
	for _, activity := range activities {
		info := &protobuf.ACT_TASK_LIST{ActId: proto.Uint32(activity.id)}
		for _, task := range activity.tasks {
			config, ok := taskConfigs[task.taskID]
			if !ok || task.finished || config.SubType != TaskSubBossRushMulti || task.progress >= config.TargetNum {
				continue
			}
			types, target := coalitionTarget(config.TargetID)
			if target != series || slices.ContainsFunc(types, func(kind uint32) bool { return used[kind] }) {
				continue
			}
			value := task.progress + 1
			if err := tx.SetActivityTaskProgress(tx.ctx, db.SetActivityTaskProgressParams{CommanderID: tx.commanderID, ActID: activity.id, TaskID: task.taskID, Progress: value}); err != nil {
				return err
			}
			info.Tasks = append(info.Tasks, &protobuf.ACT_TASK{Id: proto.Uint32(task.taskID), Progress: proto.Uint32(value)})
		}
		if len(info.Tasks) > 0 {
			progress.Info = append(progress.Info, info)
		}
	}
	if len(progress.Info) > 0 {
		tx.push(progress)
	}
	return nil
}

// coalitionTarget reads a TaskSubBossRushMulti target_id: [[ship types],
// series].
func coalitionTarget(raw json.RawMessage) ([]uint32, uint32) {
	var parts []json.RawMessage
	if json.Unmarshal(raw, &parts) != nil || len(parts) != 2 {
		return nil, 0
	}
	series := gamedata.IDs(parts[1])
	if len(series) != 1 {
		return nil, 0
	}
	return gamedata.IDs(parts[0]), series[0]
}

// beginPerform starts a story mode battle (BattleGatePerform.Entrance,
// CS_40001 system 7): battle_cost_template 7 costs neither oil nor morale,
// and on result 0 the client marks the stage's story read (STORY_UPDATE,
// CS_11017). Never refused: a stage the server's tables lack still plays.
func (game *Game) beginPerform(client *connection.Client, _ *protobuf.CS_40001) error {
	return client.Send(&protobuf.SC_40002{Result: result(nil), Key: proto.Uint32(rand.Uint32N(10000))})
}

// finishPerform settles a story mode battle (BattleGatePerform.Exit,
// CS_40003 system 7): nothing to give, but a win counts with its stage as
// target (Veritas Academy's "Clear any stage" lists 2079601 and 2079602,
// the story's two battles).
func (game *Game) finishPerform(client *connection.Client, req *protobuf.CS_40003) error {
	if _, known := expeditionTemplates[req.GetData()]; known && req.GetScore() > scoreC {
		err := game.tx(context.Background(), client, func(tx *Tx) error {
			tx.event(TaskEvent{SubType: TaskSubWin, Target: req.GetData(), Count: 1})
			// motor: "Complete the event battle" [client: taskgocommand.lua, whose GO of a sub type 29 starts the battle of its target]
			tx.event(TaskEvent{SubType: TaskSubStoryBattle, Target: req.GetData(), Count: 1}) // motor: idem
			return nil
		})
		if err != nil {
			return err
		}
	}
	return client.Send(&protobuf.SC_40004{Result: result(nil)})
}

// localActivityInfo fills in SC_11200's ACTIVITYINFO of this file's and
// puzzle.go's activity types from what belfast keeps elsewhere.
func localActivityInfo(ctx context.Context, q *db.Queries, commanderID uint32, config activityConfig, state db.CommanderActivity, info *protobuf.ACTIVITYINFO, keyValues map[uint32]map[uint32][]*protobuf.KEYVALUE_P11, now time.Time) error {
	switch config.Type {
	case activityTypeBossRush:
		// data1 1 would make the main scene settle a series at login
		// (MainReceiveBossRushAwardsSequence) the client no longer has
		info.Data1 = proto.Uint32(0)
		info.Data2List = keyValueKeys(keyValues[config.ID][bossRushPassedSingle])
		info.Data3List = keyValueKeys(keyValues[config.ID][bossRushPassedMulti])
		sorties, err := bossRushSortiesToday(ctx, q, commanderID, config.ID, now)
		if err != nil {
			return err
		}
		info.Data1List = nil
		for _, id := range gamedata.IDs(config.ConfigData) {
			info.Data1List = append(info.Data1List, sorties[id])
		}
	case activityTypePtRank:
		earned, ok, err := ptRankEarned(ctx, q, commanderID, config, now)
		if err != nil {
			return err
		}
		if ok {
			info.Data1 = proto.Uint32(earned)
		}
	case activityTypeBossRank:
		held, err := bossRankPoints(ctx, q, commanderID, config)
		if err != nil {
			return err
		}
		info.Data1 = proto.Uint32(held)
	case activityTypePuzzle:
		return puzzleInfo(ctx, q, commanderID, config, state, info, keyValues)
	case activityTypeMonopoly: // motor: the board's lists kept aside (monopoly.go)
		monopolyInfo(config, state, info, keyValues[config.ID])
	case activityTypePuzzleConnect: // motor: the steps' lists kept aside (puzzleconnect.go)
		puzzleConnectInfo(state, info, keyValues[config.ID])
	case activityTypeRedPackets: // motor: the envelopes' counts from the start (redpackets.go)
		redPacketInfo(state, info)
	case activityTypeShakeBeads: // motor: the balls that came out (shakebeads.go)
		shakeBeadsInfo(info, keyValues[config.ID])
	case activityTypeFirework: // motor: the fireworks that can be made today (fireworks.go)
		fireworkInfo(config, info, now)
	case activityTypeWorldInPicture: // motor: the board and the landmarks placed (worldinpicture.go)
		worldPictureInfo(config, info, keyValues[config.ID])
	case activityTypeDreamland: // motor: the exploring prizes taken and the things explored (dreamland.go)
		dreamlandInfo(info, keyValues[config.ID])
	case activityTypeManualSign: // motor: the sign-in prizes taken (manualsign.go)
		manualSignInfo(info, keyValues[config.ID])
	case activityTypeTurntable: // motor: the day the board starts and its places (turntable.go)
		turntableInfo(config, state, info)
	case activityTypeCastle: // motor: the first story's room open from the start (castle.go)
		castleInfo(config, info)
	case activityTypeCardPuzzle: // motor: the stages won (cardpuzzle.go)
		cardPuzzleInfo(info, keyValues[config.ID])
	case activityTypeHolidayVilla: // motor: the villa's first materials (holidayvilla.go)
		return villaInfo(ctx, q, commanderID, config, info, keyValues[config.ID])
	case activityTypeLiner: // motor: the cruise's step, rooms, clues and prizes (liner.go)
		linerInfo(config, info, keyValues[config.ID])
	case activityTypeCardPairs, activityTypeLinkLink, activityTypeLotteryAward: // motor: the day their prizes start, today's lot (dailygames.go)
		dailyGameInfo(config, state, info, now)
	case activityTypeMoonDice: // motor: the throw left today (moondice.go)
		moonDiceInfo(state, info, now)
	case activityTypeDodgem, activityTypeSubmarineRun: // motor: the day their prizes start, the lists by place (dodgem.go)
		dodgemInfo(config, state, info)
	case activityTypeBlackWhite: // motor: the scores of the boards (blackwhite.go)
		blackWhiteInfo(state, info, keyValues[config.ID])
	case activityTypeExpedition: // motor: the map, the points left (expedition.go)
		expeditionInfo(config, state, info, now)
	case activityTypeShrine: // motor: the day the shrine's count starts (shrine.go)
		shrineInfo(config, info)
	case activityTypeLottery: // motor: what was drawn of each pool (lottery.go)
		lotteryInfo(config, info, keyValues[config.ID])
	case activityTypeSingleEvent: // motor: the day's requests and the ones not done (singleevents.go)
		singleEventInfo(state, info, keyValues[config.ID], now)
	case activityTypePacketLottery: // motor: the day the count starts and the places opened (packetlottery.go)
		packetLotteryInfo(config, info, keyValues[config.ID])
	case activityTypeHotSpring, activityTypeHotspring2: // motor: a ship no longer owned leaves its place (hotspring.go, hotspring2.go)
		return hotSpringInfo(ctx, q, commanderID, info)
	case activityTypeReversePacman: // motor: the bag, the levels' times and the favorability (reversepacman.go)
		pacmanInfo(info, keyValues[config.ID])
	case activityTypeBossBattleMark2: // motor: the bonus clears of the day (activitybossbattle.go)
		actBossInfo(info, keyValues[config.ID], now)
	case activityTypeBossSingle: // motor: the stages won (bosssingle.go)
		bossSingleInfo(info, keyValues[config.ID])
		info.Data1List = bossSingleDailyCounts(config, keyValues[config.ID], now) // motor: the fights of the day by place (bosssinglebattle.go)
	case activityTypeTown2: // motor: the inn's lists (town2.go)
		townInfo(config, info, keyValues[config.ID])
	case activityTypeBuildingBuff2: // motor: the camp's buildings and its own level (islandcamp.go)
		campInfo(config, info, keyValues[config.ID])
	case activityTypeFrontierTown: // motor: the frontier town's level and lists (frontiertown.go)
		frontierInfo(config, state, info, keyValues[config.ID])
	case activityTypeMall: // motor: ACTIVITYINFO.mall (mall.go)
		mallInfo(config, info, keyValues[config.ID])
	case activityTypeCollectionEvent: // motor: the running commission, data1 (eventcommissions.go)
		eventCommissionInfo(config, info, keyValues[config.ID])
	case activityTypeTrain: // motor: the dojo's levels and rewards taken (train.go)
		trainInfo(config, state, info, keyValues[config.ID])
	}
	return nil
}

// keyValueKeys are a key-value list's item keys, in order.
func keyValueKeys(list []*protobuf.KEYVALUE_P11) []uint32 {
	var keys []uint32
	for _, entry := range list {
		keys = append(keys, entry.GetKey())
	}
	slices.Sort(keys)
	return keys
}

// ptRankEarned is a PT ranking's data1 (PTRankActivity:GetTotalPtCount)
// when its PT is a virtual item (config_data [8, ...], config_id the item):
// the PT earned as the PT activity of that item counts it (ptTotal), or the
// item held without one. A resource PT (config_id the resource) is the PT
// activity's earned PT as well: the client was meant
// to count it itself (PlayerResChangeCommand) but compares a Drop with a
// number and never does, so data1 stayed 0 and the "Collect a total of N
// PT" missions (sub_type 1001, Task:getProgress) never finished.
func ptRankEarned(ctx context.Context, q *db.Queries, commanderID uint32, config activityConfig, now time.Time) (uint32, bool, error) {
	data := gamedata.IDs(config.ConfigData)
	isItem := len(data) > 0 && data[0] == dropTypeVItem
	if config.ConfigID == 0 {
		return 0, false, nil
	}
	if tables := eventPages(); tables != nil {
		for _, pt := range openActivities(now) {
			if !isPTPage(pt.Type) {
				continue
			}
			row, ok := tables.pts[pt.ConfigID]
			if !ok || row.Pt != config.ConfigID || ptIsItem(row) != isItem {
				continue
			}
			state, err := activityState(ctx, q, commanderID, pt)
			if err != nil {
				return 0, false, err
			}
			total, err := ptTotal(ctx, q, commanderID, state, row)
			return total, true, err
		}
	}
	if !isItem {
		return 0, false, nil
	}
	held, err := ptHeld(ctx, q, commanderID, eventPtRow{Pt: config.ConfigID, Type: dropTypeVItem})
	return held, true, err
}

// bossRankPoints is an event boss ranking's data1: the contribution held, a
// resource. The client adds to it whatever the resource changes
// (PlayerResChangeCommand), up or down, from what the login says.
func bossRankPoints(ctx context.Context, q *db.Queries, commanderID uint32, config activityConfig) (uint32, error) {
	resources, err := q.ListResources(ctx, commanderID)
	if err != nil {
		return 0, err
	}
	for _, row := range resources {
		if row.ResourceID == config.ConfigID {
			return row.Amount, nil
		}
	}
	return 0, nil
}

// rankPointsFor is rankPoints for a page of the billboard (local): the PT, the
// event boss, the EX stage and the boss rush EX rankings of activity actID (0: the running one
// of the ranking's type) list the commander alone, with the activity's data1 as
// the client counts it (GetPowerRankCommand); the others are rankPoints'.
func (game *Game) rankPointsFor(ctx context.Context, commanderID, kind, actID uint32) ([]*protobuf.RANK_INFO_P18, bool, error) {
	var activityType uint32
	switch kind {
	case rankPT:
		activityType = activityTypePtRank
	case rankActBoss:
		activityType = activityTypeBossRank
	case rankBossRush:
		activityType = activityTypeExtraBossRushRank
	case rankExtraChapter: // extrachapterrank.go
		activityType = activityTypeExtraChapterRank
	default:
		return game.rankPoints(ctx, kind)
	}
	now := time.Now()
	config, open := openActivity(actID, now)
	if !open || config.Type != activityType {
		open = false
		for _, candidate := range openActivities(now) {
			if candidate.Type == activityType {
				config, open = candidate, true
				break
			}
		}
	}
	if !open {
		return nil, true, nil
	}
	state, err := activityState(ctx, game.DB.Queries, commanderID, config)
	if err != nil {
		return nil, false, err
	}
	points := state.Data1
	if kind == rankExtraChapter && points == 0 {
		return nil, true, nil // no record yet
	}
	if kind == rankActBoss {
		if points, err = bossRankPoints(ctx, game.DB.Queries, commanderID, config); err != nil {
			return nil, false, err
		}
	}
	if kind == rankPT {
		if earned, ok, err := ptRankEarned(ctx, game.DB.Queries, commanderID, config, now); err != nil {
			return nil, false, err
		} else if ok {
			points = earned
		}
	}
	commander, err := game.DB.GetCommander(ctx, commanderID)
	if err != nil {
		return nil, false, err
	}
	exercise, err := loadExercise(ctx, game.DB.Queries, commanderID, now)
	if err != nil {
		return nil, false, err
	}
	return []*protobuf.RANK_INFO_P18{{
		UserId:    proto.Uint32(commanderID),
		Point:     proto.Uint32(points),
		Name:      proto.String(commander.Name),
		Lv:        proto.Uint32(commander.Level),
		ArenaRank: proto.Uint32(exercise.BestRank),
		Display:   game.displayInfo(commander),
	}}, true, nil
}
