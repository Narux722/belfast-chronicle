package game

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_GameRoom_CountersStartOver: the client never starts the Arcade's
// counters over by itself: playing when the week begins, it gets them again
// (this week's free coins to take, no coins bought), without the best scores,
// which it would add to the ones it has. On any other day nothing is sent.
func TestEngine_GameRoom_CountersStartOver(t *testing.T) {
	official(t)
	game := newGame(t)
	monday := periodStart(date(2026, 11, 11, 12, 0), week)
	c := newTestCommander(t, game.DB, monday.Add(12*time.Hour))
	for day := 1; day <= 7; day++ {
		midnight := monday.AddDate(0, 0, day)
		client := fakeClient(c.ID)
		if err := game.gameRoomNewDay(context.Background(), client, midnight); err != nil {
			t.Fatal(err)
		}
		if day < 7 {
			if ids := idsSent(t, client); len(ids) != 0 {
				t.Fatalf("%v sent on %s", ids, midnight.Weekday())
			}
			continue
		}
		told := firstOne[*protobuf.SC_26120](t, client, 26120)
		if told.GetWeeklyFree() != 0 || told.GetPayCoinCount() != 0 || len(told.GetRooms()) != 0 {
			t.Fatalf("told %v", told)
		}
	}
	client := fakeClient(c.ID)
	if err := game.newDay(client, monday.AddDate(0, 0, 7)); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(idsSent(t, client), 26120) {
		t.Fatal("the week's change doesn't send them")
	}
}
