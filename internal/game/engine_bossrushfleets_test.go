package game

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_ActivityFleets_EachKeepsItsOwn: a boss rush saves the fleets of
// the series being edited alone, so a save keeps the other series' [client:
// BossRushFleetSelectMediator, BossRushPreCombatMediator]; an emptied fleet
// comes without ships (EditActivityFleetCommand goes through every fleet it
// is given) and is empty at the next login, its meowfficers too. The
// activities that send all of theirs (FleetProxy:commitActivityFleet) are
// saved as before.
func TestEngine_ActivityFleets_EachKeepsItsOwn(t *testing.T) {
	const act = 51402 // Veritas Academy's boss rush; series 7001 and 7002
	old, existed := activityConfigs[act]
	if !existed {
		t.Fatalf("activity %d isn't in the tables", act)
	}
	open := old
	open.Time = gamedata.Window{Always: true}
	activityConfigs[act] = open
	t.Cleanup(func() { activityConfigs[act] = old })

	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	var ships []uint32
	var cat uint32
	inTx(t, game, c.ID, func(tx *Tx) error {
		for range 3 {
			ship, err := tx.AddShip(101171)
			if err != nil {
				return err
			}
			ships = append(ships, ship.GetId())
		}
		row, err := tx.CreateMeowfficer(tx.ctx, db.CreateMeowfficerParams{CommanderID: c.ID, TemplateID: 10011})
		cat = row.ID
		return err
	})
	save := func(groups ...*protobuf.GROUPINFO_P11) {
		t.Helper()
		client := fakeClient(c.ID)
		if err := game.handleEditActivityFleet(client, &protobuf.CS_11204{ActivityId: proto.Uint32(act), GroupList: groups}); err != nil {
			t.Fatal(err)
		}
		if reply := firstOne[*protobuf.SC_11205](t, client, 11205); reply.GetResult() != 0 {
			t.Fatalf("the save is answered %d", reply.GetResult())
		}
	}
	group := func(id uint32, ships ...uint32) *protobuf.GROUPINFO_P11 {
		return &protobuf.GROUPINFO_P11{Id: proto.Uint32(id), ShipList: ships}
	}
	// what the next login lists (ACTIVITYINFO.group_list)
	atLogin := func(what string, want map[uint32][]uint32) {
		t.Helper()
		fleets, err := activityFleets(t.Context(), game.DB.Queries, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		got := map[uint32][]uint32{}
		for _, fleet := range fleets[act] {
			got[fleet.GetId()] = fleet.GetShipList()
		}
		if len(got) != len(want) {
			t.Errorf("%s: fleets %v, %v were expected", what, got, want)
			return
		}
		for id, list := range want {
			if !slices.Equal(got[id], list) {
				t.Errorf("%s: fleet %d has %v, %v was expected", what, id, got[id], list)
			}
		}
	}

	first := group(70010, ships[0], ships[1])
	first.Commanders = []*protobuf.COMMANDERSINFO{{Pos: proto.Uint32(1), Id: proto.Uint32(cat)}}
	save(first, group(70011))
	save(group(70020, ships[2]), group(70021))
	atLogin("two series", map[uint32][]uint32{70010: {ships[0], ships[1]}, 70020: {ships[2]}})

	save(group(70010, ships[1]), group(70011))
	atLogin("the first one changed", map[uint32][]uint32{70010: {ships[1]}, 70020: {ships[2]}})
	cats, err := game.DB.ListActivityFleetMeowfficers(t.Context(), c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(cats) != 0 {
		t.Errorf("the meowfficer taken out of the first series stays: %v", cats)
	}

	save(group(70010), group(70011))
	atLogin("the first one emptied", map[uint32][]uint32{70020: {ships[2]}})

	// every fleet at once, as the other screens do
	save(group(70010, ships[0]), group(70011), group(70020), group(70021))
	atLogin("all of them", map[uint32][]uint32{70010: {ships[0]}})
}
