package game

import (
	"math"
	"slices"
	"testing"

	"github.com/ggmolly/belfast/internal/db"
)

// guildFleetOf is a fleet of n level 100 ships the filter takes, the first
// ones by id.
func guildFleetOf(t *testing.T, commander, fleet uint32, n int, take func(shipStatisticsConfig) bool) []db.GuildOperationShip {
	t.Helper()
	var ids []uint32
	for id, stats := range guildShipAttrs {
		if ownableShips[id].Star != 0 && take(stats) {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	if len(ids) < n {
		t.Fatalf("only %d ships of those", len(ids))
	}
	ships := make([]db.GuildOperationShip, n)
	for i := range ships {
		ships[i] = db.GuildOperationShip{CommanderID: commander, Fleet: fleet, Slot: uint32(i + 1), ShipID: uint32(i + 1), TemplateID: ids[i], Level: 100}
	}
	return ships
}

// plainEfficiency is GuildMission.CalcMyEffect: what a fleet is worth on any
// mission.
func plainEfficiency(ships []db.GuildOperationShip) uint32 {
	levels, power := 0.0, 0.0
	for _, ship := range ships {
		levels += float64(ship.Level)
		power += shipCombatPower(ship)
	}
	return uint32(math.Floor((20 + math.Pow(levels, 0.7)) * (1 + power/(power+12500))))
}

// TestOracle_Guild_MissionRecommendedShips: what the client adds up before
// sending a fleet (GuildMissionFormationPage:CalcEffectAddition), for every
// mission: 4 of efficiency for each ship of its types, and twice the whole
// with enough ships of an elite one's class.
func TestOracle_Guild_MissionRecommendedShips(t *testing.T) {
	elites := 0
	for id, event := range guildBaseEvents {
		if len(event.ShipType) == 0 || len(event.ShipCamp) == 0 {
			t.Errorf("mission %d recommends no types or no nationalities", id)
			continue
		}
		liked := func(stats shipStatisticsConfig) bool {
			return slices.ContainsFunc(event.ShipType, func(e [2]uint32) bool { return e[0] == stats.Type }) &&
				!slices.Contains(stats.TagList, event.ExtraSquadron)
		}
		ships := guildFleetOf(t, 1, 1, 4, liked)
		if got, want := guildFleetEfficiency(event, ships, nil), plainEfficiency(ships)+16; got != want {
			t.Errorf("mission %d, four ships of its types: %d, want %d", id, got, want)
		}
		others := guildFleetOf(t, 1, 1, 4, func(stats shipStatisticsConfig) bool {
			return !slices.ContainsFunc(event.ShipType, func(e [2]uint32) bool { return e[0] == stats.Type }) && !slices.Contains(stats.TagList, event.ExtraSquadron)
		})
		if got, want := guildFleetEfficiency(event, others, nil), plainEfficiency(others); got != want {
			t.Errorf("mission %d, four ships of other types: %d, want %d", id, got, want)
		}
		if event.Type != guildMissionElite {
			continue
		}
		elites++
		class := guildFleetOf(t, 1, 1, int(event.ExtraSquadronNum), func(stats shipStatisticsConfig) bool {
			return slices.Contains(stats.TagList, event.ExtraSquadron)
		})
		kinds := uint32(0)
		for _, ship := range class {
			kinds += guildShipEffect(event.ShipType, guildShipAttrs[ship.TemplateID].Type)
		}
		if got, want := guildFleetEfficiency(event, class, nil), 2*(plainEfficiency(class)+kinds); got != want {
			t.Errorf("mission %d, %d ships of the %s: %d, want %d", id, len(class), event.ExtraSquadron, got, want)
		}
		if got, want := guildFleetEfficiency(event, class[1:], nil), plainEfficiency(class[1:]); got > want+8 {
			t.Errorf("mission %d, one ship short of the %s: %d, want about %d", id, event.ExtraSquadron, got, want)
		}
	}
	if elites == 0 {
		t.Fatal("no elite mission")
	}
}

// TestOracle_Guild_MissionRating: each ship of a recommended nationality adds
// its rating (CalcScoreAddition). "North Sector Cleanup Operation" asks for 50
// of an S: four fleets give 40, and 56 when they are of the Eagle Union.
func TestOracle_Guild_MissionRating(t *testing.T) {
	event := guildBaseEvents[1001]
	if len(event.ResultPoint) != 3 || event.ResultPoint[0] != 50 || event.BasePoint != 10 {
		t.Fatalf("mission 1001: %+v", event)
	}
	fleets := func(eagle bool) (ships []db.GuildOperationShip) {
		for fleet := uint32(1); fleet <= guildMissionMaxFleets; fleet++ {
			ships = append(ships, guildFleetOf(t, 1, fleet, 4, func(stats shipStatisticsConfig) bool { return (stats.Nationality == 1) == eagle })...)
		}
		return ships
	}
	if got := guildMissionScore(event, fleets(false), nil); got != guildScoreA {
		t.Errorf("four fleets of other nationalities: grade %d, want %d", got, guildScoreA)
	}
	if got := guildMissionScore(event, fleets(true), nil); got != guildScoreS {
		t.Errorf("four fleets of the Eagle Union: grade %d, want %d", got, guildScoreS)
	}
}
