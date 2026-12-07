package game

// Affinity and the morale it hangs on. What the client fixes and the wikis add:
//   - the cap: 100.00 (10000) unoathed, the last intimacy_template
//     upper_bound (200.00) oathed (Ship:addLikability clamps to maxIntimacy,
//     setIntimacy to 10000 without propose); a gain never lowers a ship over
//     the cap already;
//   - a battle's affinity comes in SC_40004.ship_exp_list as intimacy =
//     10000 + the change (FinishStageCommand.addShipsExp: addLikability(
//     intimacy - 10000), so it may go down) and the morale it costs over the
//     entry's as energy (cosumeEnergy);
//   - by morale (energy_template; EN wiki Affinity § Morale, JP 用語集): over
//     30 a battle raises affinity, 1-30 doesn't, 0 lowers it; sinking costs
//     gameset battle_dead_energy (10) morale ("Sinking reduces morale by
//     10"); none of it in Exercises or Operation Siren;
//   - the main secretary (the leftmost slot) gains 1.00 every 300-320
//     minutes up to 90.00 (EN wiki Affinity; the CN wiki says every 6 hours):
//     here every 300 minutes, counted at login.
//
// Not known (no source gives it): how much a battle at morale 0 takes. Here
// 1.00: the EN wiki's "Disappointed (≤30): only possible by repeatedly
// sortieing a ship with 0 Morale" is some twenty sorties from the 50 a ship
// starts at.

import (
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

const (
	// intimacyOffset is SHIP_EXP.intimacy's zero (addLikability(intimacy -
	// 10000))
	intimacyOffset = 10000
	// moraleZeroAffinityLoss is what a battle at morale 0 takes (inferred)
	moraleZeroAffinityLoss = 100
	// gameset battle_dead_energy
	battleDeadEnergy = 10
	// energy_template ids
	energySad     = 1 // 0: affinity goes down, exp halved
	energyNeutral = 2 // 1-30: no affinity
	// the secretary's affinity: 1.00 every 300 minutes, up to 90.00
	secretaryAffinityEvery = 300 * 60
	secretaryAffinityCap   = 9000
	// secretaryStore is the synthetic activity holding the secretary's last
	// affinity time (playerbuffs.go uses 990000003, shipmorale.go 990000004)
	secretaryStore = 990000005
	secretaryList  = 1
)

// intimacyCap is the affinity a ship may reach.
func intimacyCap(ship db.Ship) uint32 {
	if ship.Propose != 0 && len(intimacies) > 0 {
		return intimacies[len(intimacies)-1].UpperBound
	}
	return maxIntimacy
}

// raiseIntimacy adds gain up to the ship's cap, never lowering it.
func raiseIntimacy(ship db.Ship, gain uint32) uint32 {
	return max(ship.Intimacy, min(ship.Intimacy+gain, intimacyCap(ship)))
}

// battleAffinityChange is a won battle's affinity change for a ship of this
// morale (the morale after the battle's cost): the gain over 30, none from 1
// to 30, a loss at 0.
func battleAffinityChange(energy, gain uint32) (up, down uint32) {
	switch energyState(energy) {
	case energySad:
		return 0, moraleZeroAffinityLoss
	case energyNeutral:
		return 0, 0
	}
	return affinityGainExt(gain), 0 // motor: an extension point (motor_ext.go), the layer's multiplier
}

// settleBattleAffinity applies a battle's affinity and sinking to a ship and
// fills its SHIP_EXP: intimacy 10000 plus or minus the change, energy the
// morale lost by sinking.
func settleBattleAffinity(ship *db.Ship, exp *protobuf.SHIP_EXP, stat *protobuf.STATISTICSINFO, win bool, gain uint32) {
	up, down := uint32(0), uint32(0)
	if win {
		up, down = battleAffinityChange(ship.Energy, gain)
	}
	before := ship.Intimacy
	ship.Intimacy = raiseIntimacy(*ship, up)
	ship.Intimacy -= min(ship.Intimacy, down)
	exp.Intimacy = proto.Uint32(uint32(int64(intimacyOffset) + int64(ship.Intimacy) - int64(before)))
	lost := uint32(0)
	if stat.GetHpRest() == 0 {
		lost = min(ship.Energy, battleDeadEnergy)
		ship.Energy -= lost
	}
	exp.Energy = proto.Uint32(lost)
}

// keepAffinityAndMorale undoes a battle's affinity and sinking cost:
// Operation Siren's battles have neither (EN wiki Affinity: "except
// Exercises or Operation Siren", "does not apply to Exercise or Operation
// Siren").
func (ships *battleShips) keepAffinityAndMorale(before map[uint32]db.Ship) {
	for _, exp := range ships.exps {
		exp.Intimacy = proto.Uint32(intimacyOffset)
		exp.Energy = proto.Uint32(0)
	}
	for i := range ships.updated {
		if ship, ok := before[ships.updated[i].ID]; ok {
			ships.updated[i].Intimacy, ships.updated[i].Energy = ship.Intimacy, ship.Energy
		}
	}
}

