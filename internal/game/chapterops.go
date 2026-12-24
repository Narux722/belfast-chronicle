package game

// Map operations upstream answered with result 0 and did nothing
// for: the client then applied its own side and the two
// drifted apart.
//   - OpRepair (6), the repair window of one ship (chapterRepair).
//   - OpStrategy (5) with a consumable strategy (ChapterOpRoutine:doStrategy,
//     chapterstrategies.go): the fleet must have it (getStrategies), it is
//     consumed as consumeOneStrategy does, and StrategyRepair (4) heals
//     (emergencyRepair), StrategyExchange (9) swaps the positions of the
//     fleet and act_arg_2's, as the client does; the missile and the support
//     fleet's airstrike and Isolation strike (chapterstrikes.go). Formation
//     changes (StgTypeForm) stay client-side, as before.

import (
	"context"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	opStrategy = 5 // ChapterConst.OpStrategy
	opRepair   = 6 // ChapterConst.OpRepair

	strategyRepair   = 4 // ChapterConst.StrategyRepair
	strategyExchange = 9 // ChapterConst.StrategyExchange
)

// ChapterConst.GetRepairParams(): free repairs a day, paid ones after them,
// gems each
const (
	repairsFree = 1
	repairsPaid = 3
	repairGems  = 100
)

// chapterRepair is OpRepair (6), sent from the repair window of a ship below
// HpGreen (levelstageview.lua repairmask, levelscene.lua
// displayRepairWindow: id the fleet, act_arg_1 the ship). The ship goes back
// to full HP, a sunk one too ("Once a day, one severely damaged or even sunk
// ship may be restored to full HP for free", wiki EN Combat § Fleet List).
// GetRepairParams gives 1 free repair a day and 3 more at 100 gems, which the
// client takes itself past the free one (doRepair, Player:consume: the free
// gems first) and the server too. The day's repairs go to
// SC_13000.daily_repair_count (ChapterProxy.repairTimes, back to 0 at the day
// change, DayCall resetRepairTimes) [client: model/const/chapterconst.lua,
// controller/command/stage/chapteroproutine.lua, model/proxy/
// chapterproxy.lua]. (before, the whole fleet was healed for
// nothing and the day's count was never kept.)
func (game *Game) chapterRepair(ctx context.Context, client *connection.Client, session *chapterSession, groupID, shipID uint32) (*protobuf.SC_13104, error) {
	group := session.group(groupID)
	if group == nil {
		return opReply(errRefused), nil
	}
	var target *protobuf.SHIPINCHAPTER_P13
	for _, ship := range group.ShipList {
		if ship.GetId() == shipID {
			target = ship
		}
	}
	if target == nil || target.GetHpRant() >= fullHP {
		return opReply(errRefused), nil
	}
	day := startOfDay(time.Now()).Unix()
	err := game.tx(ctx, client, func(tx *Tx) error {
		done, err := tx.Queries.ChapterRepairs(ctx, client.CommanderID, day)
		if err != nil {
			return err
		}
		if done >= repairsFree+repairsPaid {
			return errRefused
		}
		if done >= repairsFree {
			if err := tx.SpendShopResource(ResourceGem, repairGems); err != nil {
				return err
			}
		}
		return tx.Queries.SetChapterRepairs(ctx, client.CommanderID, day, done+1)
	})
	if refused(err) {
		return opReply(err), nil
	}
	if err != nil {
		return nil, err
	}
	target.HpRant = proto.Uint32(fullHP)
	reply := opReply(nil)
	reply.ShipUpdate = []*protobuf.SHIPINCHAPTER_P13{{Id: target.Id, HpRant: target.HpRant}}
	return reply, nil
}

// useStrategy is OpStrategy (5) with act_arg_1 the strategy (doStrategy): a
// StgTypeConsume one is the fleet's (id), a StgTypeBindSupportConsume one
// the support fleet's (getChapterSupportFleet), the attack ones in
// chapterstrikes.go. A formation (StgTypeForm) and a special formation
// (StgTypeSpecialForm, 11, clients from 9.4.85 on: one a fleet picks while a
// ship of its arg groups is afloat, ChapterFleet:canActivateSpecialForm) live
// in the client's preferences and only need the 0.
func (game *Game) useStrategy(ctx context.Context, client *connection.Client, session *chapterSession, req *protobuf.CS_13103) (*protobuf.SC_13104, error) {
	strategy := req.GetActArg_1()
	var group *protobuf.GROUPINCHAPTER_P13
	switch strategyTemplates()[strategy].Type {
	case stgTypeConsume:
		group = session.group(req.GetGroupId())
	case stgTypeBindSupportConsume:
		group = session.supportGroupByID(req.GetGroupId())
	default:
		return opReply(nil), nil
	}
	if group == nil {
		return opReply(errRefused), nil
	}
	ships, err := groupShips(ctx, game.DB.Queries, client.CommanderID, group)
	if err != nil {
		return nil, err
	}
	own := ownStrategies(group, session.squadShips().with(ships)) // motor: the lent ships' too (npcsquads.go)
	if strategy != strategyCatOnly && strategyCount(group, own, strategy) == 0 {
		return opReply(errRefused), nil
	}
	reply := opReply(nil)
	switch strategy {
	case strategyRepair:
		reply = session.emergencyRepair(group)
	case strategyExchange:
		other := session.group(req.GetActArg_2())
		if other == nil || other == group {
			return opReply(errRefused), nil
		}
		group.Pos, other.Pos = other.Pos, group.Pos
	case strategyMissile:
		reply = session.missileStrike(req.GetActArg_2(), req.GetActArg_3())
	case strategyAirSupport:
		reply = session.airSupport(req.GetActArg_2(), req.GetActArg_3())
	case strategyExpel:
		reply = session.expel([2]uint32{req.GetActArg_2(), req.GetActArg_3()}, [2]uint32{req.GetActArg_4(), req.GetActArg_5()})
	}
	if reply.GetResult() == 0 {
		consumeStrategy(group, own, strategy)
	}
	return reply, nil
}
