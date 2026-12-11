//go:build !core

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

// TestLocal_UnlockedEvents_ListSaved: a task list (type 18, 5140 of r05)
// saved when its window started today, with event_unlock.json on and the
// window moved 60 days back, delivers the 7 days and the game receives the
// new start (data1). Off, it keeps delivering one day per day from what was
// saved.
func TestLocal_UnlockedEvents_ListSaved(t *testing.T) {
	for _, tc := range []struct {
		name    string
		config  string
		septimo bool
	}{
		{"on", `{"enabled": true, "days": 60}`, true},
		{"off", `{"enabled": false, "days": 60}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			withConfig(t, "event_unlock.json", text(tc.config), nil)
			old, ok := activityConfigs[5140]
			if !ok || old.Type != activityTypeTaskList {
				t.Fatalf("5140: %+v", old)
			}
			t.Cleanup(func() { activityConfigs[5140] = old })
			days := taskListDays(old)
			if len(days) != 7 {
				t.Fatalf("5140 with %d days", len(days))
			}
			today := startOfDay(time.Now())
			open := func(from time.Time) {
				c := old
				c.Time = gamedata.Window{Start: from, End: today.AddDate(0, 0, 30)}
				activityConfigs[5140] = c
			}
			game := newGame(t)
			com := newTestCommander(t, game.DB, time.Now())
			request := func() {
				if r := operate(t, game, com.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5140), Cmd: proto.Uint32(1)}); r.GetResult() != 0 {
					t.Fatalf("cmd 1: result %d", r.GetResult())
				}
			}
			// the rotation was activated today: the game asks for the list and it stays saved
			open(today)
			request()
			// then the windows start 60 days earlier (event_unlock)
			open(today.AddDate(0, 0, -60))
			request()
			_, err := game.DB.GetTask(context.Background(), db.GetTaskParams{CommanderID: com.ID, TaskID: days[6][0]})
			if got := err == nil; got != tc.septimo {
				t.Errorf("the day 7 task (%d) delivered: %v, expected %v", days[6][0], got, tc.septimo)
			}
		})
	}
}
