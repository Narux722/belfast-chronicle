package game

import (
	"context"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
)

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
