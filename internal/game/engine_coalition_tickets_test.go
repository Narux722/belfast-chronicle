package game

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
)

// TestEngine_Archive_CoalitionTickets: a coalition replayed from the War
// Archives (activity_task_permanent) costs re_map_template.tickets at the
// series' place (Frostfall, 50521: 1 / 2 / 3), nothing elsewhere, and the
// tickets are taken only when there are enough
// (BossRushChapterRemasterHelper.GetPermanentActivityTicketCost,
// BossRushTracingCommand).
func TestEngine_Archive_CoalitionTickets(t *testing.T) {
	for _, tc := range []struct{ act, series, want uint32 }{
		{50521, 1001001, 1}, {50521, 1001002, 2}, {50521, 1001003, 3},
		{50521, 1002001, 0}, // not one of its series
		{5501, 1001001, 0},  // not a permanent activity
	} {
		if got := coalitionTicketCost(tc.act, tc.series); got != tc.want {
			t.Errorf("activity %d, series %d: %d tickets, %d expected", tc.act, tc.series, got, tc.want)
		}
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	if err := game.DB.Queries.SaveRemasterState(context.Background(), db.SaveRemasterStateParams{CommanderID: c.ID, Tickets: 4}); err != nil {
		t.Fatal(err)
	}
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.spendCoalitionTickets(3) })
	if _, _, err := game.commit(context.Background(), c.ID, func(tx *Tx) error { return tx.spendCoalitionTickets(2) }); !errors.Is(err, ErrNotEnough) {
		t.Fatalf("2 tickets with 1 left: %v, ErrNotEnough expected", err)
	}
	state, err := remasterState(context.Background(), game.DB.Queries, c.ID)
	if err != nil || state.Tickets != 1 {
		t.Fatalf("tickets left: %d %v, 1 expected", state.Tickets, err)
	}
}
