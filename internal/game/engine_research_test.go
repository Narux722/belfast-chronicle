package game

// Engine and layer tests of the Research Academy.

import (
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Research_BlueprintsOfActivity: with a PR-Catchup activity (type
// 69) open, claiming a project gives its ship's blueprints up to obtain_max,
// and data1 keeps the count, as the client adds it
// (finishtechnologycommand.lua: data1 + catchupact_list). The data is C:
// 51688 (Bayard) gives item 42065 (activity_template config_client.itemid)
// up to 30 (activity_event_blueprint_catchup 38 obtain_max).
func TestEngine_Research_BlueprintsOfActivity(t *testing.T) {
	acts := blueprintCatchupActs()
	bayard, ok := acts[51688]
	if !ok || bayard.item != 42065 || bayard.max != 30 {
		t.Fatalf("51688: %+v (ok %v), the client says item 42065 and cap 30", bayard, ok)
	}
	// an open test activity 69 with 51688's data (the real one is retired by
	// table_overrides.json), alone: the catch-up ones the active rotation has
	// open are set aside while the test lasts (the server handles one at a
	// time)
	const id = 999069
	others := map[uint32]blueprintCatchupAct{}
	for k, v := range acts {
		others[k] = v
		delete(acts, k)
	}
	activityConfigs[id] = activityConfig{ID: id, Type: activityTypeBlueprintCatchup, Time: gamedata.Window{Always: true}}
	acts[id] = bayard
	defer func() {
		delete(activityConfigs, id)
		delete(acts, id)
		for k, v := range others {
			acts[k] = v
		}
	}()
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	blueprints := func(units uint32) uint32 {
		var drops []*protobuf.DROPINFO
		inTx(t, game, c.ID, func(tx *Tx) (err error) {
			drops, err = tx.researchActivityCatchupDrop(units, time.Now())
			return err
		})
		n := uint32(0)
		for _, d := range drops {
			if d.GetType() != dropTypeItem || d.GetId() != 42065 {
				t.Fatalf("drop %v, the client expects item 42065", d)
			}
			n += d.GetNumber()
		}
		return n
	}
	for i, tc := range []struct{ units, wait uint32 }{
		{0, 0},   // the layer off: none
		{12, 12}, // 12
		{12, 12}, // 24
		{12, 6},  // the cap: 30
		{12, 0},  // full
	} {
		if got := blueprints(tc.units); got != tc.wait {
			t.Errorf("claim %d (%d blueprints asked for): %d, expected %d", i, tc.units, got, tc.wait)
		}
	}
	state, err := activityState(t.Context(), game.DB.Queries, c.ID, activityConfigs[id])
	if err != nil {
		t.Fatal(err)
	}
	if state.Data1 != 30 {
		t.Errorf("data1 = %d, the game counts 30", state.Data1)
	}
}
