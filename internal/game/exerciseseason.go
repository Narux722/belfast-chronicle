package game

// The Exercises' new season for a client that plays through its start.
//
// The client asks for the season once, at login (LoadPlayerDataCommand;
// MilitaryExerciseMediator only when it has none), so what changes later has
// to be told. At the end of the season's activity it leaves itself without
// attempts (ActivityProxy: setSeasonOver) and the refill of that midnight
// gives the first five of the next (EXERCISE_COUNT_RECOVER_UP), the ones a
// season starts with [wiki EN, Exercise: "the attempts are reset back to
// 5/10"; wiki JP, 演習]. The rest it waits for: its page takes the new dates
// from the activity's update (MilitaryExerciseMediator, ACTIVITY_UPDATED of
// MILITARY_EXERCISE_ACTIVITY_ID), and the score, standing and rivals from
// SC_18005. Without them the page kept the last season's until the next login.
//
// Never captured. That the page listens to both is in the Lua; when the
// official server sends them isn't in any source: the midnight the season
// starts is inferred.

import (
	"context"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// exerciseSeasonTimes are the start and the last second of the season
// running at now, as the activity tells them (data1 and stop_time).
func exerciseSeasonTimes(now time.Time) (start, stop uint32) {
	season := periodStart(now, exerciseSeasonLength)
	return uint32(season.Unix()), uint32(season.Add(exerciseSeasonLength).Unix() - 1)
}

// pushExerciseSeason tells the client of the season that starts at day;
// nothing when none does.
func (game *Game) pushExerciseSeason(ctx context.Context, client *connection.Client, day time.Time) error {
	start, stop := exerciseSeasonTimes(day)
	if int64(start) != day.Unix() {
		return nil
	}
	for _, config := range openActivities(day) {
		if config.Type != activityTypeMilitaryExercise {
			continue
		}
		state, err := activityState(ctx, game.DB.Queries, client.CommanderID, config)
		if err != nil {
			return err
		}
		state.Data1 = start
		if err := client.Push(&protobuf.SC_11201{ActivityInfo: activityInfo(config, state, stop, nil)}); err != nil {
			return err
		}
	}
	push := &protobuf.SC_18005{}
	if err := game.DB.InTx(ctx, func(queries *db.Queries) error {
		state, err := loadExercise(ctx, queries, client.CommanderID, day)
		if err != nil {
			return err
		}
		standings, err := listExerciseStandings(ctx, queries, day)
		if err != nil {
			return err
		}
		if push.TargetList, err = game.rivalList(ctx, queries, &state, standings, false, day); err != nil {
			return err
		}
		push.Score, push.Rank = proto.Uint32(state.Score), proto.Uint32(standings.rank(client.CommanderID))
		return saveExercise(ctx, queries, state)
	}); err != nil {
		return err
	}
	return client.Push(push)
}
