package game

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// ChapterConst attachments (CHAPTERCELLINFO_P13.item_type)
const (
	attachNone   = 0
	attachElite  = 4
	attachAmbush = 5
	attachEnemy  = 6
	attachBoss   = 8
)

// ChapterConst cell flags (CHAPTERCELLINFO_P13.item_flag)
const (
	cellFlagActive   = 0
	cellFlagDisabled = 1 // a defeated enemy keeps its cell, disabled
	cellFlagAmbush   = 2 // an ambush waiting for the fleet's answer (OpAmbush)
)

// ChapterConst.Op* (CS_13103.act)
const (
	opRetreat    = 0
	opMove       = 1
	opAmbush     = 4
	opEnemyRound = 8
	opSubState   = 9
	opRequest    = 49
)

// fullHP is a ship's hp_rant at full health (ten-thousandths).
const fullHP = 10000

// bossSpawnFlag marks the cells the boss can appear on: the capture sends
// flag_list [1] on 1-1's boss cell from the start, it has no client meaning.
const bossSpawnFlag = 1

// chapterDueExtra: the capture's CURRENTCHAPTERINFO.time is start_time plus
// chapter_template.time plus 365 days.
const chapterDueExtra = 365 * 24 * 3600

// chapterSession is the active sortie, stored as the CURRENTCHAPTERINFO the
// client gets plus the scripted ambushes already sprung.
type chapterSession struct {
	template *chapterTemplate
	info     *protobuf.CURRENTCHAPTERINFO
	ambushed db.Cells
	// motor: the Siren fleets placed since SC_13105 last carried them (chapterchampions.go)
	newChampions []*protobuf.CHAPTERCELLINFO_P13
	// motor: the cells a chasing Siren fleet treats as the boss's (chapterchampionmove.go)
	chaseBossCells map[[2]uint32]bool
	// motor: the cells whose weather changed since SC_13105 last told it (chapterweather.go)
	newWeather []*protobuf.CELLFLAG
	// motor: the cells the events changed and the statuses the client knows (chapterevents.go)
	newCells   []*protobuf.CHAPTERCELLINFO_P13
	toldStatus []uint32
	newActs    []*protobuf.AI_ACT_P13 // motor: what the events did to the fleets (chaptermissiles.go)
	mended     bool                   // motor: the sortie was completed as it was loaded: the login keeps it (chapterevents.go)
}

// loadChapter returns the commander's active chapter, nil if there is none.
func loadChapter(ctx context.Context, queries *db.Queries, commanderID uint32) (*chapterSession, error) {
	row, err := queries.GetChapterState(ctx, commanderID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	info := &protobuf.CURRENTCHAPTERINFO{}
	if err := proto.Unmarshal(row.State, info); err != nil {
		return nil, err
	}
	// motor: a Clearing Mode sortie runs on its chapter_template_loop row (chapterloop.go)
	template := chapterTemplateFor(info.GetId(), info.GetLoopFlag() == 1)
	if template == nil {
		return nil, fmt.Errorf("active chapter %d has no template", info.GetId())
	}
	session := &chapterSession{template: template, info: info, ambushed: row.Ambushed}
	session.mendVisibility() // motor: a sortie in the fog saved without its visibility (chapterfog.go)
	session.mendHarbour()    // motor: a harbour stage's sortie saved without the harbour's HP (chapterharbour.go)
	session.mendEvents()     // motor: a sortie saved without its stage's events (chapterevents.go)
	session.toldStatus = slices.Clone(info.GetExtraFlagList())
	return session, nil
}

func (session *chapterSession) save(ctx context.Context, queries *db.Queries, commanderID uint32) error {
	state, err := proto.Marshal(session.info)
	if err != nil {
		return err
	}
	return queries.SaveChapterState(ctx, db.SaveChapterStateParams{
		CommanderID: commanderID,
		State:       state,
		Ambushed:    session.ambushed,
	})
}

func cellPos(row, column uint32) *protobuf.CHAPTERCELLPOS_P13 {
	return &protobuf.CHAPTERCELLPOS_P13{Row: proto.Uint32(row), Column: proto.Uint32(column)}
}

func (session *chapterSession) cell(row, column uint32) *protobuf.CHAPTERCELLINFO_P13 {
	for _, cell := range session.info.CellList {
		if cell.GetPos().GetRow() == row && cell.GetPos().GetColumn() == column {
			return cell
		}
	}
	return nil
}

func (session *chapterSession) group(id uint32) *protobuf.GROUPINCHAPTER_P13 {
	for _, group := range session.info.MainGroupList {
		if group.GetId() == id {
			return group
		}
	}
	return nil
}

// activeGroup is the fleet a battle is fought with: the one standing on an
// enemy, else the first.
func (session *chapterSession) activeGroup() *protobuf.GROUPINCHAPTER_P13 {
	for _, group := range session.info.MainGroupList {
		if session.enemyAt(group.GetPos().GetRow(), group.GetPos().GetColumn()) != nil { // motor: a Siren fleet too (chapterchampions.go)
			return group
		}
	}
	if len(session.info.MainGroupList) > 0 {
		return session.info.MainGroupList[0]
	}
	return nil
}

func isEnemyCell(cell *protobuf.CHAPTERCELLINFO_P13) bool {
	if cell == nil || cell.GetItemFlag() == cellFlagDisabled {
		return false
	}
	switch cell.GetItemType() {
	case attachEnemy, attachBoss, attachElite, attachAmbush:
		return true
	}
	return false
}

func setCell(cell *protobuf.CHAPTERCELLINFO_P13, kind, id, flag uint32) {
	cell.ItemType = proto.Uint32(kind)
	cell.ItemId = proto.Uint32(id)
	cell.ItemFlag = proto.Uint32(flag)
	cell.ItemData = proto.Uint32(0)
}

// bossesDown counts the defeated bosses, ChapterConst win condition 1.
func (session *chapterSession) bossesDown() uint32 {
	count := uint32(0)
	for _, cell := range session.info.CellList {
		if cell.GetItemType() == attachBoss && cell.GetItemFlag() == cellFlagDisabled {
			count++
		}
	}
	return count
}

// won is Chapter:CheckChapterWin for the conditions the supported chapters use.
func (session *chapterSession) won() bool {
	if session.transport() != nil { // motor: the flagship is down already (chaptercapture.go)
		return true
	}
	for _, condition := range session.template.winConditions {
		switch condition.kind {
		case 1: // bosses defeated
			if session.bossesDown() >= condition.param {
				return true
			}
		case 2: // enemies defeated
			if session.info.GetKillCount() >= condition.param {
				return true
			}
		case 5: // motor: none of that expedition stands, on a cell or as a Siren fleet (CheckChapterWin type 5)
			if standing, down := session.fleetsOf([]uint32{condition.param}); standing == 0 && down > 0 { // motor: idem
				return true // motor: idem
			} // motor: idem
		case 6: // motor: a normal fleet still standing on a cell (CheckChapterWin type 6, chapterleveldata.lua: FleetType.Normal, isValid, line)
			for _, group := range session.info.MainGroupList {
				if group.GetPos().GetRow() != condition.row || group.GetPos().GetColumn() != condition.column {
					continue
				}
				for _, ship := range group.GetShipList() {
					if ship.GetHpRant() > 0 {
						return true
					}
				}
			}
		}
	}
	return false
}

// newChapter lays the chapter out (chapter_template.grids): the fleets on the
// born cells, the first wave of enemies (spawnWave), the boss cells empty
// until bossRefresh kills.
// motor: with the submarine and support fleets and each fleet's ammo (chapterfleets.go)
func newChapter(template *chapterTemplate, fleets sortieFleets, now uint32) *protobuf.CURRENTCHAPTERINFO {
	info := &protobuf.CURRENTCHAPTERINFO{
		Id:                    proto.Uint32(template.id),
		Time:                  proto.Uint32(now + template.time + chapterDueExtra),
		Round:                 proto.Uint32(0),
		IsSubmarineAutoAttack: proto.Uint32(0), // motor: Standby, the client's default (LevelMediator2:loadSubState)
		ModelActCount:         proto.Uint32(0),
		LoopFlag:              proto.Uint32(0),
		ChapterHp:             proto.Uint32(harbourStages()[template.id].HP), // motor: the harbour's, 0 on the others (chapterharbour.go)
		KillCount:             proto.Uint32(0),
		ContinuousKillCount:   proto.Uint32(0),
		MoveStepCount:         proto.Uint32(0),
		StartTime:             proto.Uint32(now),
	}
	var born, bornSub []*protobuf.CHAPTERCELLINFO_P13 // motor: (chapterfleets.go)
	for _, grid := range template.grids {
		cell := &protobuf.CHAPTERCELLINFO_P13{Pos: cellPos(grid.row, grid.column)}
		setCell(cell, attachNone, 0, 0)
		// the client lists the grids from the end, so does the capture
		info.CellList = append([]*protobuf.CHAPTERCELLINFO_P13{cell}, info.CellList...)
		switch grid.kind {
		case gridBorn:
			born = append(born, cell)
		case gridBornSub: // motor: (chapterfleets.go)
			bornSub = append(bornSub, cell)
		case gridBoss:
			info.CellFlagList = append(info.CellFlagList, &protobuf.CELLFLAG{Pos: cellPos(grid.row, grid.column), FlagList: []uint32{bossSpawnFlag}})
		}
	}
	placeSupplies(info, template) // motor: the ammo nodes (chaptercells.go)
	session := &chapterSession{template: template, info: info}
	session.spawnWave()
	session.spawnBoxes(0)    // motor: the first wave's boxes (chaptercells.go)
	session.placeLandBases() // motor: the land bases in the fog, a harbour and its guns (chapterfog.go, chapterharbour.go)
	// motor: a boss_refresh 0 boss stands there from the start (the 76 EX
	// stages, "Omen of the Sun" 1790051: no enemies, so no battle ever
	// brought it and the map stayed empty)
	session.spawnBoss()
	shipCount := uint32(0)
	// motor: each fleet's ammo, the submarine and support fleets (chapterfleets.go)
	for i, fleet := range fleets.main {
		pos := cellPos(0, 0)
		if i < len(born) {
			pos = cellPos(born[i].GetPos().GetRow(), born[i].GetPos().GetColumn())
		} else if len(born) > 0 { // motor: SP.1 Intelligence (10000) takes two fleets and has a single born cell: off the map, the second one stopped the client (LevelGrid:updateFleet, existBarrier). Inferred: next to the first
			first := born[0].GetPos()
			if cell := session.nearestFree([2]uint32{first.GetRow(), first.GetColumn()}); cell != nil {
				pos = cellPos(cell.GetPos().GetRow(), cell.GetPos().GetColumn())
			}
		}
		info.MainGroupList = append(info.MainGroupList, newGroup(fleet.team, fleet.team.GetId(), pos, template.ammoTotal+fleet.shipAmmo)) // motor: getFleetAmmo (chapterfleets.go)
		shipCount += uint32(len(fleet.team.GetShipList()))
	}
	placeSupportFleets(info, template, fleets, bornSub) // motor: (chapterfleets.go)
	shipCount += deployedSubmarinesExt(fleets)          // motor: an extension point (motor_ext.go)
	info.InitShipCount = proto.Uint32(shipCount)
	return info
}

// handleTracking13101 starts a sortie (TrackingCommand, CS_13101): the
// fleets from FLEET_INFO.main_team enter the chapter, chapter_template.oil is
// spent (the client subtracts it too), as are remasterTicketCost War
// Archives tickets for an archive stage, and the map comes back in SC_13102.
// A SelectFleet chapter sends FleetProxy's fleets (Fleet:ChangeToElite, their
// ids), a CustomFleet one its elite fleets (Chapter.PackEliteFleetInfo: id 0,
// padded with empty teams), which are checked and saved like CS_13107's and
// numbered from 1. Each team's commander_main / commander_sub cats go along
// (GROUPINCHAPTER_P13.commander_list, checkTeamMeowfficers). Non-zero
// results make the client show levelScene_tracking_erro. No sortie starts
// while an Operational Handover runs (chapterAutoRunning).
func (game *Game) handleTracking13101(client *connection.Client, req *protobuf.CS_13101) error {
	ctx := context.Background()
	template := chapterTemplates[req.GetId()]
	if template == nil {
		return refuseSortie(client, req, "unknown chapter", errRefused) // motor: sortierefusal.go
	}
	running, err := chapterAutoRunning(ctx, game.DB.Queries, client.CommanderID)
	if err != nil {
		return err
	}
	if running {
		// motor: the map's operations and stars, the sortie's refusal reason (chapterops.go, chapterstars.go, sortierefusal.go)
		return refuseSortie(client, req, "an Operational Handover is running", errRefused) // motor: sortierefusal.go
	}
	// motor: an event map's stage only while its event runs (sortiechecks.go)
	if eventStageClosed(template, time.Now()) {
		return refuseSortie(client, req, "the event of this map is not running (act_id)", errRefused)
	}
	// motor: the daily quotas of Hard maps and SP stages (dailyquotas.go)
	if reason, err := sortieQuotaRefusal(ctx, game.DB.Queries, client.CommanderID, template); err != nil {
		return err
	} else if reason != "" {
		return refuseSortie(client, req, reason, errRefused)
	}
	// motor: Clearing Mode on a cleared chapter (chapterstars.go), and the fleets it takes: its chapter_template_loop row can
	// have its own submarines and limits, and Chapter:getConfig reads them from it (chapterloop.go)
	loop, err := sortieLoopMode(ctx, game.DB.Queries, client.CommanderID, req)
	if err != nil {
		return err
	}
	fleetRules := chapterTemplateFor(template.id, loop)
	var elite *protobuf.FLEET_INFO
	var teams []*protobuf.TEAM_INFO
	if len(fleetRules.squad) > 0 { // motor: the stage lends its fleet, whatever the client sends (npcsquads.go)
		teams = fleetRules.squadTeams()
	} else if template.fleetType == chapterCustomFleet { // motor: idem
		var err error
		elite, err = checkEliteFleet(ctx, game.DB.Queries, client.CommanderID, fleetRules, req.GetFleet()) // motor: idem
		if refused(err) {
			// motor: the map's operations and stars, the sortie's refusal reason (chapterops.go, chapterstars.go, sortierefusal.go)
			return refuseSortie(client, req, "elite fleet refused (Hard map fleet: types, limitation, meowfficers)", err) // motor: sortierefusal.go
		}
		if err != nil {
			return err
		}
		for _, team := range elite.GetMainTeam() {
			if len(team.GetShipList()) > 0 {
				teams = append(teams, &protobuf.TEAM_INFO{
					Id: proto.Uint32(uint32(len(teams) + 1)), ShipList: team.GetShipList(),
					CommanderMain: team.CommanderMain, CommanderSub: team.CommanderSub,
				})
			}
		}
	} else {
		teams = req.GetFleet().GetMainTeam()
		var ids []uint32
		for _, team := range teams {
			ids = append(ids, team.GetShipList()...)
		}
		owned, err := ownsShips(ctx, game.DB.Queries, client.CommanderID, ids)
		if err != nil {
			return err
		}
		if !owned || len(slices.Compact(slices.Sorted(slices.Values(ids)))) != len(ids) {
			// motor: the map's operations and stars, the sortie's refusal reason (chapterops.go, chapterstars.go, sortierefusal.go)
			return refuseSortie(client, req, "ships not owned or repeated", errRefused) // motor: sortierefusal.go
		}
		err = checkTeamMeowfficers(ctx, game.DB.Queries, client.CommanderID, teams, false)
		if refused(err) {
			// motor: the map's operations and stars, the sortie's refusal reason (chapterops.go, chapterstars.go, sortierefusal.go)
			return refuseSortie(client, req, "meowfficers refused", err) // motor: sortierefusal.go
		}
		if err != nil {
			return err
		}
	}
	if len(teams) == 0 {
		// motor: the map's operations and stars, the sortie's refusal reason (chapterops.go, chapterstars.go, sortierefusal.go)
		return refuseSortie(client, req, "no ships in the fleet", errRefused) // motor: sortierefusal.go
	}
	// motor: the submarine and support fleets enter the map too, each fleet with its ammo (chapterfleets.go)
	fleets, err := sortieSupportFleets(ctx, game.DB.Queries, client.CommanderID, fleetRules, req.GetFleet(), elite, teams)
	if refused(err) {
		return refuseSortie(client, req, "submarine or support fleet refused (types, count, ships repeated, meowfficers)", err)
	}
	if err != nil {
		return err
	}
	// motor: no ship on a commission, 3010 (sortiechecks.go)
	if err := sortieShipsOnCommission(ctx, game.DB.Queries, client.CommanderID, fleets); refused(err) {
		return refuseSortie(client, req, "a ship of the fleet is on a commission", err)
	} else if err != nil {
		return err
	}
	// motor: the map built from the template the sortie runs on (chapterloop.go)
	loop = loop || oldEventBossLoopExt(template, time.Now()) // motor: an extension point (motor_ext.go), an old event's boss whose pre-combat screen hangs the client
	session := &chapterSession{template: chapterTemplateFor(template.id, loop)}
	session.info = newChapter(session.template, fleets, uint32(time.Now().Unix()))
	session.startWaves()                                                                // motor: wave 0 is on the map (chapterwaves.go)
	if err := session.giveTools(ctx, game.DB.Queries, client.CommanderID); err != nil { // motor: the tool of a gathering map (chaptergathering.go)
		return err
	}
	setLoopMode(session.info, req, loop)
	session.fillSupportGauges()                                                                             // motor: Ally Support, full from the start in Clearing Mode (chapterssss.go)
	if err := placePuzzleClues(ctx, game.DB.Queries, client.CommanderID, session, time.Now()); err != nil { // motor: an open puzzle's clue box (puzzleclues.go)
		return err
	}
	giveSupportStrategies(session) // motor: the support carriers' strategies (chapterstrikes.go)
	// motor: the visibility each fleet enters the fog with (chapterfog.go)
	if err := game.setStartVisibility(ctx, client.CommanderID, session); err != nil {
		return err
	}
	// motor: the operation item's buffs (chapteroperation.go)
	session.info.OperationBuff, err = sortieOperationBuffs(ctx, game.DB.Queries, client.CommanderID, session.template, req.GetOperationItem())
	if refused(err) {
		return refuseSortie(client, req, "operation item refused (not a ticket, not on this stage, daily bonus left)", err)
	}
	if err != nil {
		return err
	}
	// motor: the sortie's oil plus the support submarines', x the operation item's rate, and the item (chapterfleets.go, chapteroperation.go)
	err = game.tx(ctx, client, func(tx *Tx) error {
		if len(fleets.submarine) > 0 { // motor: manualsteps.go, the Manual's "sortie a Sub Fleet"
			tx.event(manualEvent(taskSubManualSubSortie, 0, 1))
		}
		if err := tx.SpendResource(ResourceOil, sortieOil(session, fleets)); err != nil { // motor: sortieOil (chapteroperation.go)
			return err
		}
		if item := req.GetOperationItem(); item != 0 { // motor: the operation item (chapteroperation.go)
			if err := tx.SpendItem(item, 1); err != nil {
				return err
			}
		}
		// War Archives stages take tickets (remaster.go)
		if err := tx.spendRemasterTickets(template.id, 1); err != nil {
			return err
		}
		if chance := urgentEnterChance(template.id); chance > 0 { // motor: entering a map may offer an urgent commission (urgentcommissions.go)
			commander, err := tx.GetCommander(tx.ctx, tx.commanderID)
			if err != nil {
				return err
			}
			if err := tx.offerUrgentCommissions([]uint32{chance}, commander.Level, time.Now()); err != nil {
				return err
			}
		}
		if elite != nil {
			if err := saveEliteFleet(ctx, tx.Queries, client.CommanderID, elite); err != nil {
				return err
			}
		}
		return session.save(ctx, tx.Queries, client.CommanderID)
	})
	if refused(err) {
		return refuseSortie(client, req, "oil, War Archives tickets or the operation item", errRefused) // motor: sortierefusal.go
	}
	if err != nil {
		return err
	}
	return client.Send(&protobuf.SC_13102{Result: result(nil), CurrentChapter: session.info})
}

// opReply is the SC_13104 every op gets: the capture always sets
// auto_battle_time_update (0, no auto battle).
func opReply(err error) *protobuf.SC_13104 {
	return &protobuf.SC_13104{Result: result(err), AutoBattleTimeUpdate: proto.Uint32(0)}
}

// handleChapterOp runs a map action (ChapterOpCommand, CS_13103). act is a
// ChapterConst.Op*, group_id the fleet. A non-zero result makes the client
// show levelScene_operation and resync with OpRequest.
func (game *Game) handleChapterOp(client *connection.Client, req *protobuf.CS_13103) error {
	ctx := context.Background()
	session, err := loadChapter(ctx, game.DB.Queries, client.CommanderID)
	if err != nil {
		return err
	}
	if session == nil {
		return client.Send(opReply(errRefused))
	}
	reply := opReply(nil)
	switch req.GetAct() {
	case opRetreat:
		return game.retreat(ctx, client, session, req.GetGroupId(), req.GetActArg_1() == 1)
	case opMove:
		// motor: the encounters' odds, as the client's getAmbushRate (chapterrecon.go)
		odds, err := game.readEncounterOdds(ctx, client.CommanderID, session, req.GetGroupId())
		if err != nil {
			return err
		}
		reply = session.move(req.GetGroupId(), req.GetActArg_1(), req.GetActArg_2(), odds)
		if group := session.group(req.GetGroupId()); reply.GetResult() == 0 && group != nil {
			session.endMove(group)              // motor: the events of the cell it stands on (chapterevents.go)
			session.meetLandBases(group, reply) // motor: the coastal guns and the dockyards (chapterguns.go)
		}
		session.chaseFleets(reply)   // motor: the Siren fleets that chase (chapterchampionmove.go)
		session.moveTransport(reply) // motor: the Grand Capture's transport (chaptercapture.go)
		if reply.GetResult() == 0 {
			session.springAfterMove() // motor: the events the moves bring (chapterevents.go)
			reply.AiActList = append(reply.AiActList, session.newActs...)
			reply.FleetActList = append(reply.FleetActList, session.hurtInHazard()...) // motor: chapterhazard.go
			reply.CellFlagList = session.takeNewWeather()                              // motor: (chapterweather.go, chaptermissiles.go)
		}
		// motor: the cats' preemptive strike on a non-boss enemy (fleetcatskills.go)
		if group := session.group(req.GetGroupId()); reply.GetResult() == 0 && group != nil {
			cats, err := readFleetCats(ctx, game.DB.Queries, client.CommanderID, group, false)
			if err != nil {
				return err
			}
			session.catPreemptiveStrike(cats, reply, catRandom)
		}
		// motor: the submarine's own turn in Attack Mode, submarine_act_list (chaptersubai.go)
		if err := game.submarineTurn(ctx, client.CommanderID, session, reply); err != nil {
			return err
		}
	case opAmbush:
		var fleet fleetEvasion
		if group := session.group(req.GetGroupId()); group != nil && req.GetActArg_1() == 1 {
			if fleet, err = groupEvasion(ctx, game.DB.Queries, client.CommanderID, group); err != nil {
				return err
			}
		}
		reply = session.answerAmbush(req.GetGroupId(), req.GetActArg_1(), fleet)
	case opEnemyRound:
		session.info.Round = proto.Uint32(session.info.GetRound() + 1)
	case opSubState:
		session.info.IsSubmarineAutoAttack = proto.Uint32(req.GetActArg_1())
	case opRequest:
		reply = session.resync(req.GetGroupId())
	// motor: the map's operations and stars, the sortie's refusal reason (chapterops.go, chapterstars.go, sortierefusal.go)
	case opRepair: // motor: chapterops.go
		if reply, err = game.chapterRepair(ctx, client, session, req.GetGroupId(), req.GetActArg_1()); err != nil {
			return err
		}
	case opStrategy: // motor: chapterops.go, chapterstrategies.go
		if reply, err = game.useStrategy(ctx, client, session, req); err != nil {
			return err
		}
	case opBox: // motor: chaptercells.go
		if reply, err = game.openBox(ctx, client, session, req.GetGroupId()); err != nil {
			return err
		}
	case opSupply: // motor: chaptercells.go
		if reply, err = game.takeSupply(ctx, client, session, req.GetGroupId()); err != nil {
			return err
		}
	case opSubTeleport: // motor: chaptersub.go
		if reply, err = game.subTeleport(ctx, client, session, req); err != nil {
			return err
		}
	case opSubStrike: // motor: chaptersub.go
		reply = session.subStrike(req.GetActArg_1())
	case opBarrier: // motor: chaptercapture.go
		reply = session.layMine(req.GetGroupId(), req.GetActArg_1(), req.GetActArg_2())
	case opStory: // motor: chapterevents.go
		reply = session.readStory(req.GetGroupId())
	case opPreClear: // motor: chapterevents.go
		reply = session.clearDecoy(req.GetGroupId())
	}
	if reply.GetResult() == 0 {
		// motor: what the events changed (chapterevents.go)
		reply.MapUpdate = append(reply.MapUpdate, session.takeNewCells()...)
		reply.AddFlagList, reply.DelFlagList = session.statusNews()
		if err := session.save(ctx, game.DB.Queries, client.CommanderID); err != nil {
			return err
		}
	}
	nameStrategies(reply) // motor: the client takes a field that isn't there as nothing (chapterchampionmove.go)
	return client.Send(reply)
}

// retreat ends the sortie (OpRetreat, group 0) or pulls one fleet out. Ending
// a won chapter (ChapterLevelData:UpdateProgressOnRetreat) adds progress_boss
// to its progress, counts a clear (also towards the War Archives awards,
// addRemasterPasses), and a pass when it was already cleared.
// A win the client ends on uninterrupted Auto-Repeat (act_arg_1 1) sets the
// stage's Operational Handover record (recordChapterAuto), sent back as
// auto_battle_time_update.
func (game *Game) retreat(ctx context.Context, client *connection.Client, session *chapterSession, groupID uint32, autoRepeat bool) error {
	// motor: one fleet, of either kind, never ends the sortie: the client takes a sunk one
	// out by its id, the submarines' too [client: LevelStageView:CheckFleetChange], and goes
	// on with what is left on the map
	if groupID != 0 {
		out := func(group *protobuf.GROUPINCHAPTER_P13) bool { return group.GetId() == groupID }
		session.info.MainGroupList = slices.DeleteFunc(session.info.MainGroupList, out)
		session.info.SubmarineGroupList = slices.DeleteFunc(session.info.SubmarineGroupList, out)
		if err := session.save(ctx, game.DB.Queries, client.CommanderID); err != nil {
			return err
		}
		return client.Send(opReply(nil))
	}
	reply := opReply(nil)
	starsUp := false // motor: stars the client did not count (chapterstars.go)
	err := game.tx(ctx, client, func(tx *Tx) error {
		queries := tx.Queries
		if session.won() {
			if autoRepeat {
				seconds, err := recordChapterAuto(tx, session, time.Now())
				if err != nil {
					return err
				}
				reply.AutoBattleTimeUpdate = proto.Uint32(seconds)
			}
			progress, err := chapterProgress(ctx, queries, client.CommanderID, session.template.id)
			if err != nil {
				return err
			}
			if progress.Progress >= 100 {
				progress.PassCount++
			}
			if progress.Progress < 100 && progress.Progress+session.template.progressBoss >= 100 {
				tx.event(TaskEvent{SubType: TaskSubClearStage, Target: session.template.id, Count: 1})
				// motor: a first clear that opens a commission team tells the client (commissionteams.go)
				if err := tx.pushCommissionTeams(session.template.id); err != nil {
					return err
				}
			}
			// motor: "Sortie and clear N non-event Hard Mode stages"
			// (teccatchup.go)
			tx.event(hardStageClears(session.template)...)
			progress.Progress = min(progress.Progress+session.template.progressBoss, 100)
			// motor: the map's operations and stars, the sortie's refusal reason (chapterops.go, chapterstars.go, sortierefusal.go)
			// motor: the stars of type 3 to 6 the sortie met (chapterstars.go)
			stars := [3]uint32{progress.KillBossCount, progress.KillEnemyCount, progress.TakeBoxCount} // motor: what they count before
			raised, err := recordChapterStars(ctx, queries, client.CommanderID, session, &progress)
			if err != nil {
				return err
			}
			starsUp = raised
			if stars != [3]uint32{progress.KillBossCount, progress.KillEnemyCount, progress.TakeBoxCount} {
				tx.questStateChanged() // motor: the missions that count stars (questmore.go)
			}
			if prize := session.harbourPrize(); len(prize) > 0 { // motor: what is left of the harbour (chapterharbour.go)
				if err := tx.grantDrops(prize); err != nil {
					return err
				}
				reply.DropList = prize
			}
			if prize := session.capturePrize(time.Now()); len(prize) > 0 { // motor: the Grand Capture (chaptercapture.go)
				if err := tx.grantDrops(prize); err != nil {
					return err
				}
				reply.DropList = append(reply.DropList, prize...)
			}
			progress.DefeatCount++
			if session.countsToday(time.Now()) { // motor: a Hard map's quota is of the day the sortie began (dailyquotas.go)
				progress.TodayDefeatCount++
			} // motor: idem
			if err := queries.SaveChapterProgress(ctx, db.SaveChapterProgressParams(progress)); err != nil {
				return err
			}
			// War Archives clear awards (remaster.go)
			if err := tx.addRemasterPasses(session.template.id, 1); err != nil {
				return err
			}
		}
		return queries.DeleteChapterState(ctx, client.CommanderID)
	})
	if err != nil {
		return err
	}
	if err := game.tellHardQuota(ctx, client, session, time.Now()); err != nil { // motor: the Hard maps' quota (dailyquotas.go)
		return err // motor: idem
	} // motor: idem
	// motor: the stars the client didn't count itself, shown now
	// (chapterstars.go)
	if starsUp {
		if err := pushChapterStars(ctx, game.DB.Queries, client, session.template.id); err != nil {
			return err
		}
	}
	return client.Send(reply)
}

// move walks a fleet to (row, column) (OpMove). The path goes around enemies
// (it may end on one, the client then starts the battle) and stops early when
// an ambush springs; the client animates move_path and merges map_update.
// motor: the encounters with the client's rate, an ambush or the airstrike box, step_count back to 0 on one (chapterrecon.go)
func (session *chapterSession) move(groupID, row, column uint32, odds encounterOdds) *protobuf.SC_13104 {
	group := session.group(groupID)
	if group == nil {
		return opReply(errRefused)
	}
	path := session.findPath(group.GetPos().GetRow(), group.GetPos().GetColumn(), row, column)
	if path == nil {
		return opReply(errRefused)
	}
	reply := opReply(nil)
	sprang := false // motor: (chapterrecon.go)
	for i, step := range path {
		reply.MovePath = append(reply.MovePath, cellPos(step[0], step[1]))
		// motor: (chapterrecon.go, no encounters in Clearing Mode: readEncounterOdds)
		if cell := session.springEncounter(odds, group.GetStepCount()+uint32(i), step[0], step[1]); cell != nil {
			reply.MapUpdate = append(reply.MapUpdate, proto.CloneOf(cell))
			sprang = true // motor: (chapterrecon.go)
			break
		}
		if cell := session.springMarked(step[0], step[1]); cell != nil { // motor: an alarm, the lava, a night ambush (chaptermarked.go)
			sprang = cell.GetItemType() == attachAmbush                    // motor: NeedClearStep: not after an alarm or the lava
			reply.MapUpdate = append(reply.MapUpdate, proto.CloneOf(cell)) // motor: idem
			break                                                          // motor: idem
		} // motor: idem
	}
	last := reply.MovePath[len(reply.MovePath)-1]
	steps := uint32(len(reply.MovePath))
	group.Pos = cellPos(last.GetRow(), last.GetColumn())
	group.StepCount = proto.Uint32(group.GetStepCount() + steps)
	if sprang { // motor: NeedClearStep (chapterrecon.go)
		group.StepCount = proto.Uint32(0)
	}
	session.info.MoveStepCount = proto.Uint32(session.info.GetMoveStepCount() + steps)
	session.info.Round = proto.Uint32(session.info.GetRound() + 1)
	if session.fillSupportGauges() { // motor: the Kaiju gauge fills with the moves (chapterssss.go)
		reply.BuffList = session.info.GetBuffList()
	}
	return reply
}

// findPath is a shortest walk over walkable cells, without the start cell.
// Cells holding an enemy can only be the destination.
// motor: a fleet doesn't leave a cell through a side its walls close; the
// enemies and the submarines do [client: ChapterLevelData:findPath,
// OrientedPathFinding.IsDirectionForbidden]
func (session *chapterSession) findPath(fromRow, fromColumn, toRow, toColumn uint32) [][2]uint32 {
	walkable := map[[2]uint32]bool{}
	closed := map[[2]uint32]uint8{} // motor: the walls
	for _, grid := range session.template.grids {
		closed[[2]uint32{grid.row, grid.column}] = grid.closed                                                // motor: idem
		walkable[[2]uint32{grid.row, grid.column}] = grid.walkable && !session.blocked(grid.row, grid.column) // motor: an obstacle in the way (chapterevents.go)
	}
	start, goal := [2]uint32{fromRow, fromColumn}, [2]uint32{toRow, toColumn}
	if !walkable[goal] || start == goal {
		return nil
	}
	shelled := session.underGuns() // motor: a path ends where a coastal gun reaches (chapterguns.go)
	previous := map[[2]uint32][2]uint32{start: start}
	queue := [][2]uint32{start}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		if current == goal {
			var path [][2]uint32
			for step := goal; step != start; step = previous[step] {
				path = append([][2]uint32{step}, path...)
			}
			return path
		}
		if current != start && (session.enemyAt(current[0], current[1]) != nil || session.unread(current[0], current[1]) || shelled[current]) { // motor: a Siren fleet too, and a story to read (chapterchampions.go, chapterevents.go)
			continue
		}
		for i, delta := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} { // motor: each with its side
			next := [2]uint32{uint32(int(current[0]) + delta[0]), uint32(int(current[1]) + delta[1])}
			if _, seen := previous[next]; seen || !walkable[next] || closed[current]&[4]uint8{wallUp, wallDown, wallLeft, wallRight}[i] != 0 { // motor: a wall in the way
				continue
			}
			previous[next] = current
			queue = append(queue, next)
		}
	}
	return nil
}

// motor: springAmbush (5% plus ambush_ratio_extra, no recon) gave way to springEncounter (chapterrecon.go)

// scriptedAmbush is whether a cell has its own ambush_ratio_extra row.
func (session *chapterSession) scriptedAmbush(row, column uint32) bool {
	for _, extra := range session.template.ambushRatios {
		if !extra.anyCell && extra.row == row && extra.column == column {
			return true
		}
	}
	return false
}

// fleetEvasion is what Chapter:getAmbushDodge reads of a fleet
// (model/vo/chaptercell/chapterfleet.lua).
type fleetEvasion struct {
	dodgeSums   float64 // getDodgeSums
	equipRateUp float64 // getEquipDodgeRateUp
}

// groupEvasion is a chapter fleet's fleetEvasion: getDodgeSums is the sum of
// the evasion of its ships still standing (hp_rant > 0, getShips(false)),
// with what the fleet's cats add (getProperties(getCommanders())), to the
// power 2/3, getEquipDodgeRateUp the best equip_parameters.avoid_extra
// among the active equipment of all its ships.
func groupEvasion(ctx context.Context, queries *db.Queries, commanderID uint32, group *protobuf.GROUPINCHAPTER_P13) (fleetEvasion, error) {
	var ids []uint32
	for _, ship := range group.GetShipList() {
		ids = append(ids, ship.GetId())
	}
	ships, err := shipsByID(ctx, queries, commanderID, ids)
	if err != nil {
		return fleetEvasion{}, err
	}
	cats, err := groupMeowfficers(ctx, queries, commanderID, group)
	if err != nil {
		return fleetEvasion{}, err
	}
	tech, err := fleetTechAdditions(ctx, queries, commanderID) // motor: getProperties' Fleet Technology bonus (chapterrecon.go)
	if err != nil {
		return fleetEvasion{}, err
	}
	sum, avoidExtra := 0.0, 0.0
	for _, member := range group.GetShipList() {
		ship, ok := ships[member.GetId()]
		if !ok {
			continue
		}
		rows, err := queries.ListShipEquipments(ctx, ship.ID)
		if err != nil {
			return fleetEvasion{}, err
		}
		slots := make([]uint32, shipEquipSlots)
		for _, row := range rows {
			if row.Pos >= 1 && row.Pos <= shipEquipSlots {
				slots[row.Pos-1] = row.EquipID
			}
		}
		for _, equip := range activeEquipments(slots) {
			avoidExtra = max(avoidExtra, equipEvasions[equip].avoidExtra)
		}
		if member.GetHpRant() > 0 {
			retrofits, err := queries.ListShipTransforms(ctx, ship.ID)
			if err != nil {
				return fleetEvasion{}, err
			}
			meta, err := metaAttrAdditions(ctx, queries, ship) // motor: a META ship's repair milestones add evasion (chapterrecon.go)
			if err != nil {
				return fleetEvasion{}, err
			}
			s := reconShip{ship: ship, retrofits: retrofits, slots: slots, meta: meta} // motor: idem
			if err := s.develop(ctx, queries); err != nil {                            // motor: a research ship's development (shippower.go)
				return fleetEvasion{}, err // motor: idem
			} // motor: idem
			sum += shipReconProperty(s, cats, tech, reconDodge) // motor: getProperties, the Fleet Technology bonus too (chapterrecon.go)
		}
	}
	return fleetEvasion{dodgeSums: math.Pow(sum, 2.0/3), equipRateUp: avoidExtra / 10000}, nil
}

// ambushDodge is Chapter:getAmbushDodge (model/vo/chapterleveldata.lua), the
// chance the ambush window shows: dodgeSums / (dodgeSums + avoid_ratio),
// plus the equipment's evasion bonus unless the cell has its own non-zero
// ambush_ratio_extra row, within [0, 1].
func (session *chapterSession) ambushDodge(row, column uint32, fleet fleetEvasion) float64 {
	rate := 0.0
	if total := fleet.dodgeSums + float64(session.template.avoidRatio); total > 0 {
		rate = fleet.dodgeSums / total
	}
	cellRatio := 0
	for _, extra := range session.template.ambushRatios {
		if !extra.anyCell && extra.row == row && extra.column == column {
			cellRatio = extra.ratio
			break
		}
	}
	if cellRatio == 0 {
		rate += fleet.equipRateUp
	}
	return min(max(rate, 0), 1)
}

// answerAmbush is OpAmbush: arg 1 tries to evade, 0 fights. An evaded ambush
// is cleared (map_update with item_type 0, the client shows
// chapter_tip_aovid_succeed), otherwise it turns into an active enemy the
// client battles. Evading succeeds with the chance ambushDodge gives, except
// on the scripted tutorial ambush (1-1's cell with its own
// ambush_ratio_extra row), always evaded as in the capture: the new guide
// (SG002) taps dodge_button there (new.NS024), then says the ambush was shaken
// off (new.NS024_1) and points at the next enemy's cell (new.NS025), so it
// expects the evasion to succeed.
func (session *chapterSession) answerAmbush(groupID, evade uint32, fleet fleetEvasion) *protobuf.SC_13104 {
	group := session.group(groupID)
	if group == nil {
		return opReply(errRefused)
	}
	row, column := group.GetPos().GetRow(), group.GetPos().GetColumn()
	cell := session.cell(row, column)
	if cell == nil || cell.GetItemType() != attachAmbush || cell.GetItemFlag() != cellFlagAmbush {
		return opReply(errRefused)
	}
	if evade == 1 && (session.scriptedAmbush(row, column) || rand.Float64() < session.ambushDodge(row, column, fleet)) {
		setCell(cell, attachNone, 0, 0)
	} else {
		cell.ItemFlag = proto.Uint32(cellFlagActive)
	}
	reply := opReply(nil)
	reply.MapUpdate = []*protobuf.CHAPTERCELLINFO_P13{proto.CloneOf(cell)}
	return reply
}

// resync is OpRequest, sent after a failed op: the fleet's position and the
// whole map again.
func (session *chapterSession) resync(groupID uint32) *protobuf.SC_13104 {
	reply := opReply(nil)
	if group := session.group(groupID); group != nil {
		reply.MovePath = []*protobuf.CHAPTERCELLPOS_P13{cellPos(group.GetPos().GetRow(), group.GetPos().GetColumn())}
		reply.ShipUpdate = group.ShipList
	}
	reply.MapUpdate = session.info.CellList
	reply.CellFlagList = session.info.CellFlagList
	return reply
}

// handleChapterBattleResult answers CS_13106 (ChapterBattleResultRequestCommand),
// sent after every chapter battle: SC_13105.map_update carries the cells the
// map gains (ChapterProxy:OnBattleFinished merges them), the wave a won
// battle brings (chapterwaves.go) and the boss once bossRefresh enemies are
// down. The defeated cell itself isn't sent: the client disables it
// (ChapterLevelData:writeBack), and the capture's 1-1 reply only has the boss.
func (game *Game) handleChapterBattleResult(client *connection.Client, req *protobuf.CS_13106) error {
	ctx := context.Background()
	session, err := loadChapter(ctx, game.DB.Queries, client.CommanderID)
	if err != nil {
		return err
	}
	if session == nil {
		return client.Send(&protobuf.SC_13105{}) // motor: as below, without a sortie
	}
	reply, changed := session.settleBattles() // motor: the login settles it too (currentChapter)
	if changed {                              // motor: idem
		if err := session.save(ctx, game.DB.Queries, client.CommanderID); err != nil {
			return err
		}
	}
	return client.Send(reply)
}

// settleBattles brings to the map what the battles won so far bring, as
// SC_13105 tells it, and says whether there was anything. The client asks for
// it as it leaves a battle [client: mod/battle/command/gate/
// battlegatescenario.lua] and never again: a sortie whose connection dropped
// before that is settled as it is loaded at login (currentChapter).
// motor: from the waves on (chapterwaves.go).
func (session *chapterSession) settleBattles() (*protobuf.SC_13105, bool) {
	// motor: a transport takes everything else off the map (chaptercapture.go)
	if session.beginCapture() {
		return &protobuf.SC_13105{AiList: cloneCells(session.info.GetAiList())}, true
	}
	if session.transport() != nil {
		return &protobuf.SC_13105{}, false
	}
	reply := &protobuf.SC_13105{MapUpdate: session.advance()}   // motor: the wave, the boss and the events the battles won bring (chapterevents.go)
	reply.AddFlagList, reply.DelFlagList = session.statusNews() // motor: (chapterevents.go)
	reply.AiList = session.takeNewChampions()                   // motor: the wave's Siren fleets (chapterchampions.go)
	reply.CellFlagList = session.takeNewWeather()               // motor: the wave's weather (chapterweather.go)
	fever := session.startFever()                               // motor: the DOA maps' Fever Mode (chapterfever.go)
	fever = session.fillSupportGauges() || fever                // motor: the SSSS maps' Ally Support (chapterssss.go)
	if fever {                                                  // motor: (chapterfever.go)
		reply.BuffList = session.info.GetBuffList()
	}
	return reply, len(reply.MapUpdate) > 0 || len(reply.AiList) > 0 || len(reply.AddFlagList) > 0 || len(reply.DelFlagList) > 0 || len(reply.CellFlagList) > 0 || fever // motor: (chapterfever.go, chapterchampions.go, chapterevents.go)
}

// occupied is whether a fleet stands on (row, column).
func (session *chapterSession) occupied(row, column uint32) bool {
	for _, group := range session.info.MainGroupList {
		if group.GetPos().GetRow() == row && group.GetPos().GetColumn() == column {
			return true
		}
	}
	return false
}

// freeCells are the empty cells of a grid kind no fleet stands on, shuffled.
func (session *chapterSession) freeCells(kind uint32) []*protobuf.CHAPTERCELLINFO_P13 {
	var free []*protobuf.CHAPTERCELLINFO_P13
	for _, grid := range session.template.grids {
		if grid.kind != kind || session.occupied(grid.row, grid.column) || session.champion(grid.row, grid.column) != nil { // motor: nor an AI fleet (chapterchampions.go)
			continue
		}
		if cell := session.cell(grid.row, grid.column); cell != nil && cell.GetItemType() == attachNone {
			free = append(free, cell)
		}
	}
	rand.Shuffle(len(free), func(i, j int) { free[i], free[j] = free[j], free[i] })
	return free
}

// spawnWave puts on the map the waves due: wave 0 when the map is laid out,
// wave n after the n-th battle won against a fleet the map placed (motor:
// chapterwaves.go, the official rule; before, once no enemy of the previous
// wave was left standing). Wave n is enemy_refresh[n] enemies drawn from
// expedition_id_weight_list on the enemy cells plus elite_refresh[n] elites
// from elite_expedition_list on the elite cells, both AttachEnemy:
// Chapter:getWaveCount (chapterleveldata.lua) counts the AttachEnemy cells on
// enemy and elite grids against the running sum of these to tell which wave
// the map is on. 1-1 has one wave, 1-2 two of one enemy each (boss_refresh 2).
func (session *chapterSession) spawnWave() []*protobuf.CHAPTERCELLINFO_P13 {
	waves := session.template.waves()                   // motor: chaptergroups.go
	placed := session.wavesPlaced()                     // motor: chapterwaves.go
	due := min(int(session.mapFleetBattles())+1, waves) // motor: chapterwaves.go
	if placed >= waves {
		for _, grid := range session.template.grids {
			if grid.kind != gridEnemy && grid.kind != gridElite {
				continue
			}
			if cell := session.cell(grid.row, grid.column); cell != nil && cell.GetItemType() == attachEnemy && cell.GetItemFlag() != cellFlagDisabled {
				return nil // an enemy of the last wave still stands
			}
		}
		if len(session.template.groupWaves) > 0 && session.escortsLeft() { // motor: their cells aren't grids' enemy cells (chaptergroups.go)
			return nil
		}
		session.spawnChampions(waves, true) // motor: the Siren fleets left, a map without waves too (chapterchampions.go)
		if session.eventFleetsLeft() {      // motor: the stage's events still have fleets (chapterevents.go)
			return nil
		}
		return nil // motor: idem
	}
	var cells []*protobuf.CHAPTERCELLINFO_P13
	for wave := placed; wave < due; wave++ { // motor: every wave due by now (chapterwaves.go)
		session.changeWeather(wave) // motor: the wave's weather (chapterweather.go)
		cells = append(cells, session.placeWave(wave)...)
	}
	session.setMarker(markWaves, uint32(max(placed, due))) // motor: chapterwaves.go
	return cells
}

// placeWave puts wave on the map, as far as its free cells go.
func (session *chapterSession) placeWave(wave int) []*protobuf.CHAPTERCELLINFO_P13 {
	if len(session.template.groupWaves) > 0 { // motor: the stages whose enemies come by groups of cells (chaptergroups.go)
		return session.placeGroupWave(wave)
	}
	var cells []*protobuf.CHAPTERCELLINFO_P13
	for i, cell := range session.freeCells(gridEnemy) {
		if i >= session.template.escortsOf(wave) { // motor: a wave past enemy_refresh (chaptergroups.go)
			break
		}
		expedition := uint32(0)
		if pick := weightedPick(rand.Uint32N, session.template.enemies, func(enemy weightedExpedition) uint32 { return enemy.weight }); pick >= 0 {
			expedition = session.template.enemies[pick].id
		}
		if cell := session.putFleet(cell, expedition); cell != nil { // motor: one that moves goes in ai_list (chapterchampionmove.go)
			cells = append(cells, cell)
		}
	}
	if wave < len(session.template.eliteRefresh) && len(session.template.elites) > 0 {
		for i, cell := range session.freeCells(gridElite) {
			if i >= session.template.eliteRefresh[wave] {
				break
			}
			if cell := session.putFleet(cell, session.template.elites[rand.IntN(len(session.template.elites))]); cell != nil { // motor: (chapterchampionmove.go)
				cells = append(cells, cell)
			}
		}
	}
	session.spawnChampions(wave, wave == session.template.waves()-1) // motor: the wave's Siren fleets, ai_refresh (chapterchampions.go)
	if wave > 0 {                                                    // motor: the wave's boxes, the first ones when the map is laid out (chaptercells.go)
		cells = append(cells, session.spawnBoxes(wave)...)
	}
	return cells
}

// spawnBoss puts the boss on a free boss cell once bossRefresh enemies are
// down (motor: the ambushes' not counted, bossProgress).
func (session *chapterSession) spawnBoss() *protobuf.CHAPTERCELLINFO_P13 {
	if len(session.template.stageBosses) > 0 { // motor: several, one after another (chapterbosses.go)
		return session.spawnStageBoss()
	}
	if len(session.template.bosses) == 0 || session.bossProgress() < session.template.bossRefresh { // motor: the fleets' visibility in the fog (chapterfog.go)
		return nil
	}
	for _, cell := range session.info.CellList {
		if cell.GetItemType() == attachBoss {
			return nil
		}
	}
	cell := session.bossComesOut() // motor: over a wreck, under a fleet, beside an enemy (chapterbosses.go)
	if cell == nil {
		return nil
	}
	setCell(cell, attachBoss, session.template.bosses[rand.IntN(len(session.template.bosses))], cellFlagActive) // motor: idem
	return cell                                                                                                 // motor: idem
}

func chapterProgress(ctx context.Context, queries *db.Queries, commanderID, chapterID uint32) (db.ChapterProgress, error) {
	progress, err := queries.GetChapterProgress(ctx, db.GetChapterProgressParams{CommanderID: commanderID, ChapterID: chapterID})
	if errors.Is(err, sql.ErrNoRows) {
		return db.ChapterProgress{CommanderID: commanderID, ChapterID: chapterID}, nil
	}
	return progress, err
}

// chapterList is SC_13001: the chapters played so far (Chapter.New reads
// CHAPTERINFO), the elite fleets by formation and the War Archives tickets
// (reactChapter, remaster.go); the login adds the Operational Handover
// (fillChapterAuto).
func chapterList(ctx context.Context, queries *db.Queries, commanderID uint32, ships []db.Ship) (*protobuf.SC_13001, error) {
	rows, err := queries.ListChapterProgress(ctx, commanderID)
	if err != nil {
		return nil, err
	}
	fleets, err := eliteFleets(ctx, queries, commanderID, ships)
	if err != nil {
		return nil, err
	}
	// War Archives tickets (remaster.go)
	react, err := reactChapter(ctx, queries, commanderID, time.Now())
	if err != nil {
		return nil, err
	}
	msg := &protobuf.SC_13001{
		ReactChapter: react,
		FleetList:    fleets,
	}
	for _, row := range rows {
		msg.ChapterList = append(msg.ChapterList, &protobuf.CHAPTERINFO{
			Id:               proto.Uint32(row.ChapterID),
			Progress:         proto.Uint32(row.Progress),
			KillBossCount:    proto.Uint32(row.KillBossCount),
			KillEnemyCount:   proto.Uint32(row.KillEnemyCount),
			TakeBoxCount:     proto.Uint32(row.TakeBoxCount),
			DefeatCount:      proto.Uint32(row.DefeatCount),
			TodayDefeatCount: proto.Uint32(row.TodayDefeatCount),
			PassCount:        proto.Uint32(row.PassCount),
		})
	}
	return msg, nil
}

// currentChapter is SC_13000: the sortie in progress, if any, so the client
// goes back into it.
// motor: and the day's map repairs (chapterops.go)
func currentChapter(ctx context.Context, queries *db.Queries, commanderID uint32) (*protobuf.SC_13000, error) {
	msg := &protobuf.SC_13000{}
	repairs, err := queries.ChapterRepairs(ctx, commanderID, startOfDay(time.Now()).Unix()) // motor: (chapterops.go)
	if err != nil {
		return nil, err
	}
	msg.DailyRepairCount = proto.Uint32(repairs) // motor: (chapterops.go)
	session, err := loadChapter(ctx, queries, commanderID)
	if err != nil {
		return nil, err
	}
	if session != nil {
		// motor: what the last battle brings, if the client never asked for it, and
		// what the sortie lacked, kept as the client is told it (chapterevents.go)
		if _, changed := session.settleBattles(); changed || session.mended {
			if err := session.save(ctx, queries, commanderID); err != nil {
				return nil, err
			}
		}
		oldEventBossForceLoopExt(session.template, session.info, time.Now()) // motor: an extension point (motor_ext.go)
		msg.CurrentChapter = session.info
	}
	return msg, nil
}
