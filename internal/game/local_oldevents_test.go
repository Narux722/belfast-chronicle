//go:build !core

package game

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestLocal_Monopoly_FirstBoards: the boards of 2019 to 2021 have an event for each cell and
// what it gives; the gifts of the first one go round once the seven of the New Year are
// given, and the second one's are the Red Envelopes of its days.
func TestLocal_Monopoly_FirstBoards(t *testing.T) {
	tables, err := monopolyTables()
	if err != nil {
		t.Fatal(err)
	}
	for board := uint32(1); board <= 4; board++ {
		for _, icon := range []string{"icon_1", "icon_2", "icon_3", "icon_5", "icon_6"} {
			for range 60 {
				id := localMonopolyEvent(board, icon)
				event, known := tables.events[id]
				if !known {
					t.Fatalf("board %d, cell %s: no event %d", board, icon, id)
				}
				if event.Drop != 0 && len(localMonopolyDrops(event.Drop)) == 0 {
					t.Errorf("board %d, cell %s: the event %d gives nothing (%d)", board, icon, id, event.Drop)
				}
			}
		}
	}

	const newYear, spring, envelopes = 30071, 30309, 30315
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	gift := func(board, given uint32) []*protobuf.DROPINFO {
		t.Helper()
		config := openBoard(t, board)
		var drops []*protobuf.DROPINFO
		inTx(t, game, c.ID, func(tx *Tx) error {
			state := boardOf(t, game, c.ID, config)
			state.awards[0], state.awards[1] = given+1, given
			if err := tx.saveMonopoly(config, state); err != nil {
				return err
			}
			_, got, err := tx.operateMonopoly(config, 4, 0, time.Now())
			drops = got
			return err
		})
		return drops
	}
	for given, want := range map[uint32]*protobuf.DROPINFO{0: dropInfo(1, 1, 777), 6: dropInfo(1, 1, 1388), 8: dropInfo(1, 14, 5), 11: dropInfo(2, 20001, 1), 13: dropInfo(1, 14, 5)} {
		if got := gift(newYear, given); len(got) == 0 || !proto.Equal(got[0], want) {
			t.Errorf("the gift after %d gives %v, want %v", given, got, want)
		}
	}
	openTestActivity(t, envelopes, activityConfigs[envelopes].Type)
	if got := gift(spring, 0); len(got) != 1 || got[0].GetType() != dropTypeVItem || got[0].GetId() != openRedPacketItem(time.Now()) {
		t.Errorf("five rolls of 2020 give %v, want a Red Envelope", got)
	}
}

// TestLocal_LinksOfEvent_Draw: an event with a draw in place of a shop has it among its
// links: the button to the shop of Winter's Crown led to another event's.
func TestLocal_LinksOfEvent_Draw(t *testing.T) {
	const page, draw = "30081", 30087
	if !withRotationActive(t, rotationWith(t, draw)) {
		return
	}
	if got, _ := ClientDerived(time.Now())["activity_template"][page]["local_event"].(map[string]uint32); got["lottery"] != draw || got["shop"] != 0 {
		t.Errorf("%s: local_event %v, want the draw %d and no shop", page, got, draw)
	}
}

// TestLocal_Events_Bamboo: the page of The Cutest Companions! turns the bamboo into the
// points of the line chosen, up to what it lacks, and nothing else into them.
func TestLocal_Events_Bamboo(t *testing.T) {
	const line, bamboo, last = 914, 190, 6000
	if !withRotationActive(t, rotationWith(t, line)) {
		return
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	hold := func(resource, amount uint32) {
		inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddResource(resource, amount) })
	}
	turn := func(resource uint32) *protobuf.SC_11203 {
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(line), Cmd: proto.Uint32(5), Arg1: proto.Uint32(resource)})
	}
	if turn(bamboo).GetResult() == 0 {
		t.Error("turned no bamboo")
	}
	hold(bamboo, 700)
	if r := turn(bamboo); r.GetResult() != 0 || len(r.GetNumber()) != 1 || r.GetNumber()[0] != 700 {
		t.Errorf("700 of bamboo: %v", r)
	}
	hold(bamboo, 6000)
	if r := turn(bamboo); r.GetResult() != 0 || len(r.GetNumber()) != 1 || r.GetNumber()[0] != last-700 {
		t.Errorf("6000 more: %v", r)
	}
	if got := stateOf(t, game, c.ID, activityConfigs[line]).Data1; got != last {
		t.Errorf("the line has %d points, want %d", got, last)
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		if left, err := tx.resourceAmount(bamboo); err != nil || left != 700 {
			t.Errorf("%d of bamboo left, %v, want 700", left, err)
		}
		return nil
	})
	if turn(bamboo).GetResult() == 0 || turn(ResourceGold).GetResult() == 0 {
		t.Error("a full line took more, or took gold")
	}
}
