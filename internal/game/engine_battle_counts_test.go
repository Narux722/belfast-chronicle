package game

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Battle_ProficiencyLevels: a battle's EXP feeds the lecture hall from
// level_get_proficency on, whatever the ship's own cap: at that level, once it has EXP
// towards the next one [client: finishstagecommand.lua, addShipsExp].
func TestEngine_Battle_ProficiencyLevels(t *testing.T) {
	template := uint32(0)
	for id, row := range shipLevelings {
		if row.accumulate {
			template = max(template, id)
		}
	}
	if template == 0 || levelGetProficency < 2 {
		t.Fatal("no ship feeds the lecture hall")
	}
	at := levelGetProficency
	for _, c := range []struct {
		level, top, exp uint32
		want            bool
	}{
		{at, at + 5, 1, true}, {at, at + 5, 0, false}, {at, at, 1, true}, {at + 1, at + 5, 0, true},
		{at - 10, at - 10, 500, false}, {at - 1, at, 500, false},
	} {
		if got := feedsClass(db.Ship{TemplateID: template, Level: c.level, MaxLevel: c.top, Exp: c.exp}); got != c.want {
			t.Errorf("level %d of %d with %d EXP: %v, want %v", c.level, c.top, c.exp, got, c.want)
		}
	}
}

// TestEngine_Battle_EndOilByFleet: a won battle's end oil is capped apart for the main
// fleet and for the submarines that aided it.
func TestEngine_Battle_EndOilByFleet(t *testing.T) {
	pick := func(kind uint32) uint32 {
		best := uint32(0)
		for id, row := range ownableShips {
			if row.Type == kind && row.OilAtEnd > 3 {
				best = max(best, id)
			}
		}
		return best
	}
	main, under := pick(1), pick(subShipTypes[0])
	if main == 0 || under == 0 {
		t.Fatal("no ships for the test")
	}
	ships := map[uint32]db.Ship{1: {ID: 1, TemplateID: main, Level: 100}, 2: {ID: 2, TemplateID: under, Level: 100}}
	mainStart := battleStartOil(map[uint32]db.Ship{1: ships[1]})
	mainEnd, underEnd := battleEndOil(map[uint32]db.Ship{1: ships[1]}), battleEndOil(map[uint32]db.Ship{2: ships[2]})
	for _, c := range []struct {
		name   string
		limits []uint32
		want   uint32
	}{
		{"without a cap", nil, mainEnd + underEnd},
		{"both capped", []uint32{mainStart + 1, 2}, 1 + 2},
		{"the submarines alone", []uint32{0, 1}, mainEnd + 1},
		{"the main fleet alone", []uint32{mainStart + 1}, 1 + underEnd},
		{"a cap under the start oil", []uint32{1, 2}, 2},
	} {
		if got := fleetsEndOil(ships, c.limits); got != c.want {
			t.Errorf("%s: %d oil, want %d", c.name, got, c.want)
		}
	}
	config := actBossConfig{NormalStages: []uint32{70}, ExExpedition: 71, UseOilLimit: [][]uint32{{25, 16}, {40, 16}}}
	if got := config.oilCaps(71); len(got) != 2 || got[0] != 40 || got[1] != 16 {
		t.Errorf("the EX stage's caps: %v", got)
	}
	if got := config.oilCaps(72); got != nil {
		t.Errorf("another stage's caps: %v", got)
	}
}

// TestEngine_Battle_SunkMorale: a ship sunk against an event's boss keeps its morale, and
// on a campaign map it doesn't.
func TestEngine_Battle_SunkMorale(t *testing.T) {
	template := uint32(0)
	for id := range ownableShips {
		template = max(template, id)
	}
	before := map[uint32]db.Ship{7: {ID: 7, TemplateID: template, Level: 50, MaxLevel: 100, Energy: 80}}
	stats := []*protobuf.STATISTICSINFO{{ShipId: proto.Uint32(7), HpRest: proto.Uint32(0)}}
	for system, want := range map[uint32]uint32{systemActBoss: 80, systemHPShareActBoss: 80, systemBossRushEX: 80, systemBossRush: 80 - battleDeadEnergy} {
		ships := settleBattleShips(stats, before, func(db.Ship) uint32 { return 1 }, true, 0)
		ships.keepSunkMorale(system, before)
		if got := ships.updated[0].Energy; got != want {
			t.Errorf("system %d: morale %d, want %d", system, got, want)
		}
		if lost := ships.exps[0].GetEnergy(); lost != 80-want {
			t.Errorf("system %d: the client is told %d morale lost, want %d", system, lost, 80-want)
		}
	}
}
