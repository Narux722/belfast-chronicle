package game

// The boss stages' battles (SYSTEM_BOSS_SINGLE 16; From Zero to Hero, 5260 in
// r05; static audit of the rotations B).
//
// What the client fixes [client: mod/battle/command/gate/battlegatebosssingle.lua;
// model/vo/activityvos/bosssingleactivity.lua; model/vo/bosssingleenemydata.lua;
// battle_cost_template[16]]:
//   - CS_40001 data is the stage's expedition, fought with the page's
//     activity fleet; the client spends the fleet's start oil and morale
//     when it starts (Entrance), and checks the oil against min(cost,
//     use_oil_limit[1]);
//   - CS_40003 data is the expedition again; on result 0 the client adds
//     ship exp, the drops (GeneralLoot), the commander exp, and on a win
//     (score above C) the end oil (clamped by use_oil_limit: limit - start,
//     at most the end cost; the submarines' by its second number), then
//     AddDailyCount (data1_list by the stage's place, only when its count >
//     0) and AddPassStage (data2_list, the expedition);
//   - battle_cost_template[16] awards ship, commander and meowfficer exp and
//     costs oil and morale, like the boss rush's 12;
//   - data1_list is read by place unchecked (GetCounts: count -
//     data1_list[place]), so it holds every place, 0 if not fought today.
// What a win drops: boss_single_drops.json (wiki EN; the client's
// award_display only lists what can drop).
//
// Kept in commander_activity_key_values: bossSinglePassed (bosssingle.go),
// bossSingleFights (place -> fights) and bossSingleFightsDay (1 -> the
// server day of those fights).
//
// SYSTEM_BOSS_SINGLE_VARIABLE (17, Letters from Valley Hospital's page, type
// 123) is fought the same way (battle_cost_template[17] is [16]'s), with the
// investigation targets, the badge and the clues of bosssinglevariable.go
// (static audit C).

import (
	"context"
	"encoding/json"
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

const (
	systemBossSingle = 16 // SYSTEM_BOSS_SINGLE (BattleGateBossSingle)

	// taskSubStageKills is task_data_template sub_type 14: enemies sunk in
	// the target_id expeditions (From Zero to Hero's "Monsters Defeated",
	// 19886, a record the terminal page lists)
	taskSubStageKills = 14

	bossSingleFights    = 0xB0FF6F04 // data1_list: place -> fights today
	bossSingleFightsDay = 0xB0FF6F05 // 1 -> the server day of those fights

	bossSingleDropsFile = "boss_single_drops.json"
)

var errBossSingleCount = refusal{"no fight of the day left for the stage", resultFailed}

// bossSingleStage is a stage of an open boss stage page: the page, its place
// (from 1) and its activity_single_enemy row.
type bossSingleStage struct {
	page  activityConfig
	place uint32
	id    uint32
	enemy bossSingleEnemy
	count uint32
	oil   [2]uint32
}

// bossSingleCounts are activity_single_enemy's count and use_oil_limit, which
// bossSingleEnemy (bosssingle.go) doesn't read.
var bossSingleCounts = sync.OnceValue(func() map[uint32]struct {
	Count       uint32   `json:"count"`
	UseOilLimit []uint32 `json:"use_oil_limit"`
} {
	rows, err := gamedata.Table[struct {
		Count       uint32   `json:"count"`
		UseOilLimit []uint32 `json:"use_oil_limit"`
	}]("activity_single_enemy")
	if err != nil {
		return nil
	}
	return rows
})

// findBossSingleStage is the stage of an open page of pageType (111, or 123
// for system 17: bossSinglePageType) fought on expedition.
func findBossSingleStage(pageType, expedition uint32, now time.Time) (bossSingleStage, bool) {
	for _, config := range openActivities(now) {
		if config.Type != pageType {
			continue
		}
		for i, id := range gamedata.IDs(config.ConfigData) {
			enemy, ok := bossSingleEnemies()[id]
			if !ok || enemy.ExpeditionID != expedition {
				continue
			}
			stage := bossSingleStage{page: config, place: uint32(i) + 1, id: id, enemy: enemy}
			if row, ok := bossSingleCounts()[id]; ok {
				stage.count = row.Count
				for j := 0; j < 2 && j < len(row.UseOilLimit); j++ {
					stage.oil[j] = row.UseOilLimit[j]
				}
			}
			return stage, true
		}
	}
	return bossSingleStage{}, false
}

// bossSingleFightsToday are the page's fights of today by place.
func bossSingleFightsToday(lists map[uint32][]*protobuf.KEYVALUE_P11, now time.Time) map[uint32]uint32 {
	fights := map[uint32]uint32{}
	day := uint32(0)
	for _, entry := range lists[bossSingleFightsDay] {
		if entry.GetKey() == 1 {
			day = entry.GetValue()
		}
	}
	if day != serverDayNumber(now) {
		return fights
	}
	for _, entry := range lists[bossSingleFights] {
		fights[entry.GetKey()] = entry.GetValue()
	}
	return fights
}

// serverDayNumber is now's server day, as days since 1970.
func serverDayNumber(now time.Time) uint32 {
	day := startOfDay(now)
	return uint32(time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC).Unix() / 86400)
}

// bossSingleDailyCounts is the page's data1_list: today's fights of every place.
func bossSingleDailyCounts(config activityConfig, lists map[uint32][]*protobuf.KEYVALUE_P11, now time.Time) []uint32 {
	fights := bossSingleFightsToday(lists, now)
	places := gamedata.IDs(config.ConfigData)
	counts := make([]uint32, len(places))
	for i := range places {
		counts[i] = fights[uint32(i)+1]
	}
	return counts
}

// checkBossSingleBegin refuses a battle on a stage that isn't open, isn't
// unlocked, or has no fight of the day left.
func checkBossSingleBegin(ctx context.Context, q *db.Queries, commanderID uint32, stage bossSingleStage, now time.Time) error {
	if !stage.enemy.Time.Open(now) {
		return errBossSingleStage
	}
	lists, err := activityKeyValues(ctx, q, commanderID)
	if err != nil {
		return err
	}
	mine := lists[stage.page.ID]
	if pre := stage.enemy.PreChapter; pre != 0 && !slices.Contains(keyValueKeys(mine[bossSinglePassed]), bossSingleEnemies()[pre].ExpeditionID) {
		return errBossSingleLocked
	}
	if stage.count > 0 && bossSingleFightsToday(mine, now)[stage.place] >= stage.count {
		return errBossSingleCount
	}
	return nil
}

// beginBossSingle starts a boss stage's battle: the start oil and morale (and
// on a variable page the investigation targets chosen).
func (game *Game) beginBossSingle(client *connection.Client, req *protobuf.CS_40001) error {
	ctx, now := context.Background(), time.Now()
	stage, ok := findBossSingleStage(bossSinglePageType(req.GetSystem()), req.GetData(), now)
	if !ok {
		return client.Send(&protobuf.SC_40002{Result: refusedBegin(client, req, errBossSingleStage)}) // motor: the reason in the log (battlerefusal.go)
	}
	err := checkBossSingleBegin(ctx, game.DB.Queries, client.CommanderID, stage, now)
	if err == nil {
		err = checkVariableTargets(stage, req.GetData2()) // the investigation targets (bosssinglevariable.go)
	}
	if err != nil {
		if refused(err) {
			logger.WithFields("BossSingle", logger.FieldValue("expedition", req.GetData())).Info("battle refused: " + err.Error())
			return client.Send(&protobuf.SC_40002{Result: result(err)})
		}
		return err
	}
	byID, err := shipsByID(ctx, game.DB.Queries, client.CommanderID, req.GetShipIdList())
	if err != nil {
		return err
	}
	err = game.tx(ctx, client, func(tx *Tx) error {
		if err := tx.SpendResource(ResourceOil, battleStartOil(byID)); err != nil {
			return err
		}
		if err := tx.keepVariableTargets(stage, req.GetData2()); err != nil { // for its CS_40003 (bosssinglevariable.go)
			return err
		}
		for _, id := range req.GetShipIdList() {
			ship, ok := byID[id]
			if !ok {
				continue
			}
			ship.Energy -= min(ship.Energy, battleMorale(nil))
			if err := saveShipBattleState(tx, ship); err != nil {
				return err
			}
		}
		return nil
	})
	if refused(err) {
		return client.Send(&protobuf.SC_40002{Result: refusedBegin(client, req, err)}) // motor: the reason in the log (battlerefusal.go)
	}
	if err != nil {
		return err
	}
	return client.Send(&protobuf.SC_40002{Result: result(nil), Key: proto.Uint32(rand.Uint32N(10000))})
}

// finishBossSingle settles a boss stage's battle.
func (game *Game) finishBossSingle(client *connection.Client, req *protobuf.CS_40003) error {
	ctx, now := context.Background(), time.Now()
	stage, ok := findBossSingleStage(bossSinglePageType(req.GetSystem()), req.GetData(), now)
	expedition, known := expeditionTemplates[req.GetData()]
	if !ok || !known {
		return client.Send(&protobuf.SC_40004{Result: refusedEnd(client, req, errBossSingleStage)}) // motor: the reason in the log (battlerefusal.go)
	}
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
	mvp := battleMVP(req.GetStatistics(), byID)
	flagship := uint32(0)
	if len(statShips) > 0 {
		flagship = statShips[0]
	}
	// the new commander's double EXP, which the client shows in these battles
	// too (NewBattleResultDataExtender.GetExpBuffs)
	rookie, err := benefitSum(ctx, game.DB.Queries, client.CommanderID, benefitRookieBattleExp, 0, time.Now())
	if err != nil {
		return err
	}
	skillExp, err := battleExpSkills(ctx, game.DB.Queries, client.CommanderID, byID) // motor: the EXP skills of the ships that fought (expskills.go)
	if err != nil {
		return err
	}
	ships := settleBattleShips(req.GetStatistics(), byID, func(ship db.Ship) uint32 {
		return shipBattleExp(expedition, 1+(rookie+skillExp(ship))/100, score, ship, ship.ID == flagship, ship.ID == mvp)
	}, win, flagship, mvp)
	reply := &protobuf.SC_40004{Result: result(nil), Mvp: proto.Uint32(mvp), ShipExpList: ships.exps}
	reply.PlayerExp = proto.Uint32(playerBattleExpExt(expedition.Level, score, battleExpOfFleet(uint32(len(ships.updated))), commander.Level, battleExp.playerGaps, 1+rookie/100)) // motor: an extension point (motor_ext.go)
	if win {
		reply.DropInfo = bossSingleDrops(req.GetData())
	}
	err = game.tx(ctx, client, func(tx *Tx) error {
		tx.newShipsAfterReply = true
		tx.event(ships.events...)
		tx.event(sortieEvents(req.GetSystem(), win)...) // the profile's sorties (battlerecord.go)
		if ships.techLevel {
			tx.techPointsChanged()
		}
		for _, ship := range ships.updated {
			if err := saveShipBattleState(tx, ship); err != nil {
				return err
			}
		}
		if err := addCommanderExp(tx, reply.GetPlayerExp()); err != nil {
			return err
		}
		if err := tx.addClassProficiency(ships.proficiency, now); err != nil {
			return err
		}
		if !win {
			return nil
		}
		group := &protobuf.GROUPINCHAPTER_P13{}
		for i, id := range req.GetCommanderIdList() {
			group.CommanderList = append(group.CommanderList, &protobuf.COMMANDERSINFO{Pos: proto.Uint32(uint32(i + 1)), Id: proto.Uint32(id)})
		}
		var err error
		if reply.CommanderExp, err = tx.grantBattleMeowfficerExp(&chapterTemplate{}, expedition, group, ships.updated, 1); err != nil {
			return err
		}
		// the end oil, clamped by the stage's oil limit (Exit)
		start, end := battleStartOil(byID), battleEndOil(byID)
		if limit := stage.oil[0]; limit > 0 {
			end = min(end, max(limit, start)-start)
		}
		if err := tx.SpendResource(ResourceOil, end); err == ErrNotEnough {
			logger.WithFields("BossSingle", logger.FieldValue("oil", end)).Warn("not enough oil left for the end of a boss stage battle")
		} else if err != nil {
			return err
		}
		if stage.count > 0 {
			lists, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
			if err != nil {
				return err
			}
			fights := bossSingleFightsToday(lists[stage.page.ID], now)
			if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, stage.page.ID, bossSingleFightsDay, 1, serverDayNumber(now)); err != nil {
				return err
			}
			for place := range uint32(len(gamedata.IDs(stage.page.ConfigData))) {
				if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, stage.page.ID, bossSingleFights, place+1, fights[place+1]); err != nil {
					return err
				}
			}
			if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, stage.page.ID, bossSingleFights, stage.place, fights[stage.place]+1); err != nil {
				return err
			}
		}
		// the stage won (and TaskSubWin with the expedition as target)
		if err := tx.winBossSingle(stage.page, req.GetData(), now); err != nil {
			return err
		}
		for _, event := range bossRushWinEvents(req, expedition, score, 0) {
			if event.SubType != TaskSubWin {
				tx.event(event)
			}
		}
		// motor: From Zero to Hero's "Monsters Defeated" (sub_type 14, target the stages' expeditions)
		tx.event(TaskEvent{SubType: taskSubStageKills, Target: req.GetData(), Count: uint32(len(req.GetKillIdList()))})
		// a variable page's badge, clues and PT (bosssinglevariable.go)
		drops, err := tx.winBossSingleVariable(stage, req.GetExtraParam())
		if err != nil {
			return err
		}
		reply.DropInfo = append(reply.DropInfo, drops...)
		return tx.grantDrops(reply.DropInfo)
	})
	if refused(err) {
		return client.Send(&protobuf.SC_40004{Result: refusedEnd(client, req, err)}) // motor: the reason in the log (battlerefusal.go)
	}
	if err != nil {
		return err
	}
	logger.WithFields("BossSingle", logger.FieldValue("activity", stage.page.ID), logger.FieldValue("expedition", req.GetData()),
		logger.FieldValue("score", score), logger.FieldValue("drops", len(reply.DropInfo))).Info("battle settled")
	return client.Send(reply)
}

// bossSingleDropRow is a boss_single_drops.json stage.
type bossSingleDropRow struct {
	Gold      [2]uint32   `json:"gold"`
	Resources [][2]uint32 `json:"resources"`
	Rolls     [][]float64 `json:"rolls"`
}

var bossSingleDropRows = sync.OnceValue(func() map[uint32]bossSingleDropRow {
	rows := map[uint32]bossSingleDropRow{}
	raw, err := gamedata.ServerFile(bossSingleDropsFile)
	if err != nil || raw == nil {
		if err != nil {
			logger.WithFields("BossSingle").Warn(bossSingleDropsFile + ": " + err.Error())
		}
		return rows
	}
	var file struct {
		Stages map[uint32]bossSingleDropRow `json:"stages"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		logger.WithFields("BossSingle").Warn(bossSingleDropsFile + ": " + err.Error())
		return rows
	}
	return file.Stages
})

// bossSingleDrops rolls a won boss stage's drops.
func bossSingleDrops(expedition uint32) []*protobuf.DROPINFO {
	row, ok := bossSingleDropRows()[expedition]
	if !ok {
		return nil
	}
	drops := rollStageDrops(row.Gold, row.Rolls)
	for _, resource := range row.Resources {
		drops = mergeDrop(drops, dropTypeResource, resource[0], resource[1])
	}
	return drops
}

// rollStageDrops rolls gold [min, max] and rolls [[kind, id, min, max,
// chance]] (an id with a display_icon pool turns into one of them, an item
// the tables lack is skipped).
func rollStageDrops(gold [2]uint32, rolls [][]float64) []*protobuf.DROPINFO {
	var drops []*protobuf.DROPINFO
	if gold[1] >= gold[0] && gold[1] > 0 {
		drops = mergeDrop(drops, dropTypeResource, ResourceGold, gold[0]+rand.Uint32N(gold[1]-gold[0]+1))
	}
	for _, roll := range rolls {
		if len(roll) < 5 || rand.Float64() >= roll[4] {
			continue
		}
		kind, id, low, high := uint32(roll[0]), uint32(roll[1]), uint32(roll[2]), uint32(roll[3])
		count := low
		if high > low {
			count += rand.Uint32N(high - low + 1)
		}
		if pool := dropPools[id]; len(pool) > 0 {
			for range count {
				ref := pool[rand.IntN(len(pool))]
				drops = mergeDrop(drops, ref.kind, ref.id, 1)
			}
			continue
		}
		if kind == dropTypeItem && !itemExists(id) {
			continue
		}
		drops = mergeDrop(drops, kind, id, count)
	}
	return drops
}
