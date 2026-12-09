package game

// The day change: what the server pushes at midnight to a client that is
// playing (newDay): the dailies accepted before the new day are given again,
// only once per day, on Monday the weeklies start again, and SC_20015 goes
// at the end so the client runs its day change right away.

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// freshDay runs newDay for day with a fake client and returns what was sent.
func freshDay(t *testing.T, game *Game, commanderID uint32, day time.Time) []sentOne {
	t.Helper()
	client := fakeClient(commanderID)
	if err := game.newDay(client, day); err != nil {
		t.Fatal(err)
	}
	return sentPackets(t, client)
}

func typeList(sends []sentOne) []string {
	var out []string
	for _, e := range sends {
		out = append(out, string(e.Msg.ProtoReflect().Descriptor().Name()))
	}
	return out
}

// TestEngine_Clock_ChangeOfDay: on a Tuesday with the dailies accepted, the
// change to Wednesday gives them again (SC_20004 and SC_20003, accepted at
// midnight) and ends with SC_20015; repeating the same day does not give
// them again; the change to Monday starts the weeklies (SC_20101).
func TestEngine_Clock_ChangeOfDay(t *testing.T) {
	if !dailyTasks.on || len(dailyTasks.ids) == 0 {
		t.Skip("no dailies in the data")
	}
	zone := gamedata.Zone()
	tuesday := time.Date(2026, 12, 1, 12, 0, 0, 0, zone)
	if tuesday.Weekday() != time.Tuesday {
		t.Fatalf("%v is not a Tuesday", tuesday)
	}
	game := newGame(t)
	cmd := newTestCommander(t, game.DB, tuesday).ID
	ctx := context.Background()
	if _, err := acceptTasks(ctx, game.DB.Queries, cmd, dailyTasks.ids, uint32(tuesday.Unix())); err != nil {
		t.Fatal(err)
	}
	// the commander's week is recorded on the first change
	if _, err := game.resetWeekIfDue(ctx, cmd, tuesday); err != nil {
		t.Fatal(err)
	}

	wednesday := nextDay(tuesday)
	sends := freshDay(t, game, cmd, wednesday)
	names := typeList(sends)
	if len(names) == 0 || names[len(names)-1] != "SC_20015" {
		t.Fatalf("the day change does not end with SC_20015: %v", names)
	}
	var removed []uint32
	for _, e := range sends {
		if m, ok := e.Msg.(*protobuf.SC_20004); ok {
			removed = append(removed, m.GetIdList()...)
		}
	}
	for _, id := range dailyTasks.ids {
		if !slices.Contains(removed, id) {
			t.Errorf("daily %d was not given again (SC_20004 %v)", id, removed)
		}
		task, err := game.DB.GetTask(ctx, db.GetTaskParams{CommanderID: cmd, TaskID: id})
		if err != nil || int64(task.AcceptTime) != wednesday.Unix() {
			t.Errorf("daily %d: accepted %d (%v), expected midnight %d", id, task.AcceptTime, err, wednesday.Unix())
		}
	}
	if slices.Contains(names, "SC_20101") {
		t.Error("on a Wednesday the weeklies do not start")
	}

	other := typeList(freshDay(t, game, cmd, wednesday))
	if slices.Contains(other, "SC_20004") || slices.Contains(other, "SC_20003") {
		t.Errorf("the same day twice gave the dailies again: %v", other)
	}

	monday := time.Date(2026, 12, 7, 0, 0, 0, 0, zone)
	if got := typeList(freshDay(t, game, cmd, monday)); !slices.Contains(got, "SC_20101") {
		t.Errorf("on Monday the weeklies did not start: %v", got)
	}
}
