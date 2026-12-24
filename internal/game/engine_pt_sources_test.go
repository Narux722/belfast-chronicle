package game

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Permanent_MiniEventsCountBattles: the mini-events of the gallery whose page
// counts battles or enemies go on while the commander runs them, though their own dates
// are over; and not when they don't.
func TestEngine_Permanent_MiniEventsCountBattles(t *testing.T) {
	official(t)
	game := newGame(t)
	now := time.Now()
	commander := newTestCommander(t, game.DB, now).ID
	found := 0
	for id, config := range activityConfigs {
		row, ok := eventPages().pts[config.ConfigID]
		if !isPTPage(config.Type) || !ok || row.Pt != 0 || (row.Type != ptCountWins && row.Type != ptCountEnemies) || permanentType(id) == 0 {
			continue
		}
		if _, open := openActivity(id, now); open {
			continue
		}
		found++
		count := func() uint32 {
			t.Helper()
			var data uint32
			inTx(t, game, commander, func(tx *Tx) error {
				if err := tx.creditBattlePT(6, now); err != nil {
					return err
				}
				state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
				data = state.Data1
				return err
			})
			return data
		}
		if got := count(); got != 0 {
			t.Errorf("%d counts %d without being started", id, got)
		}
		run := func(running bool) {
			t.Helper()
			var err error
			if running {
				err = game.DB.Queries.StartPermanentActivity(context.Background(), db.StartPermanentActivityParams{CommanderID: commander, ActivityID: id})
			} else {
				_, err = game.DB.Queries.StopPermanentActivity(context.Background(), db.StopPermanentActivityParams{CommanderID: commander, ActivityID: id})
			}
			if err != nil {
				t.Fatal(err)
			}
		}
		run(true)
		want := uint32(1)
		if row.Type == ptCountEnemies {
			want = 6
		}
		if got := count(); got != want {
			t.Errorf("%d, running: %d counted, want %d", id, got, want)
		}
		run(false)
	}
	if found == 0 {
		t.Fatal("no mini-event of the gallery counts battles")
	}
}

// TestEngine_PT_CountsWhatIsSpent: a page of "Use 500 Oil" counts the oil spent, not the
// one that comes in nor the coins, tells its total after the reply, and gives its target.
func TestEngine_PT_CountsWhatIsSpent(t *testing.T) {
	const page = 30164
	config := openTestActivity(t, page, activityTypePTBuff)
	row := eventPages().pts[config.ConfigID]
	if row.Type != ptCountSpent || row.Pt != ResourceOil || row.Target[0] != 500 {
		t.Fatalf("%d counts type %d of %d", page, row.Type, row.Pt)
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops(configDrops([][]uint32{{dropTypeResource, ResourceOil, 5000}, {dropTypeResource, ResourceGold, 5000}}))
	})
	claim := &protobuf.CS_11202{ActivityId: proto.Uint32(page), Cmd: proto.Uint32(1), Arg1: proto.Uint32(500)}
	spend := func(resource, amount, told uint32) {
		t.Helper()
		inTx(t, game, c.ID, func(tx *Tx) error {
			if err := tx.SpendResource(resource, amount); err != nil {
				return err
			}
			if len(tx.pushesAfterReply) != int(told) {
				t.Errorf("%d of %d spent: %d messages after the reply, want %d", amount, resource, len(tx.pushesAfterReply), told)
			}
			return nil
		})
	}
	spend(ResourceGold, 900, 0)
	spend(ResourceOil, 499, 1)
	if got := stateOf(t, game, c.ID, config).Data1; got != 499 {
		t.Errorf("counted %d, want 499", got)
	}
	if reply := operate(t, game, c.ID, claim); reply.GetResult() == 0 {
		t.Error("claimed 500 with 499")
	}
	spend(ResourceOil, 1, 1)
	if reply := operate(t, game, c.ID, claim); reply.GetResult() != 0 || len(reply.GetAwardList()) == 0 {
		t.Errorf("claiming 500 with 500: %v", reply)
	}
}

// TestEngine_Vote_PollRewards: the votes of every stage add up in the page of the poll's
// "Total Votes", which gives its rewards by itself, the ones cast before it counted too.
func TestEngine_Vote_PollRewards(t *testing.T) {
	const page, act, stage = 1110, 1094, 41
	total := openTestActivity(t, page, activityTypePTBuff)
	config := openTestActivity(t, act, activityTypeVote)
	row := eventPages().pts[total.ConfigID]
	if row.Type != ptCountVotes || len(row.Target) < 2 || row.Target[0] != 60 || row.Target[1] != 80 {
		t.Fatalf("%d counts type %d: %v", page, row.Type, row.Target)
	}
	round := voteRounds()[stage]
	open := round
	open.TimeVote = gamedata.Window{Always: true}
	voteRounds()[stage] = open
	t.Cleanup(func() { voteRounds()[stage] = round })
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	vote := func(count uint32) []*protobuf.DROPINFO {
		t.Helper()
		var drops []*protobuf.DROPINFO
		inTx(t, game, c.ID, func(tx *Tx) (err error) {
			drops, err = tx.castVotes(config, stage, voteRankings[stage][0], count, time.Now())
			if err == nil && len(tx.pushesAfterReply) != 1 {
				t.Errorf("%d messages after the reply, want the page's", len(tx.pushesAfterReply))
			}
			return err
		})
		return drops
	}
	gives := func(drops []*protobuf.DROPINFO, target int) bool {
		want := row.DropClient[target]
		for _, drop := range drops {
			if drop.GetType() == want[0] && drop.GetId() == want[1] && drop.GetNumber() >= want[2] {
				return true
			}
		}
		return false
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		if err := tx.addBallots(59824, 200, time.Now()); err != nil {
			return err
		}
		return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, act, voteCastList, voteRankings[stage][1], 40)
	})
	if vote(19); stateOf(t, game, c.ID, total).Data1 != 59 || len(stateOf(t, game, c.ID, total).Data1List) != 0 {
		t.Errorf("40 votes before and 19: %+v", stateOf(t, game, c.ID, total))
	}
	if drops := vote(1); !gives(drops, 0) {
		t.Errorf("the vote 60 gives %v, want %v", drops, row.DropClient[0])
	}
	if drops := vote(20); !gives(drops, 1) {
		t.Errorf("the vote 80 gives %v, want %v", drops, row.DropClient[1])
	}
	if state := stateOf(t, game, c.ID, total); state.Data1 != 80 || len(state.Data1List) != 2 {
		t.Errorf("after 80 votes: %+v", state)
	}
}
