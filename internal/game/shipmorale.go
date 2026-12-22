package game

// The ships' morale recovers on the server too. The client
// raises it itself every Ship.ENERGY_RECOVER_TIME (360 s) from the tick the
// server sends (SC_12031, energyTick), in BayProxy:recoverAllShipEnergy, a
// tick for every ship:
//   - getRecoverEnergyPoint: 2, 3 for an oathed ship (propose), up to
//     energy_template[3].upper_bound - 1;
//   - in the backyard, Ship.BACKYARD_1F_ENERGY_ADDITION (2) on floor 1 or
//     BACKYARD_2F_ENERGY_ADDITION (3) on floor 2, plus the backyard's
//     dorm_energy buffs (BuffHelper.GetBackYardEnergyBuffs), up to
//     energy_template[4].upper_bound; the base point then goes up to that
//     cap as well;
//   - in a hot spring (activity types HOTSPRING / HOTSPRING_2, data1 list),
//     GetEnergyRecoverAddition, up to energy_template[4].upper_bound.
//
// The engine only spent morale: its ships stayed below the client's until a
// layer refilled them. Here each ship's morale is brought through the ticks
// gone by since the last time, with the client's rule, so what the server
// reads (EXP by morale, energyState) matches what the game shows: at login
// and, while the commander plays, before what spends it or changes how it
// recovers (settleMorale: a battle's start, a ship in or out of the
// backyard) and with the fields' ticks (fieldwatch.go). With the login
// alone, the ships of a long session ended at 0 for the server, which took
// affinity and EXP, while the game showed them recovered.
//
// Not counted: the dorm_energy buffs of the activities (the player's are).
// The first login after this starts counting from its own tick; a ship in a
// hot spring counts as in it for all the ticks gone by (the pool keeps no
// time per ship).

import (
	"encoding/json"
	"time"

	"github.com/ggmolly/belfast/internal/db"
)

const (
	// moraleStore is the synthetic activity holding the last morale tick
	// applied (playerbuffs.go uses 990000003)
	moraleStore = 990000004
	moraleList  = 1
	// Ship.BACKYARD_1F_ENERGY_ADDITION / BACKYARD_2F_ENERGY_ADDITION
	backyardFloor1Energy = 2
	backyardFloor2Energy = 3
	// benefitDormEnergy is BuffUsageConst.DORM_ENERGY
	benefitDormEnergy = "dorm_energy"
	// moraleMaxTicks bounds the ticks applied at once: 150 morale at 2 a
	// tick
	moraleMaxTicks = 75
)

// moraleTick is a tick of recoverAllShipEnergy for a ship of energy e:
// point its own recovery, extra the backyard's, cap its usual cap.
func moraleTick(energy, point, extra, cap, top uint32) uint32 {
	gain := uint32(0)
	if cap > energy {
		gain = min(point, cap-energy)
	}
	return min(energy+gain+extra, top)
}

// settleMorale is recoverMorale for a request.
func (tx *Tx) settleMorale(now time.Time) error {
	commander, err := tx.GetCommander(tx.ctx, tx.commanderID)
	if err != nil {
		return err
	}
	return tx.recoverMorale(commander, now)
}

// recoverMorale applies the morale ticks gone by since the last time.
func (tx *Tx) recoverMorale(commander db.Commander, now time.Time) error {
	tick := int64(energyTick(commander, now.Unix()).GetEnergyAutoIncreaseTime())
	stored, err := tx.ActivityKeyList(tx.ctx, tx.commanderID, moraleStore, moraleList)
	if err != nil {
		return err
	}
	last := int64(stored[0])
	if tick == last {
		return nil
	}
	if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, moraleStore, moraleList, 0, uint32(tick)); err != nil {
		return err
	}
	if last == 0 || tick <= last {
		return nil
	}
	ticks := min((tick-last)/energyRecoverTime, moraleMaxTicks)
	normal, happy := energyStates[energyHappy-1].UpperBound-1, energyStates[energyHappy].UpperBound
	floors := map[uint32]uint32{}
	dorm, err := tx.ListDormShips(tx.ctx, tx.commanderID)
	if err != nil {
		return err
	}
	for _, ship := range dorm {
		floors[ship.ShipID] = ship.Floor
	}
	buffs := uint32(0)
	all := benefitBuffs()
	player, err := tx.ActivityKeyList(tx.ctx, tx.commanderID, playerBuffStore, playerBuffList)
	if err != nil {
		return err
	}
	for id, until := range player {
		if buff := all[id]; buff.kind == benefitDormEnergy && int64(until) >= now.Unix() {
			buffs += uint32(buff.effect)
		}
	}
	springs, err := tx.hotSpringMorale(now)
	if err != nil {
		return err
	}
	ships, err := tx.ListShipsByCommander(tx.ctx, tx.commanderID)
	if err != nil {
		return err
	}
	for _, ship := range ships {
		if ship.Energy >= happy {
			continue
		}
		point, extra, cap := uint32(2), uint32(0), normal
		if ship.Propose != 0 {
			point = 3
		}
		switch floors[ship.ID] {
		case dormFloorTrain:
			extra, cap = backyardFloor1Energy+buffs, happy
		case dormFloorRest:
			extra, cap = backyardFloor2Energy+buffs, happy
		}
		if bonus, ok := springs[ship.ID]; ok {
			extra, cap = extra+bonus, happy
		}
		energy := ship.Energy
		for range ticks {
			energy = moraleTick(energy, point, extra, cap, happy)
		}
		if energy != ship.Energy {
			if err := tx.SetShipEnergy(tx.ctx, tx.commanderID, ship.ID, energy); err != nil {
				return err
			}
		}
	}
	return nil
}

// hotSpringMorale is the morale a tick adds to each ship in an open hot
// spring (Activity:getData1List; GetEnergyRecoverAddition: config_data[1][4]
// of HOTSPRING, config_data[1] of HOTSPRING_2), added up across pools.
func (tx *Tx) hotSpringMorale(now time.Time) (map[uint32]uint32, error) {
	bonus := map[uint32]uint32{}
	for _, config := range openActivities(now) {
		var add uint32
		switch config.Type {
		case activityTypeHotSpring:
			var data [][]uint32
			if json.Unmarshal(config.ConfigData, &data) == nil && len(data) > 0 && len(data[0]) >= 4 {
				add = data[0][3]
			}
		case activityTypeHotspring2:
			var data []json.RawMessage
			if json.Unmarshal(config.ConfigData, &data) == nil && len(data) > 0 {
				_ = json.Unmarshal(data[0], &add)
			}
		default:
			continue
		}
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return nil, err
		}
		for _, ship := range state.Data1List {
			if ship != 0 {
				bonus[ship] += add
			}
		}
	}
	return bonus, nil
}
