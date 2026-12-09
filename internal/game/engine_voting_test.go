package game

// Voting in the popularity election (type 19).

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestOracle_Vote: the ballots (virtual 2) add to the open page's data1 and
// the round's (ticket_id_period 65756) also to data3; voting takes from
// data1 and adds to data2 and to the candidate (VoteCommand), only with the
// round voting (time_vote), enough votes and a candidate of the round;
// reaching 30 votes cast gives the first reward (period_reward 30,
// period_reward_display: 1000 gold); the ranking puts the voted one first,
// with one's own votes.
func TestOracle_Vote(t *testing.T) {
	const act = 1094
	old, existed := activityConfigs[act]
	if !existed || old.Type != activityTypeVote || old.ConfigID != 41 {
		t.Fatalf("1094: %+v, the client says type 19 with config_id 41", old)
	}
	open := old
	open.Time = gamedata.Window{Always: true}
	activityConfigs[act] = open
	defer func() { activityConfigs[act] = old }()
	candidates := voteRankings[41]
	if len(candidates) < 5 {
		t.Fatalf("round 41: %d candidates", len(candidates))
	}
	voted := candidates[3]
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops(configDrops([][]uint32{{dropTypeVItem, 65756, 30}, {dropTypeVItem, 59824, 5}}))
	})
	state := func() (uint32, uint32, uint32) {
		s, err := activityState(context.Background(), game.DB.Queries, c.ID, open)
		if err != nil {
			t.Fatal(err)
		}
		return s.Data1, s.Data2, s.Data3
	}
	if d1, _, d3 := state(); d1 != 35 || d3 != 30 {
		t.Errorf("ballots: data1 %d data3 %d (35 and 30)", d1, d3)
	}

	// today round 41 does not vote (time_vote is from December 2025)
	client := fakeClient(c.ID)
	if err := game.handleActivityOperation(client, &protobuf.CS_11202{ActivityId: proto.Uint32(act), Cmd: proto.Uint32(1), Arg1: proto.Uint32(41), Arg2: proto.Uint32(voted), Arg3: proto.Uint32(1)}); err != nil {
		t.Fatal(err)
	}
	if r := firstOne[*protobuf.SC_11203](t, client, 11203); r.GetResult() == 0 {
		t.Error("voted with the round closed")
	}

	// with the round open, a vote through the dispatcher
	round := voteRounds()[41]
	openRound := round
	openRound.TimeVote = gamedata.Window{Always: true}
	voteRounds()[41] = openRound
	defer func() { voteRounds()[41] = round }()
	client = fakeClient(c.ID)
	if err := game.handleActivityOperation(client, &protobuf.CS_11202{ActivityId: proto.Uint32(act), Cmd: proto.Uint32(1), Arg1: proto.Uint32(41), Arg2: proto.Uint32(voted), Arg3: proto.Uint32(1)}); err != nil {
		t.Fatal(err)
	}
	if r := firstOne[*protobuf.SC_11203](t, client, 11203); r.GetResult() != 0 {
		t.Fatalf("voting 1 with the round open: result %d", r.GetResult())
	}
	voting := time.Date(2025, 12, 20, 12, 0, 0, 0, gamedata.Zone())
	vote := func(candidate, n uint32) ([]*protobuf.DROPINFO, error) {
		var drops []*protobuf.DROPINFO
		_, _, err := game.commit(context.Background(), c.ID, func(tx *Tx) (err error) {
			drops, err = tx.castVotes(open, 41, candidate, n, voting)
			return err
		})
		return drops, err
	}
	if _, err := vote(voted, 40); err == nil {
		t.Error("voted 40 with 34")
	}
	if _, err := vote(999999, 1); err == nil {
		t.Error("voted for someone who is not a candidate")
	}
	drops, err := vote(voted, 30) // 31 cast: past 30
	if err != nil {
		t.Fatal(err)
	}
	if len(drops) != 1 || drops[0].GetType() != dropTypeResource || drops[0].GetNumber() != 1000 {
		t.Errorf("30 votes: rewards %v (1000 gold)", drops)
	}
	if drops, _ := vote(voted, 4); len(drops) != 0 {
		t.Errorf("35 votes: rewards %v (nothing new)", drops)
	}
	if d1, d2, _ := state(); d1 != 0 || d2 != 35 {
		t.Errorf("after voting: data1 %d data2 %d (0 and 35)", d1, d2)
	}
	ranking, err := voteRanking(context.Background(), game.DB.Queries, c.ID, 41)
	if err != nil {
		t.Fatal(err)
	}
	if len(ranking) == 0 || ranking[0].GetKey() != voted || ranking[0].GetValue2() != 35 || ranking[1].GetValue2() != 0 {
		t.Errorf("ranking: %v (%d first with 35)", ranking[:min(3, len(ranking))], voted)
	}
}
