package game

// Activity oracles.

import (
	"sort"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestOracle_Activities_Closed: what the game expects when it operates on an
// activity that already ended (controller/command/activity/
// activityoperationcommand.lua, 11203's callback):
//   - in the constructions (ACTIVITY_TYPE_BUILDSHIP_1 and NEWSERVER_BUILD),
//     result 1 shows "activity_build_end_tip";
//   - in the rest, result 3 or 4 shows "common_activity_end" ("This event
//     has already ended"); any other, "activity_op_error" with the code.
//
// The engine uses 3 (error_message 3, "Time Out.": the activity's window
// passed). Before it answered 1 in every case.
func TestOracle_Activities_Closed(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	now := time.Now()
	ids := make([]uint32, 0, len(activityConfigs))
	for id := range activityConfigs {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	var closed, construction uint32
	for _, id := range ids {
		if _, open := openActivity(id, now); open {
			continue
		}
		if isActivityBuild(activityConfigs[id].Type) {
			if construction == 0 {
				construction = id
			}
		} else if closed == 0 {
			closed = id
		}
	}
	if closed == 0 || construction == 0 {
		t.Fatalf("no closed activities to test (%d, %d)", closed, construction)
	}
	for _, tc := range []struct {
		id     uint32
		wait uint32
	}{
		{closed, 3},      // common_activity_end
		{construction, 1}, // activity_build_end_tip
	} {
		client := fakeClient(c.ID)
		req := &protobuf.CS_11202{ActivityId: proto.Uint32(tc.id), Cmd: proto.Uint32(1)}
		if err := game.handleActivityOperation(client, req); err != nil {
			t.Fatal(err)
		}
		r := firstOne[*protobuf.SC_11203](t, client, 11203)
		if r.GetResult() != tc.wait {
			t.Errorf("activity %d (type %d) closed: result %d, the game expects %d",
				tc.id, activityConfigs[tc.id].Type, r.GetResult(), tc.wait)
		}
	}
}
