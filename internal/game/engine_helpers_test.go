package game

// Helpers of the engine tests that also run in the core.

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// openTestActivity opens an activity during the test and checks its type.
func openTestActivity(t *testing.T, id, kind uint32) activityConfig {
	t.Helper()
	old, existed := activityConfigs[id]
	if !existed || old.Type != kind {
		t.Fatalf("%d: %+v, the client says type %d", id, old.Type, kind)
	}
	open := old
	open.Time = gamedata.Window{Always: true}
	activityConfigs[id] = open
	t.Cleanup(func() { activityConfigs[id] = old })
	return open
}

// operate sends a CS_11202 and returns the answer.
func operate(t *testing.T, game *Game, commanderID uint32, req *protobuf.CS_11202) *protobuf.SC_11203 {
	t.Helper()
	client := fakeClient(commanderID)
	if err := game.handleActivityOperation(client, req); err != nil {
		t.Fatal(err)
	}
	return firstOne[*protobuf.SC_11203](t, client, 11203)
}

func stateOf(t *testing.T, game *Game, commanderID uint32, config activityConfig) db.CommanderActivity {
	t.Helper()
	state, err := activityState(context.Background(), game.DB.Queries, commanderID, config)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

// openFrom opens an activity with its start days-1 days ago (the event's day
// n: Activity:getDayIndex).
func openFrom(t *testing.T, id, kind uint32, day int) activityConfig {
	t.Helper()
	old, existed := activityConfigs[id]
	if !existed || old.Type != kind {
		t.Fatalf("%d: type %d, the client says %d", id, old.Type, kind)
	}
	open := old
	now := time.Now()
	open.Time = gamedata.Window{Start: now.AddDate(0, 0, -(day - 1)), End: now.AddDate(0, 1, 0)}
	activityConfigs[id] = open
	t.Cleanup(func() { activityConfigs[id] = old })
	return open
}

// openTasks opens a task activity (type 13) also in the list of task
// activities, which is built when loading the data.
func openTasks(t *testing.T, id uint32) activityConfig {
	t.Helper()
	config := openTestActivity(t, id, activityConfigs[id].Type)
	for i, old := range taskActivities {
		if old.ID == id {
			taskActivities[i].Time = config.Time
			t.Cleanup(func() { taskActivities[i].Time = old.Time })
			return config
		}
	}
	t.Fatalf("%d is not a task activity", id)
	return config
}

// operation sends a CS_13103 with a new client and gives its SC_13104.
func operation(t *testing.T, game *Game, commanderID uint32, req *protobuf.CS_13103) *protobuf.SC_13104 {
	t.Helper()
	client := fakeClient(commanderID)
	if err := game.handleChapterOp(client, req); err != nil {
		t.Fatal(err)
	}
	return firstOne[*protobuf.SC_13104](t, client, 13104)
}

// sortieOfTest sorties to the stage with a fleet of the given ships
// (templates) and returns the game, the commander and the ships' ids.
func sortieOfTest(t *testing.T, stage uint32, templates []uint32, gems uint32) (*Game, uint32, []uint32) {
	t.Helper()
	// the sortie is the tables' one: nothing registered on top sends the stage to
	// clearing mode
	t.Cleanup(extDefaults["oldEventBossLoopExt"]())
	t.Cleanup(extDefaults["oldEventBossForceLoopExt"]())
	game := newGame(t)
	c := newTestCommander(t, game.DB, date(2026, 12, 2, 12, 0))
	var fleet []uint32
	inTx(t, game, c.ID, func(tx *Tx) error {
		for _, template := range templates {
			ship, err := tx.AddShip(template)
			if err != nil {
				return err
			}
			fleet = append(fleet, ship.GetId())
		}
		if err := tx.AddResource(ResourceGem, gems); err != nil {
			return err
		}
		return tx.AddResource(ResourceOil, 5000)
	})
	client := fakeClient(c.ID)
	sortie := &protobuf.CS_13101{Id: proto.Uint32(stage), Fleet: &protobuf.FLEET_INFO{
		Id:       proto.Uint32(1),
		MainTeam: []*protobuf.TEAM_INFO{{Id: proto.Uint32(1), ShipList: fleet}},
	}}
	if err := game.handleTracking13101(client, sortie); err != nil {
		t.Fatal(err)
	}
	if r := firstOne[*protobuf.SC_13102](t, client, 13102); r.GetResult() != 0 {
		t.Fatalf("sortie to %d refused: %d", stage, r.GetResult())
	}
	return game, c.ID, fleet
}

// paysEntries tells whether drops are what some [type, id, count] of a table
// give: each thing in its count or, for a mystery item, as many of those it
// stands for.
func paysEntries(drops []*protobuf.DROPINFO, entries ...[]uint32) bool {
	want, got := uint32(0), uint32(0)
	for _, entry := range entries {
		want += entry[2]
	}
	for _, drop := range drops {
		got += drop.GetNumber()
		if mysteryPlaceholder(drop.GetId()) || !slices.ContainsFunc(entries, func(entry []uint32) bool {
			if mysteryPlaceholder(entry[1]) {
				pool := dropPools[entry[1]]
				return len(pool) == 0 || slices.Contains(pool, dropRef{kind: drop.GetType(), id: drop.GetId()})
			}
			return drop.GetType() == entry[0] && drop.GetId() == entry[1]
		}) {
			return false
		}
	}
	return got == want
}
