//go:build !core

package game

import (
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
)

// testCensus is a census of count bots without ships: bot n's fleets have
// powers spread from 2600 (the first) down to 500, a few points apart
// between the fleets of one bot.
func testCensus(count int) *census {
	out := &census{attackBonus: 60, byNumber: map[uint32]*censusBot{}}
	for i := range count {
		n := uint32(i + 1)
		base := 2600 - 2100*i/max(count-1, 1)
		bot := &censusBot{n: n, name: fmt.Sprintf("Bot %d", n), level: 100, activity: 100}
		for k := range 1 + i%3 {
			bot.fleets = append(bot.fleets, &censusFleet{id: n*10 + uint32(k), power: base - 40*k})
			bot.power += base - 40*k
		}
		bot.power /= len(bot.fleets)
		out.bots = append(out.bots, bot)
		out.byNumber[n] = bot
	}
	return out
}

// seasonStart is the start of the exercise season running at a fixed date.
func seasonStart() time.Time {
	return periodStart(time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC), exerciseSeasonLength)
}

func ladderRows(l *ladder, at time.Time) []db.ListExerciseStandingsRow {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.advance(at)
	return slices.Clone(l.rows)
}

// TestLocal_ExerciseLadder_SameSeasonEveryTime: the standings at a moment
// are the same whether the server looked every hour since the season began
// or only now, and whichever way the clock was moved to get there.
func TestLocal_ExerciseLadder_SameSeasonEveryTime(t *testing.T) {
	census := testCensus(120)
	start := seasonStart()
	at := start.Add(5*24*time.Hour + 7*time.Hour + 13*time.Minute)

	once := ladderRows(newLadder(census, exerciseLadderConfig{}), at)
	hourly := newLadder(census, exerciseLadderConfig{})
	for now := start; now.Before(at); now = now.Add(time.Hour) {
		ladderRows(hourly, now)
	}
	if got := ladderRows(hourly, at); !slices.Equal(got, once) {
		t.Fatal("looking every hour gives other standings than looking once")
	}
	back := newLadder(census, exerciseLadderConfig{})
	ladderRows(back, start.Add(9*24*time.Hour))
	if got := ladderRows(back, at); !slices.Equal(got, once) {
		t.Fatal("after the clock went back the standings are not those of that moment")
	}
	if once[0].Score == 0 {
		t.Fatal("five days into the season the best bot has no score")
	}
}

// TestLocal_ExerciseLadder_ScoresOnlyRise: through a whole season no bot's
// score goes down, and the season after starts from zero.
func TestLocal_ExerciseLadder_ScoresOnlyRise(t *testing.T) {
	census := testCensus(80)
	l := newLadder(census, exerciseLadderConfig{})
	start := seasonStart()
	before := map[uint32]int64{}
	for now := start; now.Before(start.Add(exerciseSeasonLength)); now = now.Add(3 * time.Hour) {
		for _, row := range ladderRows(l, now) {
			if row.Score < before[row.ID] {
				t.Fatalf("%s: bot %d went from %d to %d", now.Format(time.DateTime), row.ID, before[row.ID], row.Score)
			}
			before[row.ID] = row.Score
		}
	}
	rows := ladderRows(l, start.Add(exerciseSeasonLength))
	for _, row := range rows {
		if row.Score != 0 && row.Score >= before[row.ID] {
			t.Fatalf("the new season begins with bot %d at %d (it ended the last one at %d)", row.ID, row.Score, before[row.ID])
		}
	}
	if top := rows[0]; top.Score > 300 {
		t.Fatalf("the first moment of a season the best bot has %d", top.Score)
	}
}

// TestLocal_ExerciseLadder_StrongestOnTop: the standings follow the fleets'
// power from the season's first days, the strongest bots at the top, and a
// season ends with every rank's score reached by some bot.
func TestLocal_ExerciseLadder_StrongestOnTop(t *testing.T) {
	census := testCensus(300)
	l := newLadder(census, exerciseLadderConfig{})
	start := seasonStart()
	for _, day := range []int{2, 4, 14} {
		rows := ladderRows(l, start.Add(time.Duration(day)*24*time.Hour-time.Minute))
		// bot n's number is its place by power: among the first tenth of
		// the standings, how many are of the strongest fifth
		top := 0
		for _, row := range rows[:30] {
			if row.ID-censusRivalID(0) <= 60 {
				top++
			}
		}
		if top < 27 {
			t.Errorf("day %d: only %d of the first 30 standings are among the 60 strongest bots", day, top)
		}
	}
	rows := ladderRows(l, start.Add(exerciseSeasonLength-time.Minute))
	for _, rank := range arenaRanks {
		if uint32(rows[0].Score) < rank.Point {
			t.Errorf("no bot ends the season with the %d points of rank %d (the best has %d)", rank.Point, rank.ID, rows[0].Score)
		}
	}
	if last := rows[len(rows)-1].Score; last > 200 {
		t.Errorf("the weakest bot ends the season at %d: the ladder has no bottom", last)
	}
}

// TestLocal_ExerciseLadder_BotsLoseAndMove: bots lose fights (a refill can
// add nothing, and with luck alone two bots of the same power end apart),
// and the standings change from one day to the next.
func TestLocal_ExerciseLadder_BotsLoseAndMove(t *testing.T) {
	census := testCensus(200)
	luck := 1.0
	l := newLadder(census, exerciseLadderConfig{Luck: &luck})
	start := seasonStart()
	ladderRows(l, start.Add(time.Hour))
	l.mu.Lock()
	nothing := 0
	for _, event := range l.events {
		if event.gain == 0 {
			nothing++
		}
	}
	l.mu.Unlock()
	if nothing == 0 {
		t.Error("in the first refill every bot scored: none lost its five fights")
	}
	place := func(rows []db.ListExerciseStandingsRow) map[uint32]int {
		at := map[uint32]int{}
		for i, row := range rows {
			at[row.ID] = i
		}
		return at
	}
	day5, day6 := place(ladderRows(l, start.Add(5*24*time.Hour))), place(ladderRows(l, start.Add(6*24*time.Hour)))
	moved := 0.0
	for id, at := range day5 {
		moved += math.Abs(float64(day6[id] - at))
	}
	if mean := moved / float64(len(day5)); mean < 1 {
		t.Errorf("from day 5 to day 6 a bot moves %.2f places on average: the standings stand still", mean)
	}
}

// TestLocal_ExerciseLadder_FleetChangesWithTheRefill: a bot with several
// fleets shows another at each refill and the same one within a refill.
func TestLocal_ExerciseLadder_FleetChangesWithTheRefill(t *testing.T) {
	census := testCensus(9)
	bot := census.byNumber[3] // three fleets
	if len(bot.fleets) != 3 {
		t.Fatalf("the test bot has %d fleets", len(bot.fleets))
	}
	seen := map[uint32]bool{}
	for w := range 6 {
		fleet := bot.fleetAt(w)
		if w > 0 && fleet == bot.fleetAt(w-1) {
			t.Fatalf("refill %d shows the same fleet as the one before", w)
		}
		seen[fleet.id] = true
	}
	if len(seen) != 3 {
		t.Fatalf("in six refills the bot showed %d of its 3 fleets", len(seen))
	}
}

// TestLocal_ExerciseLadder_CommanderStartsBelow: a commander stands below
// the bots it ties with (a season begins at the bottom, its rivals the
// weakest), and among the bots the stronger come first.
func TestLocal_ExerciseLadder_CommanderStartsBelow(t *testing.T) {
	census := testCensus(40)
	exerciseLadder.Store(newLadder(census, exerciseLadderConfig{}))
	t.Cleanup(func() { exerciseLadder.Store(nil) })
	rows := exerciseLadderRows(serverNow())
	lowest := rows[len(rows)-1].Score
	merged := withExerciseBots(exerciseStandings{{ID: 1, Name: "Tester", Level: 10, Score: lowest}})
	// the bots of exercise_bots.json's own list keep a fixed score, which the ladder's
	// last one is above of on some days of the season: only the ladder's are looked at
	for _, row := range merged[merged.rank(1):] {
		if isLadderBot(row.ID) {
			t.Fatalf("the commander tied with the last bot stands above %d", row.ID)
		}
	}
	for i := 1; i < len(rows); i++ {
		if rows[i].Score == rows[i-1].Score && census.byNumber[rows[i].ID-censusRivalID(0)].power > census.byNumber[rows[i-1].ID-censusRivalID(0)].power {
			t.Fatalf("of two bots at %d the weaker stands first", rows[i].Score)
		}
	}
	if !isLadderBot(rows[0].ID) || isLadderBot(1) {
		t.Fatal("isLadderBot doesn't tell a census bot from a commander")
	}
}

// TestLocal_ExercisePlayerGain: player_gain multiplies what a commander's
// win adds; a win that added something still adds at least 1.
func TestLocal_ExercisePlayerGain(t *testing.T) {
	old := exercisePlayerGain
	t.Cleanup(func() { exercisePlayerGain = old })
	for _, c := range []struct {
		factor    float64
		gain, out uint32
	}{{1, 13, 13}, {2, 13, 26}, {1.5, 11, 17}, {0.01, 20, 1}, {2, 0, 0}} {
		exercisePlayerGain = c.factor
		if got := localPlayerGain(c.gain); got != c.out {
			t.Errorf("x%g of %d is %d, not %d", c.factor, c.gain, got, c.out)
		}
	}
}

// TestLocal_ExerciseUnusedAttempts: the attempts a refill finds no room for
// are kept for the season, and a win takes up to unused_attempts of them,
// each worth as much as the win; a defeat takes none; a commander that
// spends every attempt gets what the formula gives; a new season starts the
// count over.
func TestLocal_ExerciseUnusedAttempts(t *testing.T) {
	store := newBase(t)
	old := exerciseUnusedAttempts
	exerciseUnusedAttempts = 2
	t.Cleanup(func() { exerciseUnusedAttempts = old })
	season := seasonStart()
	duel := func(at time.Time, start time.Time, left uint32, win bool, gain uint32) uint32 {
		t.Helper()
		var got uint32
		err := store.InTx(t.Context(), func(queries *db.Queries) error {
			var err error
			got, err = localExerciseDuel(newTx(t.Context(), queries, 1), db.CommanderExercise{CommanderID: 1, Season: start.Unix(), FightCount: left}, win, gain, at)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	// the season starts with 5 attempts; the refills of 12:00 and 18:00 find
	// room for 5 more and none for the other 5: at 19:00, 5 ran out
	at := season.Add(19 * time.Hour)
	if got := duel(at, season, 9, true, 10); got != 30 {
		t.Fatalf("the first win, with 5 attempts run out, adds %d instead of 10 x (1 + 2)", got)
	}
	if got := duel(at, season, 8, false, 0); got != 0 {
		t.Fatalf("a defeat adds %d", got)
	}
	if got := duel(at, season, 7, true, 10); got != 30 {
		t.Fatalf("the second win adds %d: 3 attempts were left to take", got)
	}
	if got := duel(at, season, 6, true, 10); got != 20 {
		t.Fatalf("the third win adds %d: 1 attempt was left to take", got)
	}
	if got := duel(at, season, 5, true, 10); got != 10 {
		t.Fatalf("with none left a win adds %d", got)
	}
	// the midnight refill finds 5 attempts: room for all, nothing runs out
	if got := duel(season.Add(25*time.Hour), season, 9, true, 10); got != 10 {
		t.Fatalf("after a refill with room for it a win adds %d", got)
	}
	// 9 left, then two refills: 1 fits of the first, none of the second
	if got := duel(season.Add(43*time.Hour), season, 9, true, 10); got != 30 {
		t.Fatalf("after two refills on 9 attempts a win adds %d", got)
	}
	next := season.Add(exerciseSeasonLength)
	if got := duel(next.Add(time.Hour), next, 4, true, 10); got != 10 {
		t.Fatalf("the first win of a new season adds %d: nothing of the last one is kept", got)
	}
}
