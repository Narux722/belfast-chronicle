package game

import (
	"errors"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// archiveCoalition starts a coalition of the archives for a new commander, with
// its first series passed, its record made and what a handover asks for.
func archiveCoalition(t *testing.T, game *Game, activity uint32) (commander, series, cost uint32) {
	t.Helper()
	series = coalitionTickets()[activity].series[0]
	cost = coalitionTicketCost(activity, series)
	if config, ok := autoConfigFor(chapterAutoRush, series); !ok || config.LinkID != activity || cost == 0 {
		t.Fatalf("the series %d of %d: %+v, %d tickets", series, activity, config, cost)
	}
	now := time.Now()
	if _, open := openActivity(activity, now); open {
		t.Fatalf("%d is open to all: it isn't one of the archives", activity)
	}
	commander = newTestCommander(t, game.DB, now).ID
	inTx(t, game, commander, func(tx *Tx) error {
		if err := tx.StartPermanentActivity(tx.ctx, db.StartPermanentActivityParams{CommanderID: commander, ActivityID: activity}); err != nil {
			return err
		}
		if err := tx.SetActivityKeyValue(tx.ctx, commander, activity, bossRushPassedSingle, series, 1); err != nil {
			return err
		}
		if err := tx.SaveChapterAutoRecord(tx.ctx, db.SaveChapterAutoRecordParams{CommanderID: commander, Type: chapterAutoRush, ChapterID: series, Seconds: 90}); err != nil {
			return err
		}
		if err := tx.AddResource(ResourceOil, 5000); err != nil {
			return err
		}
		if err := tx.AddChapterAutoTickets(tx.ctx, db.AddChapterAutoTicketsParams{CommanderID: commander, Type: chapterTicketMain, ExpireAt: now.Add(48 * time.Hour).Unix(), Count: 5}); err != nil {
			return err
		}
		return tx.SaveRemasterState(tx.ctx, db.SaveRemasterStateParams{CommanderID: commander, Tickets: 3*cost - 1})
	})
	return commander, series, cost
}

// TestEngine_Archives_CoalitionHandover: a coalition the commander runs from the archives
// can be handed over; each sortie with a permit costs its tickets, as the client takes
// them, and the ones that don't end give them back. Not without starting it.
func TestEngine_Archives_CoalitionHandover(t *testing.T) {
	official(t)
	game := newGame(t)
	for activity := range coalitionTickets() {
		commander, series, cost := archiveCoalition(t, game, activity)
		now := time.Now()
		tickets := func() uint32 {
			t.Helper()
			state, err := remasterState(t.Context(), game.DB.Queries, commander)
			if err != nil {
				t.Fatal(err)
			}
			return state.Tickets
		}
		start := func(num uint32) error {
			_, _, err := game.commit(t.Context(), commander, func(tx *Tx) error {
				_, err := tx.startChapterAuto(&protobuf.CS_13012{Type: proto.Uint32(chapterAutoRush), Id: proto.Uint32(series), Num: proto.Uint32(num), TicketNum: proto.Uint32(num)}, now)
				return err
			})
			return err
		}
		if err := start(3); !errors.Is(err, ErrNotEnough) || tickets() != 3*cost-1 {
			t.Errorf("%d: three sorties with the tickets of two: %v, %d left", activity, err, tickets())
		}
		if err := start(2); err != nil || tickets() != cost-1 {
			t.Errorf("%d: two sorties: %v, %d tickets left, want %d", activity, err, tickets(), cost-1)
		}
		inTx(t, game, commander, func(tx *Tx) error {
			_, err := tx.endChapterAuto(now, 0)
			return err
		})
		if got := tickets(); got != min(3*cost-1, remasterTicketMax) {
			t.Errorf("%d: %d tickets after ending them before their time, want %d", activity, got, 3*cost-1)
		}
		if _, err := game.DB.StopPermanentActivity(t.Context(), db.StopPermanentActivityParams{CommanderID: commander, ActivityID: activity}); err != nil {
			t.Fatal(err)
		}
		if err := start(1); !errors.Is(err, errRefused) {
			t.Errorf("%d: handed over without running it: %v", activity, err)
		}
	}
}

// TestEngine_Archives_CoalitionFleets: the fleets of a coalition of the archives are kept.
func TestEngine_Archives_CoalitionFleets(t *testing.T) {
	official(t)
	game := newGame(t)
	for activity := range coalitionTickets() {
		commander, _, _ := archiveCoalition(t, game, activity)
		var ship uint32
		inTx(t, game, commander, func(tx *Tx) error {
			row, err := tx.AddShip(101171)
			ship = row.GetId()
			return err
		})
		save := func() uint32 {
			t.Helper()
			client := fakeClient(commander)
			if err := game.handleEditActivityFleet(client, &protobuf.CS_11204{ActivityId: proto.Uint32(activity), GroupList: []*protobuf.GROUPINFO_P11{{Id: proto.Uint32(1), ShipList: []uint32{ship}}}}); err != nil {
				t.Fatal(err)
			}
			return firstOne[*protobuf.SC_11205](t, client, 11205).GetResult()
		}
		if got := save(); got != 0 {
			t.Errorf("%d: the fleet is answered %d", activity, got)
		}
		fleets, err := activityFleets(t.Context(), game.DB.Queries, commander)
		if err != nil {
			t.Fatal(err)
		}
		if len(fleets[activity]) != 1 || len(fleets[activity][0].GetShipList()) != 1 || fleets[activity][0].GetShipList()[0] != ship {
			t.Errorf("%d: the next login lists %v", activity, fleets[activity])
		}
		if _, err := game.DB.StopPermanentActivity(t.Context(), db.StopPermanentActivityParams{CommanderID: commander, ActivityID: activity}); err != nil {
			t.Fatal(err)
		}
		if save() == 0 {
			t.Errorf("%d: a fleet is saved without running it", activity)
		}
	}
}
