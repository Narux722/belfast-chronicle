package game

import (
	"math"
	"strconv"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestOracle_Ships_GearScores: equip_data_by_quality, which the engine keeps by
// hand, is the client's.
func TestOracle_Ships_GearScores(t *testing.T) {
	rows := tableClient(t, "equip_data_by_quality")
	seen := 0
	for _, raw := range rows {
		row := raw.(map[string]any)
		rarity := int(number(t, row, "equip_quality"))
		if want := [2]float64{number(t, row, "gear_score"), number(t, row, "gear_score_addition")}; rarity >= len(gearScores) || gearScores[rarity] != want {
			t.Errorf("rarity %d: the client %v", rarity, want)
		}
		seen++
	}
	if seen != len(gearScores)-1 {
		t.Fatalf("%d rarities in the client's table", seen)
	}
}

// TestOracle_Ships_Weighed: a ship's attributes and combat power with its gear,
// its augment, its affinity and the Fleet Technology, added up by hand from the
// client's functions (Ship:getProperties, getShipCombatPower).
func TestOracle_Ships_Weighed(t *testing.T) {
	const laffey = 101174 // Laffey at max star: a destroyer
	stats := shipStatistics[laffey]
	bare := weighShip(reconShip{ship: db.Ship{TemplateID: laffey, Level: 100, Intimacy: 5000}, slots: make([]uint32, shipEquipSlots)}, db.Spweapon{}, nil, nil)
	want := 0.0
	for i, base := range stats.Attrs {
		value := math.Floor(base + 99*stats.AttrsGrowth[i]/1000 + 1e-9)
		if bare.attrs[i] != value {
			t.Errorf("%s: %v, want %v", shipAttributes[i], bare.attrs[i], value)
		}
		want += value * map[int]float64{0: .2, 6: 0, 7: 2, 8: 2, 10: 0, 1: 1, 2: 1, 3: 1, 4: 1, 5: 1, 9: 1, 11: 1}[i]
	}
	if bare.power != math.Floor(want) {
		t.Errorf("combat power %v, want %v", bare.power, math.Floor(want))
	}

	// a piece of gear with a value and one with a rate, found in the table
	var plain, rated uint32
	for id, gear := range wornGears() {
		if gear.flat[1] > 0 && gear.rate == [12]float64{} && (plain == 0 || id < plain) {
			plain = id
		}
		if gear.rate[1] > 0 && (rated == 0 || id < rated) {
			rated = id
		}
	}
	if plain == 0 {
		t.Fatal("no gear adds firepower")
	}
	slots := make([]uint32, shipEquipSlots)
	slots[0] = plain
	set := map[uint32]map[uint32]uint32{1: {2: 5}}
	most := map[uint32]map[uint32]uint32{1: {2: 40}}
	armed := weighShip(reconShip{ship: db.Ship{TemplateID: laffey, Level: 100, Intimacy: 5000}, slots: slots}, db.Spweapon{}, set, most)
	gear := wornGears()[plain]
	if got, want := armed.attrs[1], bare.attrs[1]+gear.flat[1]+5; got != want {
		t.Errorf("firepower with gear %d and 5 of technology set: %v, want %v", plain, got, want)
	}
	sum := gear.score + 40
	for i, value := range gear.flat {
		sum += value * map[int]float64{0: .2, 6: 0, 7: 2, 8: 2, 10: 0, 1: 1, 2: 1, 3: 1, 4: 1, 5: 1, 9: 1, 11: 1}[i]
	}
	if math.Abs(armed.power-bare.power-sum) > 1 {
		t.Errorf("combat power with it: %v, want %v more than %v", armed.power, sum, bare.power)
	}
	t.Logf("gear %d %+v, rated %d", plain, gear, rated)
}

// TestOracle_Ships_BlueprintAdditions: a research ship's development, up to
// its last level, over attr_exp.
func TestOracle_Ships_BlueprintAdditions(t *testing.T) {
	for id, config := range blueprintConfigs {
		if row := tableClient(t, "ship_data_blueprint")[strconv.FormatUint(uint64(id), 10)]; row != nil {
			for _, exp := range listLua(row.(map[string]any)["attr_exp"]) {
				if exp.(float64) != blueprintAttrExp {
					t.Fatalf("research ship %d: attr_exp %v", id, row.(map[string]any)["attr_exp"])
				}
			}
		}
		sum := 0.0
		for _, level := range config.Strengthen {
			sum += blueprintLevelGains()[level].Effect[0]
		}
		most := blueprintAdditions(config, blueprintProgress{level: config.maxLevel(), fate: 0})
		if math.Abs(most["cannon"]-sum/100) > 1e-6 {
			t.Fatalf("research ship %d fully developed: %v firepower, want %v", id, most["cannon"], sum/100)
		}
		if none := blueprintAdditions(config, blueprintProgress{fate: -1}); none["cannon"] != 0 {
			t.Fatalf("research ship %d undeveloped: %v", id, none)
		}
	}
}

// TestEngine_Guild_MissionCountsTheShipsAsTheyAre: a fleet's efficiency is the
// one of its ships' combat power, and a target on an attribute counts all a
// ship has, gear included, as it changes.
func TestEngine_Guild_MissionCountsTheShipsAsTheyAre(t *testing.T) {
	g := newGuildAtWork(t, 1)
	ships, err := g.game.DB.ListShipsByCommander(t.Context(), g.commander)
	if err != nil || len(ships) == 0 {
		t.Fatal(ships, err)
	}
	ship := ships[0]
	var eventID uint32
	g.at(0, func(tx *Tx, state *guildOperationState) {
		// a mission with a target on an attribute, as the first one
		for id, event := range guildBaseEvents {
			if id/1000 == 1 && len(event.AttrAcc) > 0 && state.mission(id) == nil && (eventID == 0 || id < eventID) {
				eventID = id
			}
		}
		if err := tx.AddGuildMission(tx.ctx, db.AddGuildMissionParams{OperationID: state.op.ID, EventID: eventID, Position: 1}); err != nil {
			t.Fatal(err)
		}
	})
	client := fakeClient(g.commander)
	if err := g.game.handleGuildDispatch(client, &protobuf.CS_61007{EventTid: proto.Uint32(eventID), ShipIds: []uint32{ship.ID}}); err != nil {
		t.Fatal(err)
	}
	if got := firstOne[*protobuf.SC_61008](t, client, 61008).GetResult(); got != 0 {
		t.Fatalf("sending the fleet: %d", got)
	}
	attr := guildBaseEvents[eventID].AttrAcc[0][0]
	look := func() (uint32, uint32) {
		client := fakeClient(g.commander)
		if err := g.game.handleRefreshGuildMission(client, &protobuf.CS_61023{EventTid: proto.Uint32(eventID)}); err != nil {
			t.Fatal(err)
		}
		info := firstOne[*protobuf.SC_61024](t, client, 61024).GetEventInfo()
		return info.GetEfficiency(), info.GetAttrAccList()[0].GetValue()
	}
	weighed, err := weighShips(t.Context(), g.game.DB.Queries, g.commander, []uint32{ship.ID})
	if err != nil {
		t.Fatal(err)
	}
	efficiency, value := look()
	own := []db.GuildOperationShip{{ShipID: ship.ID, TemplateID: ship.TemplateID, Level: ship.Level}}
	if want := guildFleetEfficiency(guildBaseEvents[eventID], own, weighed); efficiency != want || value != uint32(weighed[ship.ID].attrs[attr-1]) {
		t.Fatalf("efficiency %d and %s %d; want %d and %v", efficiency, shipAttributes[attr-1], value, want, weighed[ship.ID].attrs[attr-1])
	}
	inTx(t, g.game, g.commander, func(tx *Tx) error {
		return tx.UpdateShipBattleState(tx.ctx, db.UpdateShipBattleStateParams{Level: 100, Exp: 0, Intimacy: ship.Intimacy, Energy: ship.Energy, ID: ship.ID, CommanderID: g.commander})
	})
	if _, grown := look(); grown <= value {
		t.Errorf("%s went from %d to %d with the ship at level 100", shipAttributes[attr-1], value, grown)
	}
}
