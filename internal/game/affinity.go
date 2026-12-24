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
//     here every 300 minutes, counted at login and, while the commander
//     plays, with the fields' ticks (fieldwatch.go), which tell the client
//     (SC_12019, BayProxy: the main secretary's affinity);
//   - the New Year shrine's blessing for it (benefit_buff_template
//     intimacy_up_extra, "Fruitful Courtship" and "Romantic", benefit_effect 1)
//     gives 1.00 more every 10 hours and doesn't stop at 90.00, only at the
//     ship's own cap (CN wiki, 好感度: 每10小时额外获取1点, 好感达到90仍可继续获取; JP
//     wiki, 好感度について: apart from the usual rise, about 1.00 every 12 hours,
//     up to 200.00 oathed, and its three New Year events: over 90 too). The
//     earlier notes, "1 more every 6 hours" (CN, August 2019, and the EN page
//     of that festival), say they don't know how it works; the ones above
//     measured it later. The client only says that it is faster.
//
// A battle at morale 0 takes 1.00, won or lost (JP wiki, 好感度について:
// "勝敗関係無く下がる", lowered whatever the result, and "1戦につき1低下", 1
// a battle; the CN wiki, 心情, has every sortie at 0 lower it). The client
// takes nothing by itself: it shows what intimacy says after a defeat too.

import (
	"slices"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	// intimacyOffset is SHIP_EXP.intimacy's zero (addLikability(intimacy -
	// 10000))
	intimacyOffset = 10000
	// moraleZeroAffinityLoss is what a battle at morale 0 takes (JP wiki)
	moraleZeroAffinityLoss = 100
	// gameset battle_dead_energy
	battleDeadEnergy = 10
	// energy_template ids
	energySad     = 1 // 0: affinity goes down, exp halved
	energyNeutral = 2 // 1-30: no affinity
	// the secretary's affinity: 1.00 every 300 minutes, up to 90.00
	secretaryAffinityEvery = 300 * 60
	secretaryAffinityCap   = 9000
	// blessedAffinityEvery is what a blessing of effect 1 takes for 0.01 more:
	// 1.00 every 10 hours
	blessedAffinityEvery = 10 * 3600 / 100
	// secretaryStore is the synthetic activity holding the secretary's last
	// affinity time (playerbuffs.go uses 990000003, shipmorale.go 990000004)
	secretaryStore = 990000005
	secretaryList  = 1
	// benefitSecretaryIntimacy is the benefit_type of the shrine's blessing
	benefitSecretaryIntimacy = "intimacy_up_extra"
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

// battleAffinityChange is a battle's affinity change for a ship of this
// morale (the morale after the battle's cost): the gain over 30 when it was
// won, none from 1 to 30, a loss at 0 whatever the result.
func battleAffinityChange(win bool, energy, gain uint32) (up, down uint32) {
	state := energyState(energy)
	switch {
	case state == energySad:
		return 0, moraleZeroAffinityLoss
	case state == energyNeutral || !win:
		return 0, 0
	}
	return affinityGainExt(gain), 0 // motor: an extension point (motor_ext.go), the layer's multiplier
}

// settleBattleAffinity applies a battle's affinity and sinking to a ship and
// fills its SHIP_EXP: intimacy 10000 plus or minus the change, energy the
// morale lost by sinking.
func settleBattleAffinity(ship *db.Ship, exp *protobuf.SHIP_EXP, stat *protobuf.STATISTICSINFO, win bool, gain uint32) {
	up, down := battleAffinityChange(win, ship.Energy, gain)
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

// sunkMoraleFree are the systems whose sunk ships don't lose morale:
// battle_cost_template.end_sink_cost 0, a column only the server reads.
// Inferred: that it means so, from its name; the client shows what it is told.
var sunkMoraleFree = []uint32{systemActBoss, systemHPShareActBoss, systemBossRushEX, systemActBossSP}

// keepSunkMorale gives back what sinking cost, in those systems.
func (ships *battleShips) keepSunkMorale(system uint32, before map[uint32]db.Ship) {
	if !slices.Contains(sunkMoraleFree, system) {
		return
	}
	for _, exp := range ships.exps {
		exp.Energy = proto.Uint32(0)
	}
	for i := range ships.updated {
		if ship, ok := before[ships.updated[i].ID]; ok {
			ships.updated[i].Energy = ship.Energy
		}
	}
}

// blessedAffinity is the affinity (1/100) the blessings for the secretary's add
// from last to now: benefit_effect every blessedAffinityEvery they lasted.
func (tx *Tx) blessedAffinity(last, now int64) (uint32, error) {
	stored, err := tx.ActivityKeyList(tx.ctx, tx.commanderID, playerBuffStore, playerBuffList)
	if err != nil {
		return 0, err
	}
	total := 0.0
	for id, until := range stored {
		if buff := benefitBuffs()[id]; buff.kind == benefitSecretaryIntimacy {
			lasted := min(int64(until), now) - max(int64(until)-buff.maxTime, last)
			total += buff.effect * float64(max(lasted, 0)/blessedAffinityEvery)
		}
	}
	return uint32(total), nil
}

// secretaryAffinity gives the main secretary (the leftmost slot, position 1)
// its affinity for the time gone by since the last time: its own up to 90.00,
// and the blessing's up to the ship's cap.
func (tx *Tx) secretaryAffinity(now time.Time) error {
	stored, err := tx.ActivityKeyList(tx.ctx, tx.commanderID, secretaryStore, secretaryList)
	if err != nil {
		return err
	}
	last := int64(stored[0])
	if last == 0 || now.Unix() < last {
		return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, secretaryStore, secretaryList, 0, uint32(now.Unix()))
	}
	points := (now.Unix() - last) / secretaryAffinityEvery
	if points == 0 {
		return nil
	}
	if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, secretaryStore, secretaryList, 0, uint32(last+points*secretaryAffinityEvery)); err != nil {
		return err
	}
	secretaries, err := tx.ListSecretaries(tx.ctx, tx.commanderID)
	if err != nil || len(secretaries) == 0 {
		return err
	}
	ship, err := tx.GetShip(tx.ctx, db.GetShipParams{ID: secretaries[0].ShipID, CommanderID: tx.commanderID})
	if err != nil {
		return nil // a secretary that isn't a ship any more gains nothing
	}
	blessed, err := tx.blessedAffinity(last, last+points*secretaryAffinityEvery)
	if err != nil {
		return err
	}
	before := ship.Intimacy
	if ship.Intimacy < secretaryAffinityCap {
		ship.Intimacy = min(ship.Intimacy+affinityGainExt(uint32(points)*100), secretaryAffinityCap) // motor: an extension point (motor_ext.go), the layer's multiplier
	}
	ship.Intimacy = raiseIntimacy(ship, affinityGainExt(blessed))
	if ship.Intimacy == before {
		return nil
	}
	if err := tx.UpdateShipBattleState(tx.ctx, db.UpdateShipBattleStateParams{
		Level: ship.Level, Exp: ship.Exp, Intimacy: ship.Intimacy, Energy: ship.Energy, ID: ship.ID, CommanderID: tx.commanderID,
	}); err != nil {
		return err
	}
	tx.push(&protobuf.SC_12019{Intimacy: proto.Uint32(ship.Intimacy)}) // the login doesn't send it: its SC_12001 has the ship
	_, err = tx.raiseArchive(ship)
	return err
}
