package game

// Operation Siren's submarine fleet (the client's World / WorldMapFleet /
// WorldMapShip):
//   - the order (OpReqSub, World:CalcOrderCost) costs
//     world_instruction_submarine less the submarines' discount, the sum of
//     world_extra_effect[1] of their active skill and equipment benefits
//     (GetStaminaDiscount: 4 to 12 % each), floored once
//     (World.CalcCDTimeCost); it used to charge the full cost;
//   - it repairs them and gives the fleet its ammo, the sum of each
//     submarine's (RepairSubmarine: GetTotalAmmo, Ship:getShipAmmo); the
//     wiki: the times it can be called into battle are the submarines'
//     combined AMO. bullet_max was never worked out, so after a reload the
//     client read 0/0 and the submarines joined no battle;
//   - changing zones with the support on repairs and reloads them before it
//     ends (World:OnSwitchMap ResetSubmarine; the wiki: "Submarines start
//     each zone with full HP").

import (
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// worldCDCostDiscount is World.CalcCDTimeCost with a discount in 1/10000.
func worldCDCostDiscount(cost [2]uint32, last, now int64, discount uint32) uint32 {
	rate := int64(max(10000-int64(discount), 0))
	if cost[1] == 0 {
		return uint32(int64(cost[0]) * rate / 10000)
	}
	left := max(int64(cost[1])-max(now-last, 0), 0)
	return uint32(int64(cost[0]) * left * rate / (int64(cost[1]) * 10000))
}

// worldSubmarineSupply is a submarine fleet's total ammo and the AP
// discount of its order.
func (tx *Tx) worldSubmarineSupply(fleet *worldFleet) (ammo, discount uint32, err error) {
	ids := make([]uint32, 0, len(fleet.Ships))
	for _, ship := range fleet.Ships {
		ids = append(ids, ship.ID)
	}
	ammo, err = teamShipAmmo(tx.ctx, tx.Queries, tx.commanderID, &protobuf.TEAM_INFO{ShipList: ids}, true)
	if err != nil {
		return 0, 0, err
	}
	ships, err := shipsByID(tx.ctx, tx.Queries, tx.commanderID, ids)
	if err != nil {
		return 0, 0, err
	}
	skills, err := tx.ListShipSkillsByID(tx.ctx, db.ListShipSkillsByIDParams{CommanderID: tx.commanderID, Ids: ids})
	if err != nil {
		return 0, 0, err
	}
	bySkill := map[uint32][]db.ShipSkill{}
	for _, skill := range skills {
		bySkill[skill.ShipID] = append(bySkill[skill.ShipID], skill)
	}
	for _, id := range ids {
		ship, ok := ships[id]
		if !ok {
			continue
		}
		rows, err := tx.ListShipEquipments(tx.ctx, ship.ID)
		if err != nil {
			return 0, 0, err
		}
		slots := make([]uint32, shipEquipSlots)
		for _, row := range rows {
			if row.Pos >= 1 && row.Pos <= shipEquipSlots {
				slots[row.Pos-1] = row.EquipID
			}
		}
		for _, benefit := range activeBenefits(bySkill[ship.ID], slots, len(ids)) {
			discount += benefit.worldDiscount
		}
	}
	return ammo, discount, nil
}

// resetSubmarine repairs and reloads the submarine fleet when it was
// supporting the map left.
func (op *worldOp) resetSubmarine() {
	if !op.state.Submarine {
		return
	}
	for _, fleet := range op.state.Fleets {
		if fleet.Submarine {
			op.repair(fleet)
			fleet.Bullet = fleet.BulletMax
		}
	}
}
