package game

// The boss battle events' battles (ACTIVITY_TYPE_BOSS_BATTLE_MARK_2 52;
// Spring Festive Fiasco, 5178 in r05; static audit of the rotations B,
// A3).
//
// What the client fixes [cliente: mod/battle/command/gate/battlegateactboss.lua,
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
//     SC_26033 point;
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

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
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
			// the custom challenge's stage (1789005 for 1789004's boss): the
			// stages' expeditions after the EX's
			if stage > config.ExExpedition && stage-config.ExExpedition < 10 {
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
			// battle_cost_template[15]: no oil, no morale; the buffs chosen
			// are the page's history (UpdateHistoryBuffs: data2_list)
			return nil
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
			if err := saveShipBattleState(ctx, tx.Queries, ship); err != nil {
				return err
			}
		}
		return nil
	})
	if refused(err) {
		return client.Send(&protobuf.SC_40002{Result: result(err)})
	}
	if err != nil {
		return err
	}
	return client.Send(&protobuf.SC_40002{Result: result(nil), Key: proto.Uint32(rand.Uint32N(10000))})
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

// actBossInfo resets list 1 at a new day (activityInfo fills it as stored).
func actBossInfo(info *protobuf.ACTIVITYINFO, lists map[uint32][]*protobuf.KEYVALUE_P11, now time.Time) {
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
