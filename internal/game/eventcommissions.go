package game

// The event's commissions (activity type 76, COLLECTION_EVENT):
// r12's 50801, one "(Event)" commission a day.
//
// What the client fixes [cliente: controller/command/event/
// eventstartcommand.lua, eventfinishcommand.lua, eventgiveupcommand.lua;
// controller/command/activity/activitycollectioneventcommand.lua;
// model/vo/collectioneventactivity.lua; model/proxy/eventproxy.lua;
// collection_template]:
//   - an activity commission goes through CS_11202 (EventProxy:SendEventRequest)
//     instead of CS_13003/13005/13007: cmd 1 joins (arg1 the commission,
//     arg_list the ships), cmd 2 hands it in (number [exp, great success],
//     award_list), cmd 3 gives it up; the client checks the ships as for any
//     commission (CanJoinEvent), without the teams' cap;
//   - the page offers config_data[getDayIndex] (counted from data1) once
//     none is running and that one isn't done (data1_list), the running one
//     coming in ACTIVITYINFO.collection_list;
//   - a commission runs collect_time and gives its ships exp; its drops and
//     great success are a commission's (commissions_run.go).

import (
	"context"
	"database/sql"
	"errors"
	"math/rand/v2"
	"slices"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	activityTypeCollectionEvent = 76 // ACTIVITY_TYPE_COLLECTION_EVENT

	// the running commission (1 its id, 2 its finish time) and its ships,
	// kept as key-value lists (not sent as such)
	eventCommissionRun   = 0xB0FF4C01
	eventCommissionShips = 0xB0FF4C02
)

// taskSubEventCommission is task_data_template sub_type 82: the event's
// commissions of target_id done ("Complete 3 event commissions", targets
// 50001-50014)
const taskSubEventCommission = 82

var (
	errEventCommission      = refusal{"not today's commission, done, or one is running", resultFailed}
	errEventCommissionShips = refusal{"ships too few, too low, of another type, or busy", resultFailed}
	errEventCommissionTime  = refusal{"not the running commission, or not over yet", resultFailed}
)

// eventCommission is a page's running commission: id 0 none.
type eventCommission struct {
	id, finish uint32
	ships      []uint32
}

func eventCommissionOf(lists map[uint32][]*protobuf.KEYVALUE_P11) eventCommission {
	var run eventCommission
	for _, entry := range lists[eventCommissionRun] {
		switch entry.GetKey() {
		case 1:
			run.id = entry.GetValue()
		case 2:
			run.finish = entry.GetValue()
		}
	}
	ships := map[uint32]uint32{}
	for _, entry := range lists[eventCommissionShips] {
		ships[entry.GetKey()] = entry.GetValue()
	}
	for pos := uint32(1); ships[pos] != 0; pos++ {
		run.ships = append(run.ships, ships[pos])
	}
	if run.id == 0 {
		run.ships = nil
	}
	return run
}

// eventCommissionInfo is the page as the client reads it: data1 the
// activity's start (getDayIndex counts from it), the running commission.
func eventCommissionInfo(config activityConfig, info *protobuf.ACTIVITYINFO, lists map[uint32][]*protobuf.KEYVALUE_P11) {
	if info.GetData1() == 0 && !config.Time.Start.IsZero() {
		info.Data1 = proto.Uint32(uint32(config.Time.Start.Unix()))
	}
	if run := eventCommissionOf(lists); run.id != 0 {
		info.CollectionList = []*protobuf.COLLECTIONINFO{{
			Id: proto.Uint32(run.id), FinishTime: proto.Uint32(run.finish), OverTime: proto.Uint32(0), ShipIdList: run.ships,
		}}
	}
}

// saveEventCommission stores the running commission (id 0 none).
func (tx *Tx) saveEventCommission(config activityConfig, run eventCommission) error {
	set := func(list, key, value uint32) error {
		return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, list, key, value)
	}
	if err := set(eventCommissionRun, 1, run.id); err != nil {
		return err
	}
	if err := set(eventCommissionRun, 2, run.finish); err != nil {
		return err
	}
	for pos := range commissionMaxShips {
		ship := uint32(0)
		if pos < len(run.ships) {
			ship = run.ships[pos]
		}
		if err := set(eventCommissionShips, uint32(pos+1), ship); err != nil {
			return err
		}
	}
	return nil
}

// eventCommissionOperation is the page's CS_11202.
func (game *Game) eventCommissionOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	reply := &protobuf.SC_11203{Result: result(nil)}
	err := game.tx(ctx, client, func(tx *Tx) error {
		number, drops, err := tx.operateEventCommission(config, req.GetCmd(), req.GetArg1(), req.GetArgList(), time.Now())
		if err != nil {
			return err
		}
		reply.Number, reply.AwardList = number, drops
		return nil
	})
	if refused(err) {
		return game.refuseActivityOperation(client, req, config, true, err)
	}
	if err != nil {
		return err
	}
	return client.Send(reply)
}

// operateEventCommission runs a page command: the reply's number and drops.
func (tx *Tx) operateEventCommission(config activityConfig, cmd, id uint32, ships []uint32, now time.Time) ([]uint32, []*protobuf.DROPINFO, error) {
	lists, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
	if err != nil {
		return nil, nil, err
	}
	run := eventCommissionOf(lists[config.ID])
	stamp := uint32(now.Unix())
	switch cmd {
	case 1: // COLLETION_EVENT_OP_JOIN
		commissions := gamedata.IDs(config.ConfigData)
		day := activityDayIndex(config, now)
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return nil, nil, err
		}
		if run.id != 0 || day < 1 || day > len(commissions) || commissions[day-1] != id || slices.Contains(state.Data1List, id) {
			return nil, nil, errEventCommission
		}
		template, ok := commissionConfigs[id]
		if !ok {
			return nil, nil, errEventCommission
		}
		if err := tx.checkEventCommissionShips(template, ships); err != nil {
			return nil, nil, err
		}
		if err := tx.SpendResource(ResourceOil, template.Oil); err != nil {
			return nil, nil, err
		}
		run = eventCommission{id: id, finish: stamp + waitTime(timerCommission, template.CollectTime), ships: slices.Clone(ships)} // motor: a wait a build may shorten (timerExt, motor_ext.go), the short commission times
		return nil, nil, tx.saveEventCommission(config, run)
	case 2: // COLLETION_EVENT_OP_SUBMIT
		if run.id == 0 || run.id != id || run.finish > stamp {
			return nil, nil, errEventCommissionTime
		}
		template := commissionConfigs[id]
		great := rand.Uint32N(100) < commissionGreatSuccessPercent
		drops := commissionRewards[id].roll(great)
		drops = append(drops, commissionMerits(template.CollectTime, now)...) // the merits of a running type 11 activity (commissionmerits.go)
		if err := tx.grantDrops(drops); err != nil {
			return nil, nil, err
		}
		for _, shipID := range run.ships {
			ship, err := tx.GetShip(tx.ctx, db.GetShipParams{ID: shipID, CommanderID: tx.commanderID})
			if errors.Is(err, sql.ErrNoRows) {
				continue
			} else if err != nil {
				return nil, nil, err
			}
			if trainShip(&ship, template.Exp) {
				tx.techPointsChanged()
			}
			if err := tx.saveDormShip(ship); err != nil {
				return nil, nil, err
			}
		}
		tx.event(TaskEvent{SubType: TaskSubCommission, Count: 1})
		// motor: "Complete 3 event commissions" (sub_type 82, target the commissions)
		tx.event(TaskEvent{SubType: taskSubEventCommission, Target: id, Count: 1})
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return nil, nil, err
		}
		state.Data1List = append(slices.Clone(state.Data1List), id)
		if state.Data1 == 0 && !config.Time.Start.IsZero() {
			state.Data1 = uint32(config.Time.Start.Unix())
		}
		if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
			return nil, nil, err
		}
		if err := tx.saveEventCommission(config, eventCommission{}); err != nil {
			return nil, nil, err
		}
		isCri := uint32(0)
		if great {
			isCri = 1
		}
		return []uint32{template.Exp, isCri}, drops, nil
	case 3: // COLLETION_EVENT_OP_GIVE_UP
		if run.id == 0 || run.id != id || run.finish <= stamp {
			return nil, nil, errEventCommissionTime
		}
		return nil, nil, tx.saveEventCommission(config, eventCommission{})
	}
	return nil, nil, errActivityUnhandled
}

// checkEventCommissionShips is a commission's ship check (CanJoinEvent): at
// least ship_num of the commander's ships, at most the dock's 6, each once,
// of its ship_type, one at ship_lv, none on another commission.
func (tx *Tx) checkEventCommissionShips(template commissionConfig, ships []uint32) error {
	if uint32(len(ships)) < template.ShipNum || len(ships) > commissionMaxShips {
		return errEventCommissionShips
	}
	busy, err := tx.ListCommissionShips(tx.ctx, tx.commanderID)
	if err != nil {
		return err
	}
	leveled := false
	for i, id := range ships {
		if slices.Contains(ships[:i], id) || slices.ContainsFunc(busy, func(ship db.ListCommissionShipsRow) bool { return ship.ShipID == id }) {
			return errEventCommissionShips
		}
		ship, err := tx.GetShip(tx.ctx, db.GetShipParams{ID: id, CommanderID: tx.commanderID})
		if errors.Is(err, sql.ErrNoRows) {
			return errEventCommissionShips
		} else if err != nil {
			return err
		}
		template2, ok := ownableShip(ship.TemplateID)
		if !ok || !slices.Contains(template.ShipType, template2.Type) {
			return errEventCommissionShips
		}
		leveled = leveled || ship.Level >= template.ShipLv
	}
	if !leveled {
		return errEventCommissionShips
	}
	return nil
}
