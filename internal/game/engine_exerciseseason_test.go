package game

import (
	"context"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Exercise_SeasonWhilePlaying: a client that plays through the
// start of a season is told its dates (SC_11201 of the activity, which the
// page listens to) and its score, standing and rivals (SC_18005): it asks for
// them at login only, and kept the last season's until then. The attempts
// aren't told: it leaves itself at 0 at the end of the season and adds the
// midnight's five, the ones the server starts the season with. A day no
// season starts brings nothing.
func TestEngine_Exercise_SeasonWhilePlaying(t *testing.T) {
	game := newGame(t)
	ctx := context.Background()
	commander := newTestCommander(t, game.DB, time.Now())
	for range 6 {
		newTestCommander(t, game.DB, time.Now())
	}
	season := periodStart(time.Now(), exerciseSeasonLength)
	next := season.Add(exerciseSeasonLength)
	if err := game.DB.InTx(ctx, func(queries *db.Queries) error {
		state, err := loadExercise(ctx, queries, commander.ID, season.Add(time.Hour))
		if err != nil {
			return err
		}
		state.Score, state.FightCount = 300, 9
		return saveExercise(ctx, queries, state)
	}); err != nil {
		t.Fatal(err)
	}
	told := func(day time.Time) (activity *protobuf.ACTIVITYINFO, standing *protobuf.SC_18005) {
		client := fakeClient(commander.ID)
		if err := game.newDay(client, day); err != nil {
			t.Fatal(err)
		}
		for _, packet := range sentPackets(t, client) {
			switch msg := packet.Msg.(type) {
			case *protobuf.SC_11201:
				if activityConfigs[msg.GetActivityInfo().GetId()].Type == activityTypeMilitaryExercise {
					activity = msg.GetActivityInfo()
				}
			case *protobuf.SC_18005:
				standing = msg
			}
		}
		return activity, standing
	}
	if activity, standing := told(season.Add(week)); activity != nil || standing != nil {
		t.Errorf("the Monday in the middle of a season tells %v and %v", activity, standing)
	}
	activity, standing := told(next)
	if activity == nil || standing == nil {
		t.Fatalf("the new season tells %v and %v; its dates and its standing were expected", activity, standing)
	}
	if got, want := int64(activity.GetData1()), next.Unix(); got != want {
		t.Errorf("the season starts at %d, %d was expected", got, want)
	}
	if got, want := int64(activity.GetStopTime()), next.Add(exerciseSeasonLength).Unix()-1; got != want {
		t.Errorf("the season ends at %d, %d was expected", got, want)
	}
	if standing.GetScore() != 0 || standing.GetRank() == 0 || len(standing.GetTargetList()) == 0 {
		t.Errorf("the new season begins with score %d, place %d and %d rivals", standing.GetScore(), standing.GetRank(), len(standing.GetTargetList()))
	}
	// what was told is what the next login says, attempts included
	if err := game.DB.InTx(ctx, func(queries *db.Queries) error {
		state, err := loadExercise(ctx, queries, commander.ID, next.Add(time.Minute))
		if err != nil {
			return err
		}
		if state.Score != 0 || state.FightCount != exerciseRefillCount || len(state.Rivals) != len(standing.GetTargetList()) {
			t.Errorf("the next login says score %d, %d attempts, %d rivals", state.Score, state.FightCount, len(state.Rivals))
			return nil
		}
		for i, rival := range standing.GetTargetList() {
			if state.Rivals[i] != rival.GetId() {
				t.Errorf("rival %d told is %d, the next login says %d", i, rival.GetId(), state.Rivals[i])
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
