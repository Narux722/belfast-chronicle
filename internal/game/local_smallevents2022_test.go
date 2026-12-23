//go:build !core

package game

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestLocal_SpringTravels_WalksAndEnvelopes: Ying Swei's Spring Travels (4232, board 6),
// five walks a day for seven days: every fifth gives a red envelope, up to seven, and
// the 35th leaves her skin to claim, once. With the ones of the rest of its event, 26
// envelopes: the 25th's skin needs these.
func TestLocal_SpringTravels_WalksAndEnvelopes(t *testing.T) {
	packets := openTestActivity(t, 4218, activityTypeRedPackets)
	walks := openFrom(t, 4232, activityTypeMonopoly, 8)
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	send := func(cmd uint32) *protobuf.SC_11203 {
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(walks.ID), Cmd: proto.Uint32(cmd)})
	}
	var envelopes uint32
	gifts := 0
	for walk := range 35 {
		if send(5).GetResult() == 0 {
			t.Fatalf("the last bonus after %d walks", walk)
		}
		roll := send(1)
		if roll.GetResult() != 0 {
			t.Fatalf("walk %d: %d", walk+1, roll.GetResult())
		}
		envelopes += givenOf(roll.GetAwardList(), dropTypeVItem, 60023)
		for range 40 { // until neither steps nor an event wait
			if send(2).GetResult() == 0 {
				continue
			}
			event := send(3)
			if event.GetResult() != 0 {
				break
			}
			gifts += len(event.GetAwardList())
		}
	}
	if envelopes != 7 || stateOf(t, game, c.ID, packets).Data1 != 7 {
		t.Errorf("%d envelopes, %d to open", envelopes, stateOf(t, game, c.ID, packets).Data1)
	}
	if gifts == 0 {
		t.Error("no cell gave anything")
	}
	if bonus := send(5); bonus.GetResult() != 0 || givenOf(bonus.GetAwardList(), dropTypeSkin, 502041) != 1 {
		t.Errorf("the 35th walk's bonus: %v", bonus)
	}
	if send(5).GetResult() == 0 {
		t.Error("the bonus paid twice")
	}
}
