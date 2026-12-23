package game

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Grafting_ClaimsAfterTheBanner: the ships a limited construction
// owes can be claimed in the week after it ends. The game is told its builds
// and claims at login, each ship is given once, and nothing while the
// construction still runs.
func TestEngine_Grafting_ClaimsAfterTheBanner(t *testing.T) {
	const banner, grafting = 51214, 51223
	past := gamedata.Window{Start: time.Unix(1, 0), End: time.Now().Add(-time.Hour)}
	open := gamedata.Window{Start: time.Unix(1, 0), End: time.Now().Add(time.Hour)}
	for id, window := range map[uint32]gamedata.Window{banner: past, grafting: open} {
		old, ok := activityConfigs[id]
		if !ok {
			t.Skipf("activity %d is not in the tables", id)
		}
		changed := old
		changed.Time = window
		activityConfigs[id] = changed
		t.Cleanup(func() { activityConfigs[id] = old })
	}
	if activityConfigs[grafting].ConfigID != banner || activityConfigs[grafting].Type != activityTypeGrafting {
		t.Fatalf("activity %d is %+v, not the one of %d", grafting, activityConfigs[grafting], banner)
	}
	row := activityBuildExchanges()[banner]

	game := newGame(t)
	ctx := context.Background()
	c := newTestCommander(t, game.DB, time.Now())
	saveBuilds := func(builds, claimed uint32) {
		inTx(t, game, c.ID, func(tx *Tx) error {
			return tx.SaveActivity(ctx, db.SaveActivityParams{CommanderID: c.ID, ActivityID: banner, Data1: builds, Data2: claimed})
		})
	}
	told := func() [2]uint32 {
		list, err := game.activityList(ctx, c)
		if err != nil {
			t.Fatal(err)
		}
		for _, info := range list.GetActivityList() {
			if info.GetId() == grafting {
				return [2]uint32{info.GetData1(), info.GetData2()}
			}
		}
		t.Fatalf("activity %d isn't told at login", grafting)
		return [2]uint32{}
	}
	ships := func() int {
		all, err := game.DB.ListShipsByCommander(ctx, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, ship := range all {
			if ship.TemplateID == row.Ships[0] {
				n++
			}
		}
		return n
	}
	claim := func() uint32 {
		client := fakeClient(c.ID)
		if err := game.handleActivityOperation(client, &protobuf.CS_11202{
			ActivityId: proto.Uint32(grafting), Cmd: proto.Uint32(2), Arg1: proto.Uint32(0), Arg2: proto.Uint32(0),
		}); err != nil {
			t.Fatal(err)
		}
		reply := firstOne[*protobuf.SC_11203](t, client, 11203)
		if reply.GetResult() == 0 && (len(reply.GetAwardList()) != 1 || reply.GetAwardList()[0].GetId() != row.Ships[0]) {
			t.Errorf("the claim gives %v, not ship %d", reply.GetAwardList(), row.Ships[0])
		}
		return reply.GetResult()
	}

	if got := told(); got != [2]uint32{} {
		t.Errorf("without a build, %v is told", got)
	}
	if claim() == 0 {
		t.Error("a ship without a build")
	}
	// two reached, one claimed while it ran
	saveBuilds(2*row.Request+5, 1)
	if got := told(); got != [2]uint32{2*row.Request + 5, 1} {
		t.Errorf("told %v at login", got)
	}
	if result := claim(); result != 0 || ships() != 1 {
		t.Errorf("the claim: result %d, %d ships", result, ships())
	}
	if got := told(); got != [2]uint32{2*row.Request + 5, 2} {
		t.Errorf("told %v after the claim", got)
	}
	if claim() == 0 || ships() != 1 {
		t.Errorf("the same builds gave a second ship: %d", ships())
	}

	// while it runs, the construction gives them itself
	running := activityConfigs[banner]
	running.Time = open
	activityConfigs[banner] = running
	saveBuilds(3*row.Request, 2)
	if claim() == 0 || ships() != 1 {
		t.Error("claimed here while the construction runs")
	}
}
