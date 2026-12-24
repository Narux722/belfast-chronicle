package game

// The boss battle events' battles (ACTIVITY_TYPE_BOSS_BATTLE_MARK_2 52;
// Spring Festive Fiasco, 5178 in r07; static audit of the rotations B,
// A3).
//
// What the client fixes [client: mod/battle/command/gate/battlegateactboss.lua,
// battlegatehpshareactboss.lua, battlegateactbosssp.lua;
// controller/command/activity/activitybossnormalupdatecommand.lua,
// activitybossexchangeticketcommand.lua; model/proxy/activityproxy.lua
// (InitActivityBossData, 26033); model/vo/activityvos/activitybossactivity.lua;
// activity_event_worldboss; battle_cost_template 8, 9, 15]:
//   - the normal stages (normal_expedition) fight as SYSTEM_ACT_BOSS (8), the
//     EX (ex_expedition) as SYSTEM_HP_SHARE_ACT_BOSS (9) with a ticket
//     (the client refuses to start without one), the custom challenge as
//     SYSTEM_ACT_BOSS_SP (15: no oil, morale nor exp), each with its own
//     activity fleet (use_oil_limit by that fleet: the stage's place, the EX
//     after the normal ones);
//   - data1KeyValueList[1][stage] is the stage's bonus clears taken today
//     (the client shows normal_expedition_drop_num minus it) and [2][stage]
//     the extra ones bought with a ticket (CS_11202 cmd 1, arg1 the stage);
//     a won normal stage spends an extra one first, else a daily one
//     (ActivityBossNormalUpdateCommand);
//   - data1_list are the stages won (AddStage): their oil cap applies
//     (IsOilLimit); data1 the custom challenge's best score, pushed as
//     SC_26033 point (bosschallenge.go);
//   - the contribution points (damage_resource) are a drop: the result page
//     reads them from the drops.
// What a battle gives: activity_boss_drops.json (wiki EN). The wiki also
// fixes: the contribution of the normal stages comes with every win, the
// bonus drops only with a bonus clear ("Your first 15 battles for each day
// ... will give you better clear rewards ... you can use a Special Pass to
// keep getting better clear rewards"); the EX costs its Special Pass when
// it starts ("If you withdraw from battle ... the Bonus Ticket will still
// be consumed") and counts as an S for exp.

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
	systemActBoss        = 8  // SYSTEM_ACT_BOSS: a normal stage
	systemHPShareActBoss = 9  // SYSTEM_HP_SHARE_ACT_BOSS: the EX, with a ticket
	systemActBossSP      = 15 // SYSTEM_ACT_BOSS_SP: the custom challenge

	actBossBonusTaken = 1          // data1KeyValueList[1]: stage -> bonus clears taken today
	actBossBonusExtra = 2          // data1KeyValueList[2]: stage -> extra bonus clears bought
	actBossBonusDay   = 0xB0FF3405 // 1 -> the server day of list 1

	activityBossDropsFile = "activity_boss_drops.json"
)

var (
	errActBossStage  = refusal{"not a stage of the open boss battle", resultFailed}
	errActBossTicket = refusal{"no ticket left for the boss battle", resultFailed}
)

// activity_event_worldboss's battle columns
type actBossConfig struct {
	Ticket         uint32            `json:"ticket"`
	DamageResource uint32            `json:"damage_resource"`
	ExExpedition   uint32            `json:"ex_expedition"`
	NormalStages   []uint32          `json:"normal_expedition"`
	NormalDropNum  []json.RawMessage `json:"normal_expedition_drop_num"`
	UseOilLimit    [][]uint32        `json:"use_oil_limit"`
	ExtraChallenge uint32            `json:"extrachallenge_id"`
}

var actBossConfigs = sync.OnceValue(func() map[uint32]actBossConfig {
	rows, err := gamedata.Table[actBossConfig]("activity_event_worldboss")
	if err != nil {
		return nil
	}
	return rows
})

// dropNum is a normal stage's daily bonus clears (normal_expedition_drop_num
// [[stages], num]).
func (config actBossConfig) dropNum(stage uint32) uint32 {
	for _, raw := range config.NormalDropNum {
		var entry [2]json.RawMessage
		if json.Unmarshal(raw, &entry) != nil {
			continue
		}
		var num uint32
		if slices.Contains(gamedata.IDs(entry[0]), stage) && json.Unmarshal(entry[1], &num) == nil {
			return num
		}
	}
	return 0
}

// oilCap is use_oil_limit of the stage's fleet: the stage's place among the
// normal ones, the EX after them.
func (config actBossConfig) oilCap(stage uint32) uint32 {
	place := slices.Index(config.NormalStages, stage)
	if stage == config.ExExpedition {
		place = len(config.NormalStages)
	}
	if place < 0 || place >= len(config.UseOilLimit) || len(config.UseOilLimit[place]) == 0 {
		return 0
	}
	return config.UseOilLimit[place][0]
}

// actBossStage is the open boss battle page a stage is of.
type actBossStage struct {
	page   activityConfig
	config actBossConfig
	stage  uint32
}

func findActBossStage(system, stage uint32, now time.Time) (actBossStage, bool) {
	for _, page := range openActivities(now) {
		if page.Type != activityTypeBossBattleMark2 {
			continue
		}
		config, ok := actBossConfigs()[page.ConfigID]
		if !ok {
			continue
		}
		found := actBossStage{page: page, config: config, stage: stage}
		switch system {
		case systemActBoss:
			if slices.Contains(config.NormalStages, stage) {
				return found, true
			}
		case systemHPShareActBoss:
			if stage == config.ExExpedition {
				return found, true
			}
		case systemActBossSP:
			// the custom challenge's stage (1789005 for 1789004's boss)
			if challenge, has := bossChallenges()[config.ExtraChallenge]; has && stage == challenge.Stage {
				return found, true
			}
		}
	}
	return actBossStage{}, false
}

// beginActBoss starts a boss battle event's battle.
func (game *Game) beginActBoss(client *connection.Client, req *protobuf.CS_40001) error {
	ctx, now := context.Background(), time.Now()
	boss, ok := findActBossStage(req.GetSystem(), req.GetData(), now)
	if !ok {
		logger.WithFields("ActBoss", logger.FieldValue("system", req.GetSystem()), logger.FieldValue("stage", req.GetData())).Info("battle refused: " + errActBossStage.Error())
		return client.Send(&protobuf.SC_40002{Result: result(errActBossStage)})
	}
	byID, err := shipsByID(ctx, game.DB.Queries, client.CommanderID, req.GetShipIdList())
	if err != nil {
		return err
	}
	err = game.tx(ctx, client, func(tx *Tx) error {
		if req.GetSystem() == systemHPShareActBoss {
			if err := tx.SpendResource(boss.config.Ticket, 1); err == ErrNotEnough {
				return errActBossTicket
			} else if err != nil {
				return err
			}
		}
		if req.GetSystem() == systemActBossSP {
			// battle_cost_template[15]: no oil, no morale
			return tx.keepChallengeBuffs(boss, req.GetData2())
		}
		if err := tx.SpendResource(ResourceOil, battleStartOil(byID)); err != nil {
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

// finishActBoss settles a boss battle event's battle.
func (game *Game) finishActBoss(client *connection.Client, req *protobuf.CS_40003) error {
	ctx, now := context.Background(), time.Now()
	system := req.GetSystem()
	boss, ok := findActBossStage(system, req.GetData(), now)
	expedition, known := expeditionTemplates[req.GetData()]
	if !ok || !known {
		return client.Send(&protobuf.SC_40004{Result: refusedEnd(client, req, errActBossStage)}) // motor: the reason in the log (battlerefusal.go)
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
	reply := &protobuf.SC_40004{Result: result(nil)}
	var ships battleShips
	if system != systemActBossSP {
		mvp := battleMVP(req.GetStatistics(), byID)
		flagship := uint32(0)
		if len(statShips) > 0 {
			flagship = statShips[0]
		}
		expScore := score
		if system == systemHPShareActBoss {
			expScore = scoreS // the wiki: "EX Mode is a guaranteed S-rank for purposes of XP"
		}
		// the new commander's double EXP, which the client shows in these
		// battles too (NewBattleResultDataExtender.GetExpBuffs)
		rookie, err := benefitSum(ctx, game.DB.Queries, client.CommanderID, benefitRookieBattleExp, 0, time.Now())
		if err != nil {
			return err
		}
		skillExp, err := battleExpSkills(ctx, game.DB.Queries, client.CommanderID, byID) // motor: the EXP skills of the ships that fought (expskills.go)
		if err != nil {
			return err
		}
		ships = settleBattleShips(req.GetStatistics(), byID, func(ship db.Ship) uint32 {
			return shipBattleExp(expedition, 1+(rookie+skillExp(ship))/100, expScore, ship, ship.ID == flagship, ship.ID == mvp)
		}, win, mvp)
		reply.Mvp = proto.Uint32(mvp)
		reply.ShipExpList = ships.exps
		reply.PlayerExp = proto.Uint32(playerBattleExpExt(expedition.Level, expScore, battleExpOfFleet(uint32(len(ships.updated))), commander.Level, battleExp.playerGaps, 1+rookie/100)) // motor: an extension point (motor_ext.go)
	}
	var spScore uint32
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
		if system == systemActBossSP {
			if !win {
				return nil
			}
			var err error
			if spScore, reply.DropInfo, err = tx.settleChallenge(boss, req); err != nil {
				return err
			}
			tx.event(TaskEvent{SubType: TaskSubWin, Target: req.GetData(), Count: 1})
			return nil
		}
		if !win && system == systemActBoss {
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
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, boss.page)
		if err != nil {
			return err
		}
		// the end oil, capped once the stage was won (IsOilLimit)
		start, end := battleStartOil(byID), battleEndOil(byID)
		if limit := boss.config.oilCap(boss.stage); limit > 0 && slices.Contains(state.Data1List, boss.stage) {
			end = min(end, max(limit, start)-start)
		}
		if err := tx.SpendResource(ResourceOil, end); err == ErrNotEnough {
			logger.WithFields("ActBoss", logger.FieldValue("oil", end)).Warn("not enough oil left for the end of a boss battle")
		} else if err != nil {
			return err
		}
		if !slices.Contains(state.Data1List, boss.stage) {
			state.Data1List = append(state.Data1List, boss.stage)
			if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
				return err
			}
		}
		bonus := true
		if system == systemActBoss {
			if bonus, err = tx.spendActBossBonus(boss, now); err != nil {
				return err
			}
		}
		reply.DropInfo = actBossDrops(boss, req.GetData(), score, bonus)
		if win {
			// motor: the stage's per-enemy event PT (eventpt.go), like a map's
			// (the 2024 Joint Operation gave the fireworks' stars, wiki CN)
			reply.DropInfo = append(reply.DropInfo, eventPTBattleDrops(nil, req.GetData(), false, now)...)
			chosen, err := chosenCompanions(tx.ctx, tx.Queries, tx.commanderID, now)
			if err != nil {
				return err
			}
			reply.DropInfo = append(reply.DropInfo, companionBossDrops(req.GetData(), companionFleet{req.GetStatistics(), byID, chosen}, now)...) // a companion page's (companiontrust.go)
			// the Spring Fireworks Party's (springfireworks.go)
			fireworks, err := puzzleWinDrops(tx.ctx, tx.Queries, tx.commanderID, nil, now)
			if err != nil {
				return err
			}
			reply.DropInfo = append(reply.DropInfo, fireworks...)
		}
		for _, event := range bossRushWinEvents(req, expedition, max(score, scoreC+1), 0) {
			tx.event(event)
		}
		return tx.grantDrops(reply.DropInfo)
	})
	if refused(err) {
		return client.Send(&protobuf.SC_40004{Result: refusedEnd(client, req, err)}) // motor: the reason in the log (battlerefusal.go)
	}
	if err != nil {
		return err
	}
	if system == systemActBossSP && win {
		if err := client.PushAfterReply(&protobuf.SC_26033{Point: proto.Uint32(spScore)}); err != nil {
			return err
		}
	}
	logger.WithFields("ActBoss", logger.FieldValue("activity", boss.page.ID), logger.FieldValue("system", system), logger.FieldValue("stage", req.GetData()),
		logger.FieldValue("score", score), logger.FieldValue("drops", len(reply.DropInfo))).Info("battle settled")
	return client.Send(reply)
}

// actBossBonusToday are the page's lists 1 (taken today: none if they are of
// another day) and 2.
func actBossBonusToday(lists map[uint32][]*protobuf.KEYVALUE_P11, now time.Time) (taken, extra map[uint32]uint32) {
	taken, extra = map[uint32]uint32{}, map[uint32]uint32{}
	day := uint32(0)
	for _, entry := range lists[actBossBonusDay] {
		if entry.GetKey() == 1 {
			day = entry.GetValue()
		}
	}
	if day == serverDayNumber(now) {
		for _, entry := range lists[actBossBonusTaken] {
			taken[entry.GetKey()] = entry.GetValue()
		}
	}
	for _, entry := range lists[actBossBonusExtra] {
		extra[entry.GetKey()] = entry.GetValue()
	}
	return taken, extra
}

// spendActBossBonus spends a won normal stage's bonus clear: a bought one
// first, else one of the day's; false without any.
func (tx *Tx) spendActBossBonus(boss actBossStage, now time.Time) (bool, error) {
	lists, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
	if err != nil {
		return false, err
	}
	taken, extra := actBossBonusToday(lists[boss.page.ID], now)
	if extra[boss.stage] > 0 {
		return true, tx.SetActivityKeyValue(tx.ctx, tx.commanderID, boss.page.ID, actBossBonusExtra, boss.stage, extra[boss.stage]-1)
	}
	if taken[boss.stage] >= boss.config.dropNum(boss.stage) {
		return false, nil
	}
	if err := tx.saveActBossTaken(boss, taken, now); err != nil {
		return false, err
	}
	return true, tx.SetActivityKeyValue(tx.ctx, tx.commanderID, boss.page.ID, actBossBonusTaken, boss.stage, taken[boss.stage]+1)
}

// saveActBossTaken stamps list 1 with today, rewriting it (0 for every
// normal stage) when it was of another day.
func (tx *Tx) saveActBossTaken(boss actBossStage, taken map[uint32]uint32, now time.Time) error {
	if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, boss.page.ID, actBossBonusDay, 1, serverDayNumber(now)); err != nil {
		return err
	}
	for _, stage := range boss.config.NormalStages {
		if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, boss.page.ID, actBossBonusTaken, stage, taken[stage]); err != nil {
			return err
		}
	}
	return nil
}

// actBossInfo resets list 1 at a new day (activityInfo fills it as stored) and
// puts the custom challenge's score and abilities.
func actBossInfo(info *protobuf.ACTIVITYINFO, lists map[uint32][]*protobuf.KEYVALUE_P11, now time.Time) {
	challengeInfo(info, lists)
	taken, _ := actBossBonusToday(lists, now)
	for _, list := range info.Date1KeyValueList {
		if list.GetKey() != actBossBonusTaken {
			continue
		}
		for _, entry := range list.ValueList {
			entry.Value = proto.Uint32(taken[entry.GetKey()])
		}
	}
}

// buyActBossBonus is the page's CS_11202 cmd 1: a ticket for an extra bonus
// clear of stage arg1.
func (tx *Tx) buyActBossBonus(page activityConfig, stage uint32, now time.Time) error {
	config, ok := actBossConfigs()[page.ConfigID]
	if !ok || !slices.Contains(config.NormalStages, stage) {
		return errActBossStage
	}
	if err := tx.SpendResource(config.Ticket, 1); err == ErrNotEnough {
		return errActBossTicket
	} else if err != nil {
		return err
	}
	lists, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
	if err != nil {
		return err
	}
	_, extra := actBossBonusToday(lists[page.ID], now)
	return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, page.ID, actBossBonusExtra, stage, extra[stage]+1)
}

// activityBossDropRow is an activity_boss_drops.json stage.
type activityBossDropRow struct {
	EX           bool        `json:"ex"`
	Contribution uint32      `json:"contribution"`
	Gold         [2]uint32   `json:"gold"`
	Rolls        [][]float64 `json:"rolls"`
}

var activityBossDropRows = sync.OnceValue(func() map[uint32]activityBossDropRow {
	rows := map[uint32]activityBossDropRow{}
	raw, err := gamedata.ServerFile(activityBossDropsFile)
	if err != nil || raw == nil {
		if err != nil {
			logger.WithFields("ActBoss").Warn(activityBossDropsFile + ": " + err.Error())
		}
		return rows
	}
	var file struct {
		Stages map[uint32]activityBossDropRow `json:"stages"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		logger.WithFields("ActBoss").Warn(activityBossDropsFile + ": " + err.Error())
		return rows
	}
	return file.Stages
})

// actBossDrops are a boss battle's contribution and, with a bonus clear, its
// bonus drops.
func actBossDrops(boss actBossStage, stage, score uint32, bonus bool) []*protobuf.DROPINFO {
	row, ok := activityBossDropRows()[stage]
	if !ok {
		return nil
	}
	var drops []*protobuf.DROPINFO
	if bonus {
		drops = rollStageDrops(row.Gold, row.Rolls)
	}
	contribution := row.Contribution
	if row.EX {
		switch {
		case score >= scoreS:
		case score >= scoreA:
			contribution = contribution * 3 / 4
		case score > scoreC:
			contribution /= 2
		default:
			contribution /= 4
		}
	}
	if contribution > 0 && boss.config.DamageResource != 0 {
		drops = mergeDrop(drops, dropTypeResource, boss.config.DamageResource, contribution)
	}
	return drops
}

// actBossOperation is the boss battle page's CS_11202: cmd 1, a ticket for
// an extra bonus clear of stage arg1 (ActivityBossExchangeTicketCommand).
func (game *Game) actBossOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	err := error(errActivityUnhandled)
	if req.GetCmd() == 1 {
		err = game.tx(context.Background(), client, func(tx *Tx) error {
			return tx.buyActBossBonus(config, req.GetArg1(), time.Now())
		})
	}
	if refused(err) {
		return game.refuseActivityOperation(client, req, config, true, err)
	}
	if err != nil {
		return err
	}
	return client.Send(&protobuf.SC_11203{Result: result(nil)})
}
