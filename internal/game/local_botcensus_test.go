//go:build !core

package game

import (
	"cmp"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/logger"
)

// shippedCensus reads the census the server folder ships, with the tables
// of the test, and fails on anything it leaves out.
func shippedCensus(t *testing.T) *census {
	t.Helper()
	seq := lastLog()
	if err := resetBotCensus(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resetBotCensus() })
	census := botCensus()
	if census == nil {
		t.Fatalf("no usable %s", botCensusFile)
	}
	for _, event := range logger.Recent(seq) {
		if event.Level == logger.LOG_LEVEL_WARN && (strings.Contains(event.Message, botCensusFile) || strings.Contains(event.Message, exerciseBotsFile)) {
			t.Errorf("the census leaves something out: %s", event.Message)
		}
	}
	return census
}

// TestLocal_Census_ShippedFileLoadsWhole: every fleet, ship, piece of gear
// and bot of the shipped census is one the tables have; a bot has a set of
// fleets to switch between; the home guild's seats are each taken once.
func TestLocal_Census_ShippedFileLoadsWhole(t *testing.T) {
	census := shippedCensus(t)
	if len(census.bots) < 250 {
		t.Fatalf("the census has %d bots", len(census.bots))
	}
	several := 0
	for _, bot := range census.bots {
		if len(bot.fleets) >= 2 {
			several++
		}
	}
	if several*10 < len(census.bots)*9 {
		t.Errorf("only %d of %d bots have two fleets or more to switch between", several, len(census.bots))
	}
	for _, fleet := range census.fleets {
		if len(fleet.vanguard) == 0 || len(fleet.vanguard) > teamShipMax || len(fleet.main) == 0 || len(fleet.main) > teamShipMax {
			t.Errorf("fleet %d has %d vanguard and %d main ships", fleet.id, len(fleet.vanguard), len(fleet.main))
		}
	}
	seats := census.homeBots()
	if len(seats) == 0 {
		t.Fatal("no bot has a seat in the home guild")
	}
	for seat := uint32(1); seat <= uint32(len(seats)); seat++ {
		if seats[seat] == nil {
			t.Errorf("the home guild has %d seated bots, but none at seat %d", len(seats), seat)
		}
	}
	names := map[string]bool{}
	for _, bot := range census.bots {
		if len(bot.name) > 14 || names[strings.ToLower(bot.name)] {
			t.Errorf("bot %d's name %q is too long or another bot's", bot.n, bot.name)
		}
		names[strings.ToLower(bot.name)] = true
	}
}

// TestLocal_Census_ShipsComeAsBuilt: a census ship comes with what its line
// says: its gear in its slots, its skills at their level, its augment, its
// retrofit's nodes when its template is a retrofit's, a research ship
// developed; and each bot gets ship ids of its own.
func TestLocal_Census_ShipsComeAsBuilt(t *testing.T) {
	census := shippedCensus(t)
	augments, retrofits, research, gear := 0, 0, 0, 0
	for _, fleet := range census.fleets {
		for _, ship := range slices.Concat(fleet.main, fleet.vanguard) {
			if ship.GetSpweapon() != nil {
				augments++
			}
			if len(ship.GetTransformList()) > 0 {
				retrofits++
			}
			if template := ownableShips[ship.GetTemplateId()]; template.blueprint {
				research++
				if len(ship.GetStrengthList()) != 1 || ship.GetStrengthList()[0].GetId() == 0 {
					t.Errorf("fleet %d: research ship %d is not developed", fleet.id, ship.GetTemplateId())
				}
			}
			for _, slot := range ship.GetEquipInfoList() {
				if slot.GetId() != 0 {
					gear++
				}
			}
			if len(ship.GetSkillIdList()) == 0 && len(ownableShips[ship.GetTemplateId()].Skills) > 0 {
				t.Errorf("fleet %d: ship %d has no skills", fleet.id, ship.GetTemplateId())
			}
		}
	}
	if augments == 0 || retrofits == 0 || research == 0 || gear == 0 {
		t.Errorf("the census has %d augments, %d retrofitted ships, %d research ships and %d pieces of gear", augments, retrofits, research, gear)
	}
	one, other := census.bots[0], census.bots[1]
	seen := map[uint32]bool{}
	for _, bot := range []*censusBot{one, other} {
		vanguard, main := bot.fleets[0].shipsFor(censusRivalOffset + bot.n)
		for _, ship := range slices.Concat(vanguard, main) {
			if seen[ship.GetId()] || ship.GetId() < exerciseBotShipBase || ship.GetId() >= guildBotShipBase {
				t.Errorf("bot %d's ship id %d is another's or out of the bots' range", bot.n, ship.GetId())
			}
			seen[ship.GetId()] = true
		}
	}
}

// TestLocal_Census_BotsAsRivals: with the census on, its bots are in the
// standings, the commander's rivals are bots near it, and a bot's card has
// its fleet of the moment.
func TestLocal_Census_BotsAsRivals(t *testing.T) {
	shippedCensus(t)
	if err := withConfig(t, exerciseBotsFile, text(`{"enabled": true, "census": true, "rival_pool": 12, "player_gain": 2, "bots": []}`), loadExerciseBots); err != nil {
		t.Fatal(err)
	}
	ladder := exerciseLadder.Load()
	if ladder == nil {
		t.Fatal("census: true left no ladder")
	}
	now := serverNow()
	standings := withExerciseBots(exerciseStandings{{ID: 1, Name: "Tester", Level: 30, Score: 0}})
	if len(standings) != len(ladder.bots)+1 {
		t.Fatalf("%d standings for %d bots and a commander", len(standings), len(ladder.bots))
	}
	if !slices.IsSortedFunc(standings, func(a, b db.ListExerciseStandingsRow) int { return cmp.Compare(b.Score, a.Score) }) {
		t.Fatal("the standings are not in order of score")
	}
	top := standings[0]
	info, levels, ok := localBotTarget(standings, top.ID)
	if !ok || info.GetName() != top.Name || info.GetRank() != 1 || uint32(top.Score) != info.GetScore() {
		t.Fatalf("the first standing's card: %v %q rank %d score %d (standing: %q, %d)", ok, info.GetName(), info.GetRank(), info.GetScore(), top.Name, top.Score)
	}
	if len(info.GetMainShipList()) == 0 || len(info.GetVanguardShipList()) == 0 || levels == 0 {
		t.Fatal("the card has no fleet")
	}
	if _, ok := localBotArenaRank(top); !ok {
		t.Fatal("the leaderboard has no row for a census bot")
	}
	if got := localPlayerGain(10); got != 20 {
		t.Fatalf("with player_gain 2 a win worth 10 adds %d", got)
	}
	// the card is the same within a refill
	again, _, _ := localBotTarget(standings, top.ID)
	if again.GetMainShipList()[0].GetTemplateId() != info.GetMainShipList()[0].GetTemplateId() {
		t.Fatal("two looks in the same refill show two fleets")
	}
	_ = now
}

// TestLocal_ExerciseLadder_SeasonReport prints what a season of the shipped
// census looks like, and where commanders of three strengths and three
// habits end it (BELFAST_LADDER_REPORT=1; it checks nothing).
func TestLocal_ExerciseLadder_SeasonReport(t *testing.T) {
	if os.Getenv("BELFAST_LADDER_REPORT") == "" {
		t.Skip("a report, with BELFAST_LADDER_REPORT=1")
	}
	census := shippedCensus(t)
	for _, luck := range []float64{0.4, 0.7, 1} {
		t.Logf("=== luck %.1f, a win x2 ===\n%s", luck, seasonReport(census, exerciseLadderConfig{Luck: &luck}, 2, 0))
	}
	luck := 0.7
	t.Logf("=== luck 0.7, a win x1 ===\n%s", seasonReport(census, exerciseLadderConfig{Luck: &luck}, 1, 0))
	t.Logf("=== luck 0.7, a win x1 and up to 2 attempts that ran out ===\n%s", seasonReport(census, exerciseLadderConfig{Luck: &luck}, 1, 2))
	t.Logf("=== luck 0.7, a win x1 and up to 3 attempts that ran out ===\n%s", seasonReport(census, exerciseLadderConfig{Luck: &luck}, 1, 3))
}

// seasonReport plays a season of the census and tells its shape; the
// commanders of reference take the best of their four rivals (a win's worth
// times its chance) and add gain times what the formula gives; with unused, a
// win is also worth up to that many of the attempts that ran out unused.
func seasonReport(census *census, config exerciseLadderConfig, gain float64, unused uint32) string {
	var out strings.Builder
	l := newLadder(census, config)
	start := seasonStart()
	n := len(census.bots)
	byPower := slices.Clone(census.bots)
	slices.SortStableFunc(byPower, func(a, b *censusBot) int { return cmp.Compare(b.power, a.power) })
	powerPlace := map[uint32]int{}
	for i, bot := range byPower {
		powerPlace[bot.n] = i
	}
	type commander struct {
		name            string
		power           int
		perDay, visits  int
		score, stock    uint32
		lost            uint32
		fights, won     int
		fair            int
		day7, day7Place uint32
	}
	var commanders []*commander
	for _, share := range []float64{0.5, 0.8, 0.95} {
		place := int(float64(n) * (1 - share))
		for _, habit := range []struct{ perDay, visits int }{{5, 1}, {10, 1}, {15, 3}} {
			commanders = append(commanders, &commander{
				name: fmt.Sprintf("P%.0f %d/day", share*100, habit.perDay), power: byPower[place].power,
				perDay: habit.perDay, visits: habit.visits, fair: place + 1,
			})
		}
	}
	random := rand.New(rand.NewPCG(1, 2))
	spearman := func(rows []db.ListExerciseStandingsRow) float64 {
		sum := 0.0
		for place, row := range rows {
			d := float64(place - powerPlace[row.ID-censusRivalID(0)])
			sum += d * d
		}
		return 1 - 6*sum/float64(n*(n*n-1))
	}
	before := map[uint32]int{}
	window := 0
	for at := start; at.Before(start.Add(exerciseSeasonLength)); at = nextExerciseReset(at) {
		// the commanders play at the end of the refill, against its standings
		end := nextExerciseReset(at).Add(-time.Minute)
		rows := ladderRows(l, end)
		for _, c := range commanders {
			c.lost += c.stock + exerciseRefillCount - min(c.stock+exerciseRefillCount, exerciseFightCount)
			c.stock = min(c.stock+exerciseRefillCount, exerciseFightCount)
			if window%3 >= c.visits {
				continue
			}
			for range (c.perDay + c.visits - 1) / c.visits {
				if c.stock == 0 {
					break
				}
				place, _ := slices.BinarySearchFunc(rows, int64(c.score), func(row db.ListExerciseStandingsRow, score int64) int {
					if row.Score >= score {
						return -1
					}
					return 1
				})
				var pool []db.ListExerciseStandingsRow
				for i := place - 1; i >= 0 && len(pool) < exerciseRivalPool; i-- {
					pool = append(pool, rows[i])
				}
				for i := place; i < len(rows) && len(pool) < exerciseRivalPool; i++ {
					pool = append(pool, rows[i])
				}
				random.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
				pool = pool[:min(len(pool), exerciseRivals)]
				held := militaryRank(c.score, uint32(place+1))
				best, bestWorth, bestChance := db.ListExerciseStandingsRow{}, -1.0, 0.0
				for _, rival := range pool {
					power := census.byNumber[rival.ID-censusRivalID(0)].fleetAt(window).power
					chance := 1 / (1 + math.Pow(10, float64(power-c.power-census.attackBonus)/400))
					if worth := chance * float64(exerciseGain(held.KValue, c.score, uint32(rival.Score))); worth > bestWorth {
						best, bestWorth, bestChance = rival, worth, chance
					}
				}
				c.stock--
				c.fights++
				if random.Float64() < bestChance {
					c.won++
					extra := min(c.lost, unused)
					c.lost -= extra
					c.score += max(uint32(math.Round(float64(exerciseGain(held.KValue, c.score, uint32(best.Score)))*gain*float64(1+extra))), 1)
				}
			}
		}
		window++
		if window%3 != 0 {
			continue
		}
		day := window / 3
		moved := 0.0
		for place, row := range rows {
			if at, ok := before[row.ID]; ok {
				moved += math.Abs(float64(place - at))
			}
			before[row.ID] = place
		}
		apex := 0
		for _, row := range rows[:n/7] {
			if powerPlace[row.ID-censusRivalID(0)] < n/10 {
				apex++
			}
		}
		if day == 7 {
			for _, c := range commanders {
				c.day7 = c.score
				place, _ := slices.BinarySearchFunc(rows, int64(c.score), func(row db.ListExerciseStandingsRow, score int64) int {
					if row.Score >= score {
						return -1
					}
					return 1
				})
				c.day7Place = uint32(place + 1)
			}
		}
		if day == 1 || day == 2 || day == 4 || day == 7 || day == 14 {
			fmt.Fprintf(&out, "day %2d: first %4d, 10th %4d, 100th %4d, median %4d, last %3d; order by power %.3f; strongest tenth in the first seventh %3.0f%%; %4.1f places moved a day\n",
				day, rows[0].Score, rows[9].Score, rows[min(99, n-1)].Score, rows[n/2].Score, rows[n-1].Score, spearman(rows), 100*float64(apex)/float64(n/10), moved/float64(n))
		}
	}
	rows := ladderRows(l, start.Add(exerciseSeasonLength-time.Minute))
	ranks := map[uint32]int{}
	for place, row := range rows {
		ranks[militaryRank(uint32(row.Score), uint32(place+1)).ID]++
	}
	out.WriteString("bots by rank at the end:")
	for _, rank := range arenaRanks {
		fmt.Fprintf(&out, " %d:%d", rank.ID, ranks[rank.ID])
	}
	out.WriteString("\n")
	for _, c := range commanders {
		place, _ := slices.BinarySearchFunc(rows, int64(c.score), func(row db.ListExerciseStandingsRow, score int64) int {
			if row.Score >= score {
				return -1
			}
			return 1
		})
		fmt.Fprintf(&out, "  %-11s ends at %4d, standing %3d (by fleet: %3d), rank %2d; %3d fights, won %2.0f%%; day 7: %4d, standing %3d\n",
			c.name, c.score, place+1, c.fair, militaryRank(c.score, uint32(place+1)).ID, c.fights, 100*float64(c.won)/float64(max(c.fights, 1)), c.day7, c.day7Place)
	}
	return out.String()
}
