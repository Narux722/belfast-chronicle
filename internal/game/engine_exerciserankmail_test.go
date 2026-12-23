package game

import (
	"context"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Exercise_RankRewardByMail: a win that reaches a new rank gives the
// battle's Merit in its result and the rank's by mail, told at once
// (SC_30001); the next win in the same rank mails nothing.
func TestEngine_Exercise_RankRewardByMail(t *testing.T) {
	game := newGame(t)
	ctx := context.Background()
	c := newTestCommander(t, game.DB, time.Now())
	for range 6 {
		newTestCommander(t, game.DB, time.Now())
	}
	held, reached := arenaRanks[1], arenaRanks[2] // Petty Officer, Ensign
	state, err := loadExercise(ctx, game.DB.Queries, c.ID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	state.Score, state.BestRank = reached.Point-1, held.ID
	if err := saveExercise(ctx, game.DB.Queries, state); err != nil {
		t.Fatal(err)
	}
	fight := func() (*protobuf.SC_40004, *protobuf.SC_30001) {
		t.Helper()
		client := fakeClient(c.ID)
		if err := game.handleSeasonInfo(client, &protobuf.CS_18001{Type: proto.Uint32(0)}); err != nil {
			t.Fatal(err)
		}
		rivals := firstOne[*protobuf.SC_18002](t, client, 18002).GetTargetList()
		if len(rivals) == 0 {
			t.Fatal("no rivals")
		}
		client = fakeClient(c.ID)
		if err := game.finishDuel(client, &protobuf.CS_40003{System: proto.Uint32(systemDuel), Data: rivals[0].Id, Score: proto.Uint32(scoreS)}); err != nil {
			t.Fatal(err)
		}
		var told *protobuf.SC_30001
		for _, sent := range sentPackets(t, client) {
			if msg, ok := sent.Msg.(*protobuf.SC_30001); ok {
				told = msg
			}
		}
		return firstOne[*protobuf.SC_40004](t, client, 40004), told
	}
	merit := func(reply *protobuf.SC_40004) uint32 {
		total := uint32(0)
		for _, drop := range reply.GetDropInfo() {
			if drop.GetType() == dropTypeResource && drop.GetId() == ResourceExploit {
				total += drop.GetNumber()
			}
		}
		return total
	}
	before, err := game.DB.CountInboxMails(ctx, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	reply, told := fight()
	if got := merit(reply); reply.GetResult() != 0 || got != held.BattleAward {
		t.Errorf("result %d with %d Merit in it, the battle's %d was expected", reply.GetResult(), got, held.BattleAward)
	}
	after, err := game.DB.CountInboxMails(ctx, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after != before+1 || told == nil || int64(told.GetTotalNumber()) != after {
		t.Fatalf("%d mails, %d before; told %v", after, before, told)
	}
	mails, err := game.DB.ListInboxMails(ctx, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(mails, func(mail db.Mail) bool { return slices.Equal(mail.Attachments, db.Drops{reached.AwardList[0]}) }) {
		t.Errorf("no mail holds the rank's %v: %+v", reached.AwardList, mails)
	}
	if reply, _ = fight(); reply.GetResult() != 0 {
		t.Fatalf("the second win: result %d", reply.GetResult())
	}
	if again, err := game.DB.CountInboxMails(ctx, c.ID); err != nil || again != after {
		t.Errorf("a win in the same rank left %d mails, %d were expected (%v)", again, after, err)
	}
}
