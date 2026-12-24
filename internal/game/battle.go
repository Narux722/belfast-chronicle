package game

import (
	"context"
	"math/rand/v2"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// const.lua SYSTEM_*: what a battle is
const (
	systemScenario = 1 // a battle on a campaign map
	systemDuel     = 3 // an exercise
)

// ys.Battle.BattleConst.BattleScore: above C is a win (Chapter:writeBack)
const (
	scoreC = 1
	scoreA = 3
	scoreS = 4
)

// The client never computes battle exp: BattleGateScenario adds the reply's
// ship_exp_list and player_exp (FinishStageCommand.addShipsExp,
// GeneralPlayerCosume) and no table has the rates, which are server-side
// (battleExp, server/battle_exp.json).
const (
	maxIntimacy = 10000 // motor: the shares of a battle's exp are in server/battle_exp.json
	// scenarioPlayerExp is the commander exp of a won campaign battle with 3
	// ships, what a win gives without server/battle_exp.json. The capture's
	// 65 had the new commanders' double EXP on (shipBattleExp).
	scenarioPlayerExp = 32
	// scenarioGold / scenarioBossGold are the coins (Coins, 59001 in the
	// award lists) a won normal / boss battle drops on average; the amount
	// isn't in the client data.
	// motor: by the players' measures (battlegold.go, by the fleet too); the
	// capture's one sortie to 1-1 had 9 and 44
	scenarioGold     = 18
	scenarioBossGold = 65
	// a boss battle's draws from the chapter's award pools (capture: one tech
	// pack, three gear parts, one ship)
	bossTechPacks = 1
	bossGearParts = 3
	bossShips     = 1
)

// handleBeginStage starts a battle (BeginStageCommand.SendRequest, CS_40001).
// key is the token the client mixes into its CS_40003 check value; ships
// lose battle_consume_energy morale (the client does the same on result 0).
// On a campaign map the fleet must stand on the enemy being fought; a daily
// challenge must be playable and costs the fleet's start oil
// (battleStartOil, refused without enough).
func (game *Game) handleBeginStage(client *connection.Client, req *protobuf.CS_40001) error {
	ctx := context.Background()
	if req.GetSystem() == systemDuel {
		return game.beginDuel(client, req)
	}
	// motor: the ships' morale through the ticks gone by, as the client did (shipmorale.go)
	if err := game.DB.InTx(ctx, func(queries *db.Queries) error {
		return newTx(ctx, queries, client.CommanderID).settleMorale(time.Now())
	}); err != nil {
		return err
	}
	if req.GetSystem() == systemGuild {
		return game.beginGuildBoss(client, req)
	}
	if req.GetSystem() == systemChallenge {
		return game.beginChallenge(client, req)
	}
	if req.GetSystem() == systemLimitChallenge {
		return game.beginLimitChallenge(client, req)
	}
	if req.GetSystem() == systemWorldBoss {
		return game.beginWorldBoss(client, req)
	}
	if req.GetSystem() == systemWorld {
		return game.beginWorld(client, req)
	}
	// motor: the boss rush's and the story mode's battles (bossrush.go)
	switch req.GetSystem() {
	case systemBossRush, systemBossRushEX, systemBossRushCollab: // motor: and the DATE A LANE collab's (collabbossrush.go)
		return game.beginBossRush(client, req)
	case systemBossSingle, systemBossSingleVariable: // motor: the boss stages' battles (bosssinglebattle.go, 17: bosssinglevariable.go)
		return game.beginBossSingle(client, req)
	case systemActBoss, systemHPShareActBoss, systemActBossSP: // motor: the boss battle events (activitybossbattle.go)
		return game.beginActBoss(client, req)
	case systemPerform:
		return game.beginPerform(client, req)
	}
	var scenario *chapterSession // motor: the campaign battle's oil (scenariooil.go)
	if req.GetSystem() == systemScenario {
		session, err := loadChapter(ctx, game.DB.Queries, client.CommanderID)
		if err != nil {
			return err
		}
		if err := session.battleRefusal(req.GetData(), req.GetShipIdList()); err != nil { // motor: the reason in the log (battlerefusal.go)
			return client.Send(&protobuf.SC_40002{Result: refusedBegin(client, req, err)}) // motor: the reason in the log (battlerefusal.go)
		}
		scenario = session // motor: the sortie whose oil the battle charges (scenariooil.go)
	}
	if req.GetSystem() == systemRoutine || req.GetSystem() == systemSubRoutine {
		err := checkDailyBegin(ctx, game.DB.Queries, client.CommanderID, req.GetData(), time.Now())
		if refused(err) {
			return client.Send(&protobuf.SC_40002{Result: refusedBegin(client, req, err)}) // motor: the reason in the log (battlerefusal.go)
		}
		if err != nil {
			return err
		}
	}
	squad := scenario.squadShips()                                                                   // motor: the ships the stage lends aren't in the dock (npcsquads.go)
	byID, err := shipsByID(ctx, game.DB.Queries, client.CommanderID, squad.own(req.GetShipIdList())) // motor: idem
	if err != nil {
		return err
	}
	err = game.tx(ctx, client, func(tx *Tx) error {
		// a daily challenge costs its start oil now (BattleGateRoutine /
		// BattleGateSubRoutine.Entrance), its end oil on a win (finishDaily)
		if req.GetSystem() == systemRoutine || req.GetSystem() == systemSubRoutine {
			if err := tx.SpendResource(ResourceOil, battleStartOil(byID)); err != nil {
				return err
			}
		}
		// motor: a campaign battle costs its start oil now, its end oil on a
		// win (scenariooil.go)
		if scenario != nil {
			start, _ := scenarioBattleOil(scenario, expeditionTemplates[req.GetData()], squad.with(byID)) // motor: with the lent ships (npcsquads.go)
			if err := tx.SpendResource(ResourceOil, start); err != nil {
				return err
			}
			if err := tx.handoverBattleBegins(scenario, time.Now()); err != nil { // motor: handovertime.go
				return err
			}
		}
		for _, id := range req.GetShipIdList() {
			ship, ok := byID[id]
			if !ok {
				continue
			}
			ship.Energy -= min(ship.Energy, battleMorale(scenario)) // motor: a campaign battle's x GetExtraCostRate, none on EX (scenariooil.go)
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

// battleCell is the cell the fleet of those ships fights on, if it holds expedition id.
func (session *chapterSession) battleCell(id uint32, ships []uint32) *protobuf.CHAPTERCELLINFO_P13 {
	group := session.fightingGroup(ships) // motor: which of the two on an enemy (fightingfleet.go)
	if group == nil {
		return nil
	}
	cell := session.enemyAt(group.GetPos().GetRow(), group.GetPos().GetColumn()) // motor: a Siren fleet too (chapterchampions.go)
	if cell == nil || cell.GetItemId() != id {
		return nil
	}
	return cell
}

// handleFinishStage settles a battle (FinishStageCommand.SendRequest,
// CS_40003). On a campaign map a win (score above C) disables the enemy's
// cell (an ambush's is cleared), the fleet spends one ammo and keeps its hp.
// The reply's ship_exp_list is exp gained (the client levels ships itself),
// intimacy is 10000 + affinity gained, energy extra morale spent;
// commander_exp the EXP of the fleet's meowfficers (grantBattleMeowfficerExp);
// drop_info is added by the client through PlayerConst.addTranDrop, new
// ships come in SC_12042 right after, then the mailbox counts (SC_30001).
func (game *Game) handleFinishStage(client *connection.Client, req *protobuf.CS_40003) error {
	ctx := context.Background()
	if req.GetSystem() == systemDuel {
		return game.finishDuel(client, req)
	}
	if req.GetSystem() == systemGuild {
		return game.finishGuildBoss(client, req)
	}
	if req.GetSystem() == systemChallenge {
		return game.finishChallenge(client, req)
	}
	if req.GetSystem() == systemLimitChallenge {
		return game.finishLimitChallenge(client, req)
	}
	if req.GetSystem() == systemWorldBoss {
		return game.finishWorldBoss(client, req)
	}
	if req.GetSystem() == systemWorld {
		return game.finishWorld(client, req)
	}
	if req.GetSystem() == systemRoutine || req.GetSystem() == systemSubRoutine {
		return game.finishDaily(client, req)
	}
	// motor: the boss rush's and the story mode's battles (bossrush.go)
	switch req.GetSystem() {
	case systemBossRush, systemBossRushEX, systemBossRushCollab: // motor: (collabbossrush.go)
		return game.finishBossRush(client, req)
	case systemBossSingle, systemBossSingleVariable: // motor: (bosssinglebattle.go, 17: bosssinglevariable.go)
		return game.finishBossSingle(client, req)
	case systemActBoss, systemHPShareActBoss, systemActBossSP: // motor: (activitybossbattle.go)
		return game.finishActBoss(client, req)
	case systemPerform:
		return game.finishPerform(client, req)
	}
	if req.GetSystem() != systemScenario {
		return client.Send(&protobuf.SC_40004{Result: result(nil)})
	}
	session, err := loadChapter(ctx, game.DB.Queries, client.CommanderID)
	if err != nil {
		return err
	}
	var cell *protobuf.CHAPTERCELLINFO_P13
	fighting := shipsFought(req.GetStatistics()) // motor: fightingfleet.go
	if session != nil {
		cell = session.battleCell(req.GetData(), fighting) // motor: idem
	}
	expedition, known := expeditionTemplates[req.GetData()]
	if cell == nil { // motor: the reason in the log (battlerefusal.go)
		return client.Send(&protobuf.SC_40004{Result: refusedEnd(client, req, session.battleRefusal(req.GetData(), fighting))}) // motor: the reason in the log (battlerefusal.go)
	}
	if !known {
		return client.Send(&protobuf.SC_40004{Result: refusedEnd(client, req, refusal{"not a stage of the client", resultFailed})}) // motor: the reason in the log (battlerefusal.go)
	}
	group := session.fightingGroup(fighting) // motor: fightingfleet.go
	score := min(req.GetScore(), scoreS)
	win := score > scoreC
	if _, known := battleExp.ship[score]; !known {
		logger.WithFields("Battle", logger.FieldValue("score", score)).Warn("no ship exp rate for this score, ships get no exp")
	}

	statShips := make([]uint32, len(req.GetStatistics()))
	for i, stat := range req.GetStatistics() {
		statShips[i] = stat.GetShipId()
	}
	squad := session.squadShips()    // motor: the ships the stage lends fight and get nothing, nor are they in the dock (npcsquads.go)
	statShips = squad.own(statShips) // motor: idem
	byID, err := shipsByID(ctx, game.DB.Queries, client.CommanderID, statShips)
	if err != nil {
		return err
	}
	commander, err := game.DB.GetCommander(ctx, client.CommanderID)
	if err != nil {
		return err
	}
	// motor: the end oil of a won battle, from the ships' levels before its
	// exp (BattleGateScenario.Exit reads getFleetCost first; scenariooil.go):
	// the fleet's ships afloat and the aiding submarines'
	fought := squad.with(byID) // motor: the commander's ships and the lent ones (npcsquads.go)
	aiding := session.aidingSubmarines(byID)
	startOil, endOil := scenarioBattleOil(session, expedition, groupShipsAfloat(group, fought))
	endOil += scenarioSubmarineAidOil(session, aiding)

	reply := &protobuf.SC_40004{Result: result(nil)}
	var events []TaskEvent
	// motor: the profile's sorties, but for an event's EX stage (battlerecord.go)
	if !chapterOilRules()[session.template.id].extra {
		events = append(events, sortieEvents(systemScenario, win)...)
	}
	if win {
		// motor: the chapter as target ("Defeat 8-4", "Clear SP3 10
		// times"); the tasks without one count any target
		events = append(events, TaskEvent{SubType: TaskSubWin, Target: session.template.id, Count: 1})
		events = append(events, manualScenarioEvents(session, expedition.isBoss())...) // motor: manualsteps.go, War Archives and Clearing Mode
		// motor: a win with these ships, for the META missions (metatasks.go)
		events = append(events, TaskEvent{SubType: metaSubWinWithShip, Target: expedition.Level, Count: 1, Fleet: statShips})
		if score >= scoreA {
			events = append(events, TaskEvent{SubType: TaskSubWinA, Count: 1})
		}
		if score >= scoreS {
			events = append(events, TaskEvent{SubType: TaskSubWinS, Count: 1})
		}
		if expedition.isBoss() {
			// motor: the chapter as target; the ships afloat, for the avatar frames' tasks (avatarframetasks.go)
			events = append(events, TaskEvent{SubType: TaskSubDefeatBoss, Target: session.template.id, Count: 1, Afloat: squad.own(shipsAfloat(req.GetStatistics()))})
		}
		// motor: the kills by enemy template id too (sub type 12,
		// bossrush.go), the wins with a given ship and the bosses
		// defeated with one afloat (questprogress.go, bossafloat.go)
		events = append(events, killEvents(req.GetKillIdList())...)
		storied, err := storyShips(ctx, game.DB.Queries, client.CommanderID, startOil+endOil)
		if err != nil {
			return err
		}
		events = append(events, questShipWins(byID, storied)...) // motor: the secretary's story counts her own copy (questprogress.go)
		if expedition.isBoss() {
			events = append(events, bossAfloatEvents(req.GetData(), req.GetStatistics(), byID)...)
		}
	} else if kills := len(req.GetKillIdList()); kills > 0 {
		events = append(events, campaignMetaLossEvent(kills)) // motor: a lost battle's kills, for the META "Defeat 1 enemy" (metatasks.go)
	}
	mvp := battleMVP(req.GetStatistics(), fought) // motor: a lent ship too (npcsquads.go)
	reply.Mvp = proto.Uint32(mvp)
	flagship := uint32(0)
	if len(group.ShipList) > 0 {
		flagship = group.ShipList[0].GetId()
	}
	for _, stat := range req.GetStatistics() {
		for _, inChapter := range group.ShipList {
			if _, ok := fought[stat.GetShipId()]; ok && inChapter.GetId() == stat.GetShipId() { // motor: the lent ships' HP too (npcsquads.go)
				inChapter.HpRant = proto.Uint32(min(stat.GetHpRest(), fullHP))
			}
		}
	}
	// motor: the ship_battle_exp and ship_battle_intimacy buffs (benefitbuffs.go)
	expBuff, err := benefitSum(ctx, game.DB.Queries, client.CommanderID, benefitShipBattleExp, session.info.GetId(), time.Now())
	if err != nil {
		return err
	}
	// motor: the new commander's rookie_battle_exp, ships' and commander's EXP (benefitbuffs.go)
	rookieBuff, err := benefitSum(ctx, game.DB.Queries, client.CommanderID, benefitRookieBattleExp, session.info.GetId(), time.Now())
	if err != nil {
		return err
	}
	skillExp, err := battleExpSkills(ctx, game.DB.Queries, client.CommanderID, byID) // motor: the EXP skills of the ships that fought (expskills.go)
	if err != nil {
		return err
	}
	extraStage := chapterOilRules()[session.template.id].extra // motor: an event's EX stage, which gives no EXP [wiki EN: Crimson Echoes, Iris of Light and Dark (strong)]
	ships := settleBattleShips(req.GetStatistics(), byID, func(ship db.Ship) uint32 {
		if extraStage {
			return 0 // motor: (above)
		}
		return shipBattleExp(expedition, chapterUpRate(session)*(1+(expBuff+rookieBuff+skillExp(ship))/100), score, ship, ship.ID == flagship, ship.ID == mvp) // motor: chapter_up (chapteroperation.go), ship_battle_exp and rookie_battle_exp (benefitbuffs.go)
	}, win, mvp)
	intimacyBuff, err := benefitSum(ctx, game.DB.Queries, client.CommanderID, benefitShipBattleIntimacy, session.info.GetId(), time.Now())
	if err != nil {
		return err
	}
	raiseAffinity(&ships, chapterUpRate(session)+intimacyBuff) // motor: chapter_up's affection (chapteroperation.go) and ship_battle_intimacy (benefitbuffs.go)
	// motor: the frontier town's pioneers gain more affinity (frontiertown.go)
	if err := game.frontierPioneerAffinity(ctx, client.CommanderID, &ships, win, time.Now()); err != nil {
		return err
	}
	events = append(events, ships.events...)
	reply.ShipExpList = ships.exps
	updated, proficiency, techLevel := ships.updated, ships.proficiency, ships.techLevel
	fleetSize := uint32(len(updated) + squad.in(req.GetStatistics())) // motor: the lent ships count for the commander's EXP (npcsquads.go)
	group.Bullet = proto.Uint32(group.GetBullet() - min(group.GetBullet(), 1))
	spendPassiveStrategies(group) // motor: the flares (chapterstrategies.go)
	// motor: Unrestricted Support used out of the submarine's range (chapterhunting.go)
	if err := game.useUnrestrictedSupport(ctx, client.CommanderID, session, group.GetPos(), aiding); err != nil {
		return err
	}
	session.settleSubmarineAid(req.GetStatistics(), aiding)                                                                                                                                    // motor: the aiding submarines' hp and ammo (chapterfleets.go)
	reply.PlayerExp = proto.Uint32(playerBattleExpExt(expedition.Level, score, battleExpOfFleet(fleetSize), commander.Level, battleExp.playerGaps, chapterUpRate(session)*(1+rookieBuff/100))) // motor: chapter_up (chapteroperation.go), rookie_battle_exp (benefitbuffs.go)

	if extraStage { // motor: nor for the commander
		reply.PlayerExp = proto.Uint32(0)
	}

	session.recordBattleScore(score)             // motor: the sortie's scores, the Full Combo star (chapterstars.go)
	ambush := cell.GetItemType() == attachAmbush // motor: its cell is emptied below
	if win {
		session.mapFleetBattleWon(cell)     // motor: the battle brings the next wave (chapterwaves.go)
		session.gainVisibility(group, cell) // motor: the fleet sees further in the fog (chapterfog.go)
		session.debuffFleet(group, cell)    // motor: what a boss before the last leaves on it (chapterbosses.go)
		if cell.GetItemType() == attachAmbush {
			setCell(cell, attachNone, 0, 0)
		} else {
			cell.ItemFlag = proto.Uint32(cellFlagDisabled)
		}
		events = append(events, buffWinEvents(session)...) // motor: a win with the chapter's buffs on, Fever Mode (chapterfever.go)
		group.KillCount = proto.Uint32(group.GetKillCount() + 1)
		session.info.KillCount = proto.Uint32(session.info.GetKillCount() + 1)
		session.info.ContinuousKillCount = proto.Uint32(session.info.GetContinuousKillCount() + 1)
		reply.DropInfo = scenarioDrops(session.template, expedition, score)         // motor: (chapterships.go)
		reply.DropInfo = append(reply.DropInfo, clearBonus(session, expedition)...) // motor: the Clear Bonus (chapterclearbonus.go)
		// motor: the event's PT on its maps (eventpt.go),
		// the day's first wins on the map x its bonus (eventdailybonus.go)
		ptDrops, err := game.eventDailyBonusDrops(ctx, client.CommanderID, session.template, expedition.isBoss(), time.Now(),
			eventPTBattleDrops(session.template, req.GetData(), expedition.isBoss(), time.Now()))
		if err != nil {
			return err
		}
		// motor: the Spring Fireworks Party's fireworks (springfireworks.go)
		var fireworks []*protobuf.DROPINFO
		if expedition.isBoss() {
			if fireworks, err = puzzleWinDrops(ctx, game.DB.Queries, client.CommanderID, session.template, time.Now()); err != nil {
				return err
			}
		}
		chosen, err := chosenCompanions(ctx, game.DB.Queries, client.CommanderID, time.Now()) // motor: who doubles a companion page's (loveletterup.go)
		if err != nil {
			return err
		}
		fleet := companionFleet{req.GetStatistics(), byID, chosen}
		reply.DropInfo = append(reply.DropInfo, fleetEventPT(ptDrops, req.GetData(), expedition.isBoss(), fleet, time.Now())...)                 // motor: with what the fleet's ships add (eventshipbonus.go)
		reply.DropInfo = append(reply.DropInfo, companionTrustDrops(session.template, req.GetData(), expedition.isBoss(), fleet, time.Now())...) // motor: a companion page's trust on bosses (companiontrust.go)
		reply.DropInfo = append(reply.DropInfo, campaignFragments(session.template, expedition.isBoss(), time.Now())...)                         // motor: Puzzle Connect's fragments from the campaign (puzzleconnect.go)
		reply.DropInfo = append(reply.DropInfo, fireworks...)                                                                                    // motor: (springfireworks.go)
		events = append(events, stageShipEvents(reply.DropInfo)...)                                                                              // motor: the ships a stage drops, for a medal (trophycounts.go)
		reply.ExtraDropInfo = operationExtraDrops(session, expedition, score, ptDrops)                                                           // motor: the operation item's extra drops (chapteroperation.go)
		events = append(events, stageShipEvents(reply.ExtraDropInfo)...)                                                                         // motor: (trophycounts.go)
	} else {
		session.info.ContinuousKillCount = proto.Uint32(0)
	}

	// capture: task progress and archive updates (SC_17002) before the
	// result, the new ships (SC_12042) after it
	var metaSkillUpdates []*protobuf.SKILL_INFO // motor: an extension point (motor_ext.go), Tactical Research EXP
	err = game.tx(ctx, client, func(tx *Tx) error {
		queries := tx.Queries
		tx.newShipsAfterReply = true
		tx.event(events...)
		if err := tx.handoverBattleEnds(session, req.GetTotalTime(), time.Now()); err != nil { // motor: handovertime.go
			return err
		}
		if techLevel {
			tx.techPointsChanged()
		}
		for _, ship := range updated {
			if err := saveShipBattleState(tx, ship); err != nil { // motor: and the medals its archive entry moves (trophycounts.go)
				return err
			}
		}
		// motor: the end oil of a won battle (scenariooil.go); the client
		// checked the start and end oil before the battle
		if err := tx.spendBattleEndOil(win, endOil); err != nil {
			return err
		}
		if win {
			progress, err := chapterProgress(ctx, queries, client.CommanderID, session.template.id)
			if err != nil {
				return err
			}
			if expedition.isBoss() && !earlierBoss(cell) { // motor: a stage's bosses before the last count as escorts (chapterbosses.go)
				progress.KillBossCount++
			} else if !ambush && countsEscorts(session.template.id) { // motor: an ambush isn't one of the map's fleets, for the client either (writeBack: AttachEnemy, AttachElite, AttachChampion); nor do they count for another star (chapterstars.go)
				progress.KillEnemyCount++
			}
			if err := queries.SaveChapterProgress(ctx, db.SaveChapterProgressParams(progress)); err != nil {
				return err
			}
		}
		if win && cell.GetItemType() == attachBoss { // motor: the Grand Capture's transport (chaptercapture.go)
			if err := tx.rollCapture(session); err != nil {
				return err
			}
		}
		if err := addCommanderExp(tx, reply.GetPlayerExp()); err != nil {
			return err
		}
		if win {
			var err error
			if reply.CommanderExp, err = tx.grantBattleMeowfficerExp(session.template, expedition, group, updated, chapterUpRate(session)); err != nil { // motor: chapter_up (chapteroperation.go)
				return err
			}
		}
		if err := tx.grantDrops(reply.DropInfo); err != nil {
			return err
		}
		// motor: the operation item's extra drops (chapteroperation.go)
		if err := tx.grantDrops(reply.ExtraDropInfo); err != nil {
			return err
		}
		if err := tx.recordChapterDrops(session.template.id, reply.ExtraDropInfo); err != nil {
			return err
		}
		if win && extraStage { // motor: the EX stage's record, as the client keeps it (extrachapterrank.go)
			if err := tx.raiseExtraChapterRecord(req.GetData(), req.GetTotalTime(), req.GetExtraParam(), time.Now()); err != nil {
				return err
			}
		}
		if win { // motor: the PT pages that count battles (eventpt.go)
			if err := tx.creditBattlePT(uint32(len(req.GetKillIdList())), time.Now()); err != nil {
				return err
			}
		}
		if win && urgentEnterChance(session.template.id) > 0 { // motor: a chance at an urgent commission (urgentcommissions.go)
			chance := uint32(urgentChanceCommon) // motor: the boss's chance is higher
			if expedition.isBoss() {
				chance = urgentChanceBoss
			}
			if err := tx.offerUrgentCommissions([]uint32{chance}, commander.Level, time.Now()); err != nil {
				return err
			}
		}
		if err := tx.recordChapterDrops(session.template.id, reply.DropInfo); err != nil {
			return err
		}
		if err := tx.addClassProficiency(proficiency, time.Now()); err != nil {
			return err
		}
		if err := metaBattleExpExt(tx, &metaSkillUpdates, updated); err != nil { // motor: an extension point (motor_ext.go)
			return err
		}
		return session.save(ctx, queries, client.CommanderID)
	})
	if err != nil {
		return err
	}
	// motor: the battle that wins a Hard map takes one of the day's quota (dailyquotas.go)
	if win {
		if err := game.tellHardQuota(ctx, client, session, time.Now()); err != nil {
			return err
		}
	}
	// capture: the mailbox counts follow the result (mail arrived meanwhile)
	counts, err := mailCounts(ctx, game.DB.Queries, client.CommanderID)
	if err != nil {
		return err
	}
	if err := client.PushAfterReply(counts); err != nil {
		return err
	}
	if err := pushMetaSkillsExt(client, metaSkillUpdates); err != nil { // motor: an extension point (motor_ext.go)
		return err
	}
	return client.Send(reply)
}

// feedsClass tells whether a ship's battle exp, once added (addShipExp),
// gives the lecture hall proficiency (FinishStageCommand.addShipsExp with
// accumulate, as BattleGateScenario passes): a ship that can_get_proficency
// above gameset level_get_proficency, or at that level with exp left.
func feedsClass(ship db.Ship) bool {
	return shipLevelings[ship.TemplateID].accumulate &&
		(ship.Level > levelGetProficency || ship.Level == levelGetProficency && ship.Exp > 0) // motor: the level at which the client begins it (finishstagecommand.lua)
}

// battleMVP is the ship of the statistics that dealt the most damage (the
// first one on a tie), among byID's.
func battleMVP(stats []*protobuf.STATISTICSINFO, byID map[uint32]db.Ship) uint32 {
	mvp, best := uint32(0), uint32(0)
	for _, stat := range stats {
		if _, ok := byID[stat.GetShipId()]; ok && (mvp == 0 || stat.GetDamageCause() > best) {
			mvp, best = stat.GetShipId(), stat.GetDamageCause()
		}
	}
	return mvp
}

// battleShips is what a battle's ships get (settleBattleShips).
type battleShips struct {
	exps        []*protobuf.SHIP_EXP // SC_40004 ship_exp_list
	updated     []db.Ship            // to save (saveShipBattleState)
	proficiency []uint32             // exps the lecture hall takes a share of
	techLevel   bool                 // a ship reached level 120: pt_level
	events      []TaskEvent          // the exp earned (TaskSubSortieExp)
}

// settleBattleShips gives the ships of a battle's statistics (the ones of
// byID) their exp (FinishStageCommand.addShipsExp: exp of each, added by
// the client with accumulate) and, on a win, affinity (intimacy 10000 +
// affinity gained).
func settleBattleShips(stats []*protobuf.STATISTICSINFO, byID map[uint32]db.Ship, exp func(db.Ship) uint32, win bool, mvp uint32) battleShips { // motor: a win gives the flagship no more affinity
	var result battleShips
	for _, stat := range stats {
		ship, ok := byID[stat.GetShipId()]
		if !ok {
			continue
		}
		gained := exp(ship)
		result.events = append(result.events, TaskEvent{SubType: TaskSubSortieExp, Count: gained, Nation: shipTemplateOf(ship.TemplateID).Nationality}) // motor: (trophycounts.go)
		shipExp := &protobuf.SHIP_EXP{ShipId: proto.Uint32(ship.ID), Exp: proto.Uint32(gained)}
		// motor: affinity by morale, up to the oathed cap, and the morale a sunk ship loses (affinity.go)
		settleBattleAffinity(&ship, shipExp, stat, win, battleAffinity(ship.ID == mvp))
		result.exps = append(result.exps, shipExp)
		before := ship.Level
		addShipExp(&ship, gained)
		result.techLevel = result.techLevel || (before < techShipLevel && ship.Level >= techShipLevel)
		if feedsClass(ship) {
			result.proficiency = append(result.proficiency, gained)
		}
		result.updated = append(result.updated, ship) // motor: the affinity is settleBattleAffinity's (affinity.go)
	}
	return result
}

// battleAffinity is the affinity (intimacy, 1/100) a win gives: 0.0625 or so
// and twice that for the MVP (EN wiki, Affinity; JP wiki, 好感度について, which
// counts 176 wins from 50 to 61; CN wiki, 好感度: 0.06 or 0.07, some 16 sorties
// a point, 双倍 the MVP). It is random server-side, measured from 3 to 9 (EN
// wiki, Talk:Affinity). motor: none of them gives the flagship more; the
// capture's two battles, 4-5 for any ship, 4-9 for the flagship and 8-14 for
// the MVP, are that same roll.
func battleAffinity(mvp bool) uint32 { // motor: as above
	gain := battleAffinityLeast + rand.Uint32N(battleAffinityMost-battleAffinityLeast+1) // motor: idem
	if mvp {
		gain *= 2 // motor: idem
	}
	return gain
}

// motor: the least and the most affinity (1/100) a win gives a ship that isn't
// the MVP.
const (
	battleAffinityLeast = 3
	battleAffinityMost  = 9
)

func saveShipBattleState(tx *Tx, ship db.Ship) error {
	// motor: the archives keep the level and the affinity the battle left,
	// as the client's do after each one (BayProxy:updateShip); the medals
	// count from them (trophycounts.go)
	if _, err := tx.raiseArchive(ship); err != nil {
		return err
	}
	return tx.UpdateShipBattleState(tx.ctx, db.UpdateShipBattleStateParams{
		Level:       ship.Level,
		Exp:         ship.Exp,
		Intimacy:    ship.Intimacy,
		Energy:      ship.Energy,
		ID:          ship.ID,
		CommanderID: ship.CommanderID,
	})
}

// scenarioDrops rolls a won battle's loot. Drop tables live server-side; this
// follows the capture: coins for every battle, and for a boss a Specialized
// Core plus draws from the chapter's award pools (tech pack, gear parts, a
// ship), in the capture's order.
// motor: with the battle's score, the ship by the fleet and the score (chapterships.go)
// motor: an event's EX stage gives nothing [wiki EN: Crimson Echoes, Iris of Light and Dark (strong); cliente 9.4.82: no EX chapter has awards and no boss of theirs an award_display]
func scenarioDrops(template *chapterTemplate, expedition expeditionTemplate, score uint32) []*protobuf.DROPINFO {
	if chapterOilRules()[template.id].extra {
		return nil
	}
	if !expedition.isBoss() {
		ship := scenarioShipDrop(template, expedition, score)                                                                                       // motor: (chapterships.go)
		return append(enemyItemDropsExt(template, []*protobuf.DROPINFO{dropInfo(dropTypeResource, ResourceGold, battleGold(expedition))}), ship...) // motor: an extension point (motor_ext.go); the fleet's coins (battlegold.go)
	}
	var drops []*protobuf.DROPINFO                             // motor: the Specialized Cores of the stage, not always one (bosscores.go)
	if cores := bossCoresExt(bossCores(template)); cores > 0 { // motor: an extension point (motor_ext.go)
		drops = append(drops, dropInfo(dropTypeVItem, vitemSpecializedCore, cores)) // motor: idem
	} // motor: idem
	drops = append(drops, dropInfo(dropTypeResource, ResourceGold, stageBossGold(template))) // motor: idem (bossloot.go)
	drops = bossAwardDrops(template, score, drops)                                    // motor: every pool of the list, by what it holds (bossloot.go)
	return append(drops, scenarioShipDrop(template, expedition, score)...)            // motor: (chapterships.go)
}

// appendDraws draws count times from pool, merging repeats (the capture's
// "17041 x2").
func appendDraws(drops []*protobuf.DROPINFO, pool []dropRef, count int) []*protobuf.DROPINFO {
	if len(pool) == 0 {
		return drops
	}
	start := len(drops)
	for range count {
		ref := pool[rand.IntN(len(pool))]
		merged := false
		for _, existing := range drops[start:] {
			if ref.kind != dropTypeShip && existing.GetType() == ref.kind && existing.GetId() == ref.id {
				existing.Number = proto.Uint32(existing.GetNumber() + 1)
				merged = true
			}
		}
		if !merged {
			drops = append(drops, dropInfo(ref.kind, ref.id, 1))
		}
	}
	return drops
}
