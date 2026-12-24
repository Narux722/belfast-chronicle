//go:build !core

package game

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestLocal_Poll2021_BallotsAndVotes: in the rotation with the poll of 2021, the bosses
// of the campaign give the Support Points of its page, each step of the page gives ten
// ballots to the vote and not to the bag, and a vote is cast and shown in the ranking.
// The client no longer has that poll's stage.
func TestLocal_Poll2021_BallotsAndVotes(t *testing.T) {
	const page, vote, stage, points = 1049, 1040, 20, 1001
	openRotation(t, "r05")
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	config, open := openActivity(vote, time.Now())
	if _, paged := openActivity(page, time.Now()); !open || !paged {
		t.Fatal("r05 has no poll")
	}
	given := uint32(0)
	for _, drop := range eventPTTableDrops(1401000, 1, time.Now()) {
		if drop.GetType() == dropTypeResource && drop.GetId() == points {
			given += drop.GetNumber()
		}
	}
	if given != 1150 {
		t.Errorf("the boss of 14-1 gives %d Support Points, want 1150", given)
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops([]*protobuf.DROPINFO{dropInfo(dropTypeResource, points, 25000)})
	})
	for _, target := range eventPages().pts[page].Target {
		if result := operate(t, game, c.ID, pageClaim(page, 1, target, 0)).GetResult(); result != 0 {
			t.Fatalf("step %d: %d", target, result)
		}
	}
	state := func() (now db.CommanderActivity) {
		inTx(t, game, c.ID, func(tx *Tx) (err error) {
			now, err = activityState(tx.ctx, tx.Queries, c.ID, config)
			return err
		})
		return now
	}
	if got := state().Data1; got != 450 {
		t.Fatalf("%d ballots, want 450", got)
	}
	round := voteRounds()[stage] // the rotation opens it (TestLocal_Rotation_VoteInItsWindow)
	voting := round
	voting.TimeVote = gamedata.Window{Always: true}
	voteRounds()[stage] = voting
	t.Cleanup(func() { voteRounds()[stage] = round })
	candidate := voteRankings[stage][7]
	cast := pageClaim(vote, 1, stage, candidate)
	cast.Arg3 = proto.Uint32(30)
	if result := operate(t, game, c.ID, cast).GetResult(); result != 0 {
		t.Fatalf("vote: %d", result)
	}
	ranking, err := voteRanking(t.Context(), game.DB.Queries, c.ID, stage)
	if err != nil {
		t.Fatal(err)
	}
	if after := state(); after.Data1 != 420 || after.Data2 != 30 || len(ranking) < 300 || ranking[0].GetKey() != candidate || ranking[0].GetValue1() != 30 {
		t.Errorf("%d ballots left, %d cast, %d candidates, the first %v", after.Data1, after.Data2, len(ranking), ranking[:1])
	}
}

// TestLocal_AzurAnthem_MissionOfItsEffects: "Win 60 battles while in "Eyes on Me!" Mode"
// counts a win with any of the three effects of its maps.
func TestLocal_AzurAnthem_MissionOfItsEffects(t *testing.T) {
	const mission = 16823
	openRotation(t, "r05")
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	if _, err := acceptTasks(t.Context(), game.DB.Queries, c.ID, []uint32{mission}, uint32(time.Now().Unix())); err != nil {
		t.Fatal(err)
	}
	for _, effect := range []uint32{8765, 8767, 8769, 8761} {
		inTx(t, game, c.ID, func(tx *Tx) error {
			tx.event(TaskEvent{SubType: taskSubBuffWin, Target: effect, Count: 1})
			return nil
		})
	}
	task, err := game.DB.GetTask(t.Context(), db.GetTaskParams{CommanderID: c.ID, TaskID: mission})
	if err != nil || task.Progress != 3 {
		t.Errorf("progress %d (%v), want 3", task.Progress, err)
	}
}
