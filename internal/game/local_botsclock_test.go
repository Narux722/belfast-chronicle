//go:build !core

package game

// The bots through what moves the server's time: "$ day" and a new season.

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
	"github.com/ggmolly/belfast/internal/region"
)

// clockAt sets the server's clock to UTC-1 moved shift seconds on, until the
// end of the test.
func clockAt(t *testing.T) func(shift int64) {
	t.Helper()
	zone := gamedata.Zone()
	previousBase, hadBase := region.BaseOffset()
	t.Cleanup(func() {
		region.SetZone(zone)
		if hadBase {
			region.SetBaseOffset(previousBase)
		} else {
			region.ClearBaseOffset()
		}
	})
	region.SetBaseOffset(-60)
	return func(shift int64) { region.SetZone(region.ShiftedZone(region.ClockName(-60), -60, shift)) }
}

// TestLocal_ExerciseLadder_NextDayGoesOn: the standings after "$ day" are
// those the same season has a day later, not another season's.
func TestLocal_ExerciseLadder_NextDayGoesOn(t *testing.T) {
	setClock := clockAt(t)
	setClock(0)
	census := testCensus(120)
	at := seasonStart().Add(5*24*time.Hour + 7*time.Hour)
	later := ladderRows(newLadder(census, exerciseLadderConfig{}), at.Add(24*time.Hour))
	l := newLadder(census, exerciseLadderConfig{})
	before := map[uint32]int64{}
	for _, row := range ladderRows(l, at) {
		before[row.ID] = row.Score
	}
	setClock(86400)
	after := ladderRows(l, at)
	for _, row := range after {
		if row.Score < before[row.ID] {
			t.Errorf("bot %d went from %d to %d", row.ID, before[row.ID], row.Score)
		}
	}
	if !slices.Equal(after, later) {
		t.Error("the standings after $ day are not those of a day later")
	}
}

// TestLocal_ExerciseLadder_SeasonsDiffer: two seasons in a row are not the
// same one played again.
func TestLocal_ExerciseLadder_SeasonsDiffer(t *testing.T) {
	l := newLadder(testCensus(120), exerciseLadderConfig{})
	at := seasonStart().Add(6 * 24 * time.Hour)
	if slices.Equal(ladderRows(l, at), ladderRows(l, at.Add(exerciseSeasonLength))) {
		t.Error("the next season has the same standings")
	}
}

// TestLocal_ExerciseUnusedAttempts_NextDay: after "$ day" the commander's
// season and the attempts that ran out in it go on together.
func TestLocal_ExerciseUnusedAttempts_NextDay(t *testing.T) {
	ctx := context.Background()
	clockAt(t)(0)
	on, clock := `{"enabled": true}`, `{"enabled": true, "utc_offset_minutes": -60, "display_utc_offset_minutes": -180}`
	withConfig(t, gmDayFile, &on, nil)
	withConfig(t, serverClockFileName, &clock, nil)
	old := exerciseUnusedAttempts
	exerciseUnusedAttempts = 2
	t.Cleanup(func() { exerciseUnusedAttempts = old })

	game := newGame(t)
	now := time.Now()
	cid := newTestCommander(t, game.DB, now).ID
	fight := func() db.CommanderExercise {
		t.Helper()
		var state db.CommanderExercise
		if err := game.DB.InTx(ctx, func(queries *db.Queries) error {
			var err error
			if state, err = loadExercise(ctx, queries, cid, time.Now()); err != nil {
				return err
			}
			gain, err := localExerciseDuel(newTx(ctx, queries, cid), state, true, 10, time.Now())
			if err != nil {
				return err
			}
			state.Score += gain
			return saveExercise(ctx, queries, state)
		}); err != nil {
			t.Fatal(err)
		}
		return state
	}
	unused := func() exerciseUnused {
		t.Helper()
		raw, err := game.DB.GetLocalSetting(ctx, exerciseUnusedKey)
		if err != nil {
			t.Fatal(err)
		}
		var all map[uint32]exerciseUnused
		if err := json.Unmarshal(raw, &all); err != nil {
			t.Fatal(err)
		}
		return all[cid]
	}
	before := fight()
	if unused().Season != before.Season {
		t.Fatalf("the attempts are counted for season %d, not %d", unused().Season, before.Season)
	}
	lastDay := periodStart(now, exerciseSeasonLength).Add(exerciseSeasonLength).Sub(now) <= 24*time.Hour
	client := fakeClient(cid)
	if handled, err := game.gmDayCommand(client, &protobuf.CS_11100{Cmd: proto.String(gmDayCmd)}); !handled || err != nil {
		t.Fatalf("$ day: handled %v, %v", handled, err)
	}
	if answer := firstOne[*protobuf.SC_11101](t, client, 11101); answer.GetResult() != 0 {
		t.Fatalf("$ day answered %d: %s", answer.GetResult(), answer.GetMsg())
	}
	state := fight()
	if state.Season == before.Season {
		t.Fatal("$ day didn't move the season's start")
	}
	if lastDay {
		if state.Score > before.Score {
			t.Errorf("a new season begins at %d", state.Score)
		}
		return
	}
	if state.Score < before.Score+10 {
		t.Errorf("after $ day the score went from %d to %d", before.Score, state.Score)
	}
	if got := unused(); got.Season != state.Season {
		t.Errorf("after $ day the attempts are of season %d, the commander of %d", got.Season, state.Season)
	}
}
