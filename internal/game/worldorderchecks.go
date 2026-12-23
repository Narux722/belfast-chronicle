package game

// Checks the client makes before sending an order or a repair, which the
// engine accepted without them (SVOrderPanel, WorldPortLayer):
//   - Regroup and Rest (OpReqMaintenance) waits world_instruction_maintenance
//     [2] seconds (8 h) after the last one and needs SystemOrderMaintenance
//     (13) open; the wiki: "costs 50 Action Points and has a cooldown of 8
//     hours";
//   - Recon (OpReqVision) isn't sent again while the map is already
//     scouted (visionFlag);
//   - the submarine order isn't sent while the support is on with ammo
//     left;
//   - the dock (CS_33407) is only shown in a port of the player's own camp.

// worldSystemOrderMaintenance is WorldConst.SystemOrderMaintenance.
const worldSystemOrderMaintenance = 13

// maintenanceReady tells whether Regroup and Rest can be ordered now.
func (op *worldOp) maintenanceReady() bool {
	if !worldSystemOpen(worldSystemOrderMaintenance, op.state.Count.Progress) {
		return false
	}
	last := op.state.lastCD(worldReqMaintenance)
	if len(worldOpSettings.maintenanceCost) < 2 || last == 0 {
		return true
	}
	return op.now.Unix()-last >= int64(worldOpSettings.maintenanceCost[1])
}

// worldDropRestSupplies is the drop of event 310, and worldRestSupplies what it
// gives: three Energy Storage Devices and a Full Complete Repair Pack (JP wiki,
// エネルギー貯蔵装置×3、強化修理箱(全艦)×1).
const worldDropRestSupplies = 1000200

var worldRestSupplies = []worldLoot{
	{dropTypeWorldItem, 110, 3, 3, 0},
	{dropTypeWorldItem, 206, 1, 1, 0},
}

// restSupplies puts on the acting fleet's cell the event Regroup and Rest ends
// with, the third value of world_instruction_maintenance (310): "Fleet
// maintenance has been completed... we've received supplies from the logistics
// team", and their drop (worldDropRestSupplies). It runs by itself: the client
// asks for its effects as soon as it sees it.
func (op *worldOp) restSupplies() {
	if len(worldOpSettings.maintenanceCost) < 3 || op.fleet == nil || op.fleet.Submarine {
		return
	}
	cell := fleetCell(op.fleet)
	op.m.addAttachment(newWorldEvent(worldOpSettings.maintenanceCost[2], cell[0], cell[1]))
	op.mark(cell)
}

// submarineSupplied tells whether the submarine fleet supports the map with
// ammo left.
func (op *worldOp) submarineSupplied(sub *worldFleet) bool {
	return op.state.Submarine && sub.Bullet > 0
}

// ownCampPort tells whether the active port is one of the player's camp.
func (state *worldState) ownCampPort() bool {
	port, ok := worldPorts[state.activePort()]
	return ok && port.PortCamp == state.Camp
}
