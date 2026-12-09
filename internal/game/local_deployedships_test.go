//go:build !core

package game

// The "Deployed ships ≤ N" star with submarines (a choice of the layer;
// local_deployedships.go).

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// sortieWithSubmarine sorties to 3-4 with two Laffeys and a fleet of one
// submarine and gives the init_ship_count the server sends (the
// orignalShipCount with which the client evaluates the type 4 star).
func sortieWithSubmarine(t *testing.T) uint32 {
	t.Helper()
	game := newGame(t)
	c := newTestCommander(t, game.DB, date(2026, 12, 2, 12, 0))
	sub := submarineOfTest(t)
	var fleet []uint32
	var submarine uint32
	inTx(t, game, c.ID, func(tx *Tx) error {
		for range 2 {
			ship, err := tx.AddShip(101171)
			if err != nil {
				return err
			}
			fleet = append(fleet, ship.GetId())
		}
		ship, err := tx.AddShip(sub)
		if err != nil {
			return err
		}
		submarine = ship.GetId()
		return tx.AddResource(ResourceOil, 5000)
	})
	client := fakeClient(c.ID)
	sortie := &protobuf.CS_13101{Id: proto.Uint32(304), Fleet: &protobuf.FLEET_INFO{
		Id:            proto.Uint32(1),
		MainTeam:      []*protobuf.TEAM_INFO{{Id: proto.Uint32(1), ShipList: fleet}},
		SubmarineTeam: []*protobuf.TEAM_INFO{{Id: proto.Uint32(11), ShipList: []uint32{submarine}}},
	}}
	if err := game.handleTracking13101(client, sortie); err != nil {
		t.Fatal(err)
	}
	r := firstOne[*protobuf.SC_13102](t, client, 13102)
	if r.GetResult() != 0 {
		t.Fatalf("sortie to 3-4 with a submarine refused: %d", r.GetResult())
	}
	return r.GetCurrentChapter().GetInitShipCount()
}

// TestLocal_Map_SubmarinesInStar: with deployed_ships_count_submarines (on in
// chapter_stars.json) the submarine counts in init_ship_count; off, only the
// surface fleets count, like the engine.
func TestLocal_Map_SubmarinesInStar(t *testing.T) {
	t.Run("on", func(t *testing.T) {
		if got := sortieWithSubmarine(t); got != 3 {
			t.Errorf("init_ship_count %d, with the submarine it is 3", got)
		}
	})
	t.Run("off", func(t *testing.T) {
		if !inProcessApart(t, map[string]*string{"chapter_stars.json": text(`{"enabled": true, "all_stars_on_win": true}`)}) {
			return
		}
		if got := sortieWithSubmarine(t); got != 2 {
			t.Errorf("init_ship_count %d, without the option it is the 2 surface ones", got)
		}
	})
}
