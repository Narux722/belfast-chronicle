package game

// The EXP of battles, against the tables of the three wikis.

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
)

// ordinaryShip is one no event favors, with a morale that changes nothing.
var ordinaryShip = db.Ship{Energy: 100}

// TestOracle_BattleExp_Campaign: every campaign battle gives the ships the
// expedition's exp with an A and 1.2 times it with an S, as three wikis list
// it for the 64 stages (testdata/battle_exp_wikis.json: EN, CN and JP). The
// values that don't agree are written there one by one, with what the client
// has: a new one, or one that agrees now, fails.
func TestOracle_BattleExp_Campaign(t *testing.T) {
	raw, err := os.ReadFile("testdata/battle_exp_wikis.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Stages map[string]map[string][4]uint32 `json:"stages"`
		Except []struct {
			Wiki, Stage, Fleet, Why string
			Listed, Given           uint32
		} `json:"except"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	chapters, err := gamedata.Table[chapterConfig]("chapter_template")
	if err != nil {
		t.Fatal(err)
	}
	fleets := [4]string{"small", "medium", "large", "boss"}
	excepted := map[string]uint32{}
	for _, except := range file.Except {
		excepted[fmt.Sprint(except.Wiki, " ", except.Stage, " ", except.Fleet, " ", except.Listed)] = except.Given
	}
	checked, met := 0, map[string]bool{}
	for name, wikis := range file.Stages {
		var world, stage uint32
		if _, err := fmt.Sscanf(name, "%d-%d", &world, &stage); err != nil {
			t.Fatal(name, err)
		}
		chapter, known := chapters[world*100+stage]
		if !known {
			t.Fatalf("no chapter %s", name)
		}
		for wiki, listed := range wikis {
			score := uint32(scoreS)
			if wiki == "en" {
				score = scoreA
			}
			for i, value := range listed {
				if value == 0 {
					continue
				}
				ids := chapter.BossExpeditionID
				if fleets[i] != "boss" {
					ids = nil
					for _, row := range chapter.ExpeditionIDWeightList {
						ids = append(ids, row[0])
					}
				}
				given := map[uint32]bool{}
				for _, id := range ids {
					given[shipBattleExp(expeditionTemplates[id], 1, score, ordinaryShip, false, false)] = true
				}
				checked++
				key := fmt.Sprint(wiki, " ", name, " ", fleets[i], " ", value)
				if expected, known := excepted[key]; known {
					met[key] = true
					if given[value] || expected != 0 && !given[expected] {
						t.Errorf("%s: written as an exception (the client gives %d), and it gives %v", key, expected, given)
					}
				} else if !given[value] {
					t.Errorf("%s: a battle gives %v", key, given)
				}
			}
		}
	}
	if checked < 700 || len(met) != len(excepted) {
		t.Errorf("%d values checked, %d of the %d exceptions met", checked, len(met), len(excepted))
	}
}

// TestOracle_BattleExp_Ships: the MVP earns double, the flagship half more
// and one that is both three times (EN wiki, Experience; CN, 公式合集); a B
// gives 0.8, morale over 120 gives 1.2 and none halves it. The official
// capture's 230 is 1-1's 80 with an S, that morale and the event that doubles
// the EXP of commanders under level 80.
func TestOracle_BattleExp_Ships(t *testing.T) {
	expedition := expeditionTemplates[101010] // 1-1, the small fleet
	if expedition.Exp != 80 {
		t.Fatalf("1-1's small fleet gives %d in the client's table, 80 was expected", expedition.Exp)
	}
	happy, sad := db.Ship{Energy: 150}, db.Ship{Energy: 0}
	for _, tc := range []struct {
		name          string
		score         uint32
		ship          db.Ship
		flagship, mvp bool
		boost         float64
		want          uint32
	}{
		{"A", scoreA, ordinaryShip, false, false, 1, 80},
		{"S", scoreS, ordinaryShip, false, false, 1, 96},
		{"B", scoreA - 1, ordinaryShip, false, false, 1, 64},
		{"S, flagship", scoreS, ordinaryShip, true, false, 1, 144},
		{"S, MVP", scoreS, ordinaryShip, false, true, 1, 192},
		{"S, flagship and MVP", scoreS, ordinaryShip, true, true, 1, 288},
		{"A, flagship and MVP", scoreA, ordinaryShip, true, true, 1, 240},
		{"S, happy", scoreS, happy, false, false, 1, 115},
		{"S, morale 0", scoreS, sad, false, false, 1, 48},
		{"the capture", scoreS, happy, false, false, 2, 230},
	} {
		if got := shipBattleExp(expedition, tc.boost, tc.score, tc.ship, tc.flagship, tc.mvp); got != tc.want {
			t.Errorf("%s: %d, %d was expected", tc.name, got, tc.want)
		}
	}
}

// TestOracle_BattleExp_Recordings: the EXP on the result screens of eighteen
// recordings of the official game, 2018 to 2025, all won with an S, by the exp
// the client's table has for the battle.
func TestOracle_BattleExp_Recordings(t *testing.T) {
	happy := db.Ship{Energy: 150}
	for _, tc := range []struct {
		battle        string
		exp           uint32
		boost         float64
		ship          db.Ship
		flagship, mvp bool
		want          uint32
	}{
		{"3-4, small", 255, 1, ordinaryShip, false, false, 306},
		{"3-4, small", 255, 1, ordinaryShip, true, false, 459},
		{"3-4, small", 255, 1, ordinaryShip, false, true, 612},
		{"3-4, boss", 377, 1, ordinaryShip, false, false, 452},
		{"3-4, boss", 377, 1, ordinaryShip, true, true, 1356},
		{"6-4, boss", 638, 1, ordinaryShip, false, false, 765},
		{"6-4, boss", 638, 1, ordinaryShip, true, true, 2295},
		{"Fallen Wings D3", 526, 1, ordinaryShip, false, false, 631},
		{"Fallen Wings D3", 526, 1, ordinaryShip, true, false, 946},
		{"Fallen Wings D3", 526, 1, happy, false, true, 1514},
		{"9-1, medium", 550, 1, happy, false, false, 792},
		{"9-1, medium", 550, 1, happy, true, false, 1187},
		{"9-1, medium", 550, 1, happy, false, true, 1584},
		{"11-1, large", 862, 1, happy, false, false, 1240},
		{"11-1, large", 862, 1, happy, true, false, 1861},
		{"11-1, large", 862, 1, happy, false, true, 2481},
		{"11-1, medium", 790, 1, happy, false, false, 1137},
		{"11-1, medium", 790, 1, happy, true, false, 1706},
		{"11-1, medium", 790, 1, happy, false, true, 2275},
		{"12-4, medium, twice the EXP", 845, 2, happy, false, false, 2433},
		{"12-4, medium, twice the EXP", 845, 2, happy, false, true, 4867},
		{"13-4, boss", 1168, 1, ordinaryShip, false, false, 1401},
		{"13-4, boss", 1168, 1, ordinaryShip, true, false, 2101},
		{"13-4, boss", 1168, 1, ordinaryShip, false, true, 2802},
		{"13-4, boss", 1168, 1, happy, false, false, 1681},
		{"14-4, boss", 1242, 1, ordinaryShip, false, false, 1490},
		{"15-4, boss", 1256, 1, ordinaryShip, false, false, 1507},
		{"15-4, boss", 1256, 1, ordinaryShip, true, true, 4521},
		{"Advance Mission 70", 555, 1, ordinaryShip, false, false, 666},
		{"Advance Mission 70", 555, 1, happy, true, false, 1198},
		{"Escort Mission 70", 555, 1, ordinaryShip, false, true, 1332},
		{"Escort Mission 70, with Langley", 555, 1.05, happy, false, false, 839},
		{"Escort Mission 70, Langley", 555, 1.05, happy, true, false, 1258},
		{"Tactical Training 60", 500, 1, happy, true, false, 1080},
		{"Tactical Training 60", 500, 1, happy, false, true, 1440},
		{"Supply Line Disruption 95", 420, 1, ordinaryShip, true, false, 756},
		{"Supply Line Disruption 95", 420, 1, happy, false, false, 604},
		{"Supply Line Disruption 95", 420, 1, ordinaryShip, false, true, 1008},
		{"Operation Siren, corrosion 3", 300, 1, ordinaryShip, false, false, 360},
		{"Operation Siren, corrosion 3", 300, 1, happy, false, false, 432},
		{"Operation Siren, corrosion 3", 300, 1, ordinaryShip, true, true, 1080},
		{"Operation Siren, corrosion 5", 400, 1, ordinaryShip, false, false, 480},
	} {
		if got := shipBattleExp(expeditionTemplate{Exp: tc.exp}, tc.boost, scoreS, tc.ship, tc.flagship, tc.mvp); got != tc.want {
			t.Errorf("%s (flagship %v, MVP %v): %d, the game gave %d", tc.battle, tc.flagship, tc.mvp, got, tc.want)
		}
	}
}

// TestOracle_BattleExp_Commander: the commander EXP by the ships sortied, the
// rank and the level gap, row by row of the CN wiki (升级经验; the A and S
// rows are the EN one's too, Experience), its x2 rows being the event of
// double EXP; the capture's 65 is that of 3 ships. A daily raid gives 60 with
// an S to a fleet of any size (EN).
func TestOracle_BattleExp_Commander(t *testing.T) {
	const enemy = 50
	rows := []struct {
		name   string
		score  uint32
		level  uint32
		boost  float64
		listed []uint32 // 2 ships, 3...
	}{
		{"A", scoreA, enemy + 20, 1, []uint32{20, 27, 35, 42, 49, 57, 65, 72}},
		{"S", scoreS, enemy + 20, 1, []uint32{24, 32, 42, 51, 59, 69, 78, 87}},
		{"S, 21 levels over", scoreS, enemy + 21, 1, []uint32{12, 16, 21, 25, 29, 34, 39, 43}},
		{"S, 40 levels over", scoreS, enemy + 40, 1, []uint32{12, 16, 21, 25, 29, 34, 39, 43}},
		{"S, 41 levels over", scoreS, enemy + 41, 1, []uint32{2, 3, 4, 5, 5, 6, 7, 8}},
		{"A, double EXP", scoreA, enemy, 2, []uint32{40, 54, 70, 85, 99}},
		{"S, double EXP", scoreS, enemy, 2, []uint32{48, 65, 84, 102, 118}},
	}
	for _, row := range rows {
		for i, want := range row.listed {
			ships := uint32(i + 2)
			if got := playerBattleExpBase(enemy, row.score, battleExpOfFleet(ships), row.level, battleExp.playerGaps, row.boost); got != want {
				t.Errorf("%s, %d ships: %d, %d was expected", row.name, ships, got, want)
			}
		}
	}
	// half and a tenth of the rank's, not of the S rank's (EN, JP and 公式合集)
	for _, tc := range []struct{ score, level, want uint32 }{{scoreA, enemy + 21, 24}, {scoreA, enemy + 41, 4}, {scoreA - 1, enemy + 21, 19}} {
		if got := playerBattleExpBase(enemy, tc.score, battleExpOfFleet(6), tc.level, battleExp.playerGaps, 1); got != tc.want {
			t.Errorf("rank %d at level %d: %d, %d was expected", tc.score, tc.level, got, tc.want)
		}
	}
	if got := playerBattleExpBase(enemy, scoreS, battleExp.playerRaid, enemy, battleExp.playerGaps, 1); got != 60 {
		t.Errorf("a daily raid gives %d, 60 was expected", got)
	}
}

// TestEngine_BattleExp_DoubleEventOnce: a battle won with the new commanders'
// double EXP on (rookie_battle_exp) gives the ships and the commander twice
// what it gives without it, not four times.
func TestEngine_BattleExp_DoubleEventOnce(t *testing.T) {
	const act = 5347 // a buff activity (type 30) that brings buff 4
	old := activityConfigs[act]
	if old.Type != activityTypeBuff || old.ConfigID != 4 {
		t.Fatalf("%d: %+v, the client says type 30 with buff 4", act, old)
	}
	t.Cleanup(func() { activityConfigs[act] = old })
	closeRookieEvents(t)
	win := func(open bool) (uint32, uint32) {
		config, now := old, time.Now()
		config.Time = gamedata.Window{Start: now.Add(-2 * day), End: now.Add(-day)}
		if open {
			config.Time = gamedata.Window{Start: now.Add(-day), End: now.Add(day)}
		}
		activityConfigs[act] = config
		reply := battleWithPlan(t, false, true)
		return reply.GetShipExpList()[1].GetExp(), reply.GetPlayerExp()
	}
	ship, commander := win(false)
	doubled, commanderDoubled := win(true)
	expected := expeditionTemplates[chapterTemplates[102].bosses[0]].Exp
	if limit := uint32(math.Ceil(float64(expected) * 1.2 * 1.2)); ship == 0 || ship > limit {
		t.Errorf("1-2's boss gives a ship %d, its %d with an S and full morale is %d at most", ship, expected, limit)
	}
	for _, tc := range []struct {
		name          string
		plain, double uint32
	}{{"ship", ship, doubled}, {"commander", commander, commanderDoubled}} {
		if tc.plain == 0 || tc.double < 2*tc.plain || tc.double > 2*tc.plain+1 {
			t.Errorf("the %s: %d, and %d with double EXP", tc.name, tc.plain, tc.double)
		}
	}
}
