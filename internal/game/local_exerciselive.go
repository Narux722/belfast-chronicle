//go:build !core

package game

// The exercise page of a commander playing, kept up with the census's ladder.
//
// The client asks for its season (score, standing and rivals) once, at login,
// and gets it again after an exercise of its own or with new opponents: the
// bots' standings move all day, and a session left open would show the ones
// it began with. SC_18005, what the server sends after an exercise, is what
// brings the page up to date: it goes out on its own when the commander's
// standing or one of its rivals has changed since the last look. The rivals
// stay the same ones: only an exercise or the player draws others, so one
// being fought is still there when the fight ends.

import (
	"bytes"
	"context"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
	"github.com/ggmolly/belfast/internal/protocol"
)

// exerciseLiveEvery is how often a playing commander's standing is looked at.
var exerciseLiveEvery = time.Minute

// exerciseWatch is a client whose exercise page is kept up to date.
type exerciseWatch struct {
	mu     sync.Mutex
	timer  *time.Timer
	closed bool
	last   []byte // the last season sent, only touched from the client's queue
}

// exerciseWatches are the clients watched, by client.
var exerciseWatches sync.Map

// localWatchExercise keeps the page of a commander that was just sent its
// season up to date until its connection closes (exerciseInfoSentExt).
// Without the ladder nothing moves and nobody is watched.
func localWatchExercise(game *Game, client *connection.Client, sent *protobuf.SC_18002) {
	if exerciseLadder.Load() == nil {
		return
	}
	last := exerciseLiveKey(sent.GetScore(), sent.GetRank(), sent.GetTargetList())
	watch := &exerciseWatch{last: last}
	if known, ok := exerciseWatches.LoadOrStore(client, watch); ok {
		known.(*exerciseWatch).last = last
		return
	}
	game.scheduleExerciseLook(client, watch)
	client.OnClose(func() {
		exerciseWatches.Delete(client)
		watch.mu.Lock()
		defer watch.mu.Unlock()
		watch.closed = true
		if watch.timer != nil {
			watch.timer.Stop()
		}
	})
}

// exerciseLiveKey is what the page shows, to tell whether it changed.
func exerciseLiveKey(score, rank uint32, rivals []*protobuf.TARGETINFO) []byte {
	key, err := proto.MarshalOptions{Deterministic: true}.Marshal(protocol.FillRequired(&protobuf.SC_18005{Score: proto.Uint32(score), Rank: proto.Uint32(rank), TargetList: rivals}))
	if err != nil {
		return []byte(err.Error()) // never equal to a season's: the next look sends it
	}
	return key
}

func (game *Game) scheduleExerciseLook(client *connection.Client, watch *exerciseWatch) {
	watch.mu.Lock()
	defer watch.mu.Unlock()
	if watch.closed {
		return
	}
	watch.timer = time.AfterFunc(exerciseLiveEvery, func() {
		err := client.Run(func(client *connection.Client) error {
			return game.pushExerciseStandings(client, watch, time.Now())
		})
		if err == nil {
			game.scheduleExerciseLook(client, watch)
		}
	})
}

// pushExerciseStandings sends the commander its standing and its rivals as
// they are at now, when they changed since the last time. Nothing is stored:
// a commander without rivals (a season that just began) gets them drawn when
// it asks for its season or fights.
func (game *Game) pushExerciseStandings(client *connection.Client, watch *exerciseWatch, now time.Time) error {
	ctx := context.Background()
	var push *protobuf.SC_18005
	err := game.DB.InTx(ctx, func(queries *db.Queries) error {
		state, err := loadExercise(ctx, queries, client.CommanderID, now)
		if err != nil || len(state.Rivals) == 0 {
			return err
		}
		standings, err := listExerciseStandings(ctx, queries, now)
		if err != nil {
			return err
		}
		rivals, err := game.rivalList(ctx, queries, &state, standings, false, now)
		if err != nil {
			return err
		}
		push = &protobuf.SC_18005{
			Score:      proto.Uint32(state.Score),
			Rank:       proto.Uint32(standings.rank(client.CommanderID)),
			TargetList: rivals,
		}
		return nil
	})
	if err != nil || push == nil {
		return err
	}
	key := exerciseLiveKey(push.GetScore(), push.GetRank(), push.GetTargetList())
	if bytes.Equal(key, watch.last) {
		return nil
	}
	watch.last = key
	return client.Push(push)
}
