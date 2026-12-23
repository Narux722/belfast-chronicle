package game

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// withoutCommissions takes the commander's commissions away.
func withoutCommissions(t *testing.T, game *Game, commanderID uint32) {
	t.Helper()
	rows, err := game.DB.Queries.ListCommissions(context.Background(), commanderID)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if err := game.DB.Queries.DeleteCommission(context.Background(), db.DeleteCommissionParams{CommanderID: commanderID, CollectionID: row.CollectionID}); err != nil {
			t.Fatal(err)
		}
	}
}

// TestEngine_Commissions_OneMajor: a major commission (type 3) is always
// offered or running ("Exactly one of these commissions is available (or in
// progress) at any given time", EN wiki, Commissions): a commander without
// one gets one at the next refresh, and one that has one gets no other.
func TestEngine_Commissions_OneMajor(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()
	majors := func() int {
		rows, err := game.DB.Queries.ListCommissions(ctx, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, row := range rows {
			if commissionConfigs[row.CollectionID].Type == commissionTypeMajor {
				n++
			}
		}
		return n
	}
	rows, err := game.DB.Queries.ListCommissions(ctx, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if commissionConfigs[row.CollectionID].Type == commissionTypeMajor {
			if err := game.DB.Queries.DeleteCommission(ctx, db.DeleteCommissionParams{CommanderID: c.ID, CollectionID: row.CollectionID}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if majors() != 0 {
		t.Fatal("the major commissions should be gone")
	}
	for range 2 {
		if _, err := refreshCommissions(ctx, game.DB.Queries, c.ID, 30, time.Now()); err != nil {
			t.Fatal(err)
		}
		if got := majors(); got != 1 {
			t.Fatalf("major commissions after a refresh: %d, 1 expected", got)
		}
	}
}

// TestEngine_Commissions_MajorOfTheLevel: the major commission is of the
// highest tier the level opens, every one of its six kinds in turn.
func TestEngine_Commissions_MajorOfTheLevel(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()
	withoutCommissions(t, game, c.ID)
	for level, tier := range map[uint32]uint32{1: 1, 24: 1, 25: 25, 49: 25, 50: 50, 120: 50} {
		kinds := map[uint32]bool{}
		for range 80 {
			offered, err := drawCommissions(ctx, game.DB.Queries, c.ID, level, []uint32{commissionTypeMajor}, 1, 0, 0)
			if err != nil || len(offered) != 1 {
				t.Fatalf("level %d: %d offered, %v", level, len(offered), err)
			}
			id := offered[0].GetId()
			if got := commissionConfigs[id].Lv; got != tier {
				t.Errorf("level %d: a major commission of level %d (%d)", level, got, id)
			}
			kinds[id] = true
			if err := game.DB.Queries.DeleteCommission(ctx, db.DeleteCommissionParams{CommanderID: c.ID, CollectionID: id}); err != nil {
				t.Fatal(err)
			}
		}
		if len(kinds) != 6 {
			t.Errorf("level %d: %d kinds in 80 draws, wanted the 6", level, len(kinds))
		}
	}
}

// TestEngine_Commissions_NewCommander: the first commissions are four Daily
// Resource Extraction ones and a major one, as in the official capture, and a
// commander left with several major ones gets no other until the last is done.
func TestEngine_Commissions_NewCommander(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()
	kinds := func() map[uint32]int {
		t.Helper()
		rows, err := game.DB.Queries.ListCommissions(ctx, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		kinds := map[uint32]int{}
		for _, row := range rows {
			kinds[commissionConfigs[row.CollectionID].Type]++
		}
		return kinds
	}
	for range 40 {
		withoutCommissions(t, game, c.ID)
		if err := grantCommissionsStarter(ctx, game.DB.Queries, c); err != nil {
			t.Fatal(err)
		}
		if got := kinds(); len(got) != 2 || got[commissionTypeMajor] != 1 || got[commissionTypeDaily] != newCommander.Commissions-1 {
			t.Fatalf("the first commissions by type: %v", got)
		}
	}

	withoutCommissions(t, game, c.ID)
	given := []uint32{20101, 20104, 20107}
	for _, id := range given {
		if err := game.DB.Queries.AddCommission(ctx, db.AddCommissionParams{CommanderID: c.ID, CollectionID: id}); err != nil {
			t.Fatal(err)
		}
		if err := game.DB.Queries.SetCommissionFinishTime(ctx, db.SetCommissionFinishTimeParams{FinishTime: uint32(time.Now().Unix()) - 1, CommanderID: c.ID, CollectionID: id}); err != nil {
			t.Fatal(err)
		}
	}
	for i, id := range given {
		client := fakeClient(c.ID)
		if err := game.handleFinishCommission(client, &protobuf.CS_13005{Id: proto.Uint32(id)}); err != nil {
			t.Fatal(err)
		}
		reply := firstOne[*protobuf.SC_13006](t, client, 13006)
		if reply.GetResult() != 0 {
			t.Fatalf("%d: result %d", id, reply.GetResult())
		}
		want := 0
		if i == len(given)-1 {
			want = 1
		}
		if len(reply.GetNewCollection()) != want {
			t.Errorf("major commission %d of %d done: %d new ones, wanted %d", i+1, len(given), len(reply.GetNewCollection()), want)
		}
	}
	if got := kinds()[commissionTypeMajor]; got != 1 {
		t.Errorf("%d major commissions in the end", got)
	}
}
