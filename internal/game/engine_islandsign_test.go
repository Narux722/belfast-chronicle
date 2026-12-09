package game

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestEngine_IslandSignatureOnEnter: the island sign-in's tasks
// (activity_const.ISLAND_SIGN_ID) are shown to the game at 0 while they are
// not claimed, even if the island entries counted them (the page only sends
// the unmet ones), and the page's send claims them below their target.
func TestEngine_IslandSignatureOnEnter(t *testing.T) {
	act := islandSignActivity()
	if act != 7503 {
		t.Errorf("ISLAND_SIGN_ID: %d, client 9.3.397 says 7503", act)
	}
	game := newGame(t)
	now := time.Now()
	com := newTestCommander(t, game.DB, now)
	ctx := context.Background()
	list := func() *protobuf.ACT_TASK_INIT_LIST {
		msg, err := game.activityTasksList(ctx, game.DB.Queries, com.ID, now)
		if err != nil {
			t.Fatal(err)
		}
		for _, info := range msg.GetInfo() {
			if info.GetActId() == act {
				return info
			}
		}
		return nil
	}
	info := list()
	if info == nil || len(info.GetTasks()) == 0 {
		t.Skipf("the island sign-in %d is not open with tasks", act)
	}
	var ids []uint32
	for _, task := range info.GetTasks() {
		ids = append(ids, task.GetId())
		// what the island entries counter left in the database
		if err := game.DB.SetActivityTaskProgress(ctx, db.SetActivityTaskProgressParams{CommanderID: com.ID, ActID: act, TaskID: task.GetId(), Progress: 2}); err != nil {
			t.Fatal(err)
		}
	}
	for _, task := range list().GetTasks() {
		if task.GetProgress() != 0 {
			t.Errorf("task %d shown with progress %d: the page would not send it", task.GetId(), task.GetProgress())
		}
	}
	client := fakeClient(com.ID)
	if err := game.handleSubmitActivityTasks(client, &protobuf.CS_20205{ActId: proto.Uint32(act), TaskIds: ids}); err != nil {
		t.Fatal(err)
	}
	if r := firstOne[*protobuf.SC_20206](t, client, 20206); r.GetResult() != 0 || len(r.GetAwardList()) == 0 {
		t.Fatalf("the page's send: result %d, %d rewards", r.GetResult(), len(r.GetAwardList()))
	}
	after := list()
	for _, id := range ids {
		if !slices.Contains(after.GetFinishIds(), id) {
			t.Errorf("task %d unclaimed after the send", id)
		}
	}
}
