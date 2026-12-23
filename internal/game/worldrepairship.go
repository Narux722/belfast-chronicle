package game

// motor: the repair ship's emergency repairs. A zone secured with a repair ship
// (type 12) in any of the fleets gives every ship of all of them 10 % of its HP
// back (JP wiki: 出撃艦隊内のいずれかに工作艦が1隻でも存在する場合、通常海域クリア時に全ての艦隊の耐久値が10%回復する; a
// CN guide says the same, the four fleets).
//
// The client has it whole in its events: 200 asks for a ship of that type
// (effect 210, {"type", 12}) and brings 201, which heals 1,000 of 10,000 and
// says "the repair ship has completed emergency repairs". The server is the one
// to put 200 on the map.

import (
	"slices"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/logger"
)

const (
	worldEventZoneSecured = 200
	worldEventRepairShip  = 201
)

// repairShipCheck puts event 200 with the acting fleet, whose effects run by
// themselves, the client asking for them.
func (op *worldOp) repairShipCheck() {
	if op.fleet == nil || op.fleet.Submarine {
		return
	}
	cell := fleetCell(op.fleet)
	op.m.addAttachment(newWorldEvent(worldEventZoneSecured, cell[0], cell[1]))
	op.mark(cell)
}

// deployedType tells whether a ship of the type is in any of the fleets.
func (op *worldOp) deployedType(shipType uint32) bool {
	var ids []uint32
	for _, fleet := range op.normalFleets() {
		for _, ship := range fleet.Ships {
			ids = append(ids, ship.ID)
		}
	}
	ships, err := op.tx.ListShipsByID(op.tx.ctx, db.ListShipsByIDParams{CommanderID: op.tx.commanderID, Ids: ids})
	if err != nil {
		logger.WithFields("World", logger.FieldValue("commander", op.tx.commanderID), logger.FieldValue("error", err)).Warn("the deployed ships' types not read")
		return false
	}
	return slices.ContainsFunc(ships, func(ship db.Ship) bool { return shipTemplateOf(ship.TemplateID).Type == shipType })
}

// healedFleets are the fleets an event's HP effect (30) is for: all of them by
// the repair ship, the acting one otherwise.
func (op *worldOp) healedFleets(ev *worldAttachment) []*worldFleet {
	if ev.ID == worldEventRepairShip {
		return op.normalFleets()
	}
	if op.fleet == nil {
		return nil
	}
	return []*worldFleet{op.fleet}
}

// normalFleets are the fleets on the map's cells, all but the submarines'.
func (op *worldOp) normalFleets() []*worldFleet {
	return slices.DeleteFunc(slices.Clone(op.state.Fleets), func(fleet *worldFleet) bool { return fleet.Submarine })
}
