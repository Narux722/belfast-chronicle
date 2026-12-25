package game

import (
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// opensAt gives an activity a window that starts at day and lasts ten.
func opensAt(t *testing.T, id uint32, day time.Time) {
	t.Helper()
	old, ok := activityConfigs[id]
	if !ok {
		t.Fatalf("no activity %d", id)
	}
	config := old
	config.Time = gamedata.Window{Start: day, End: day.AddDate(0, 0, 10)}
	activityConfigs[id] = config
	t.Cleanup(func() { activityConfigs[id] = old })
	for i, task := range taskActivities {
		if task.ID == id {
			taskActivities[i].Time = config.Time
			t.Cleanup(func() { taskActivities[i].Time = task.Time })
		}
	}
}

// TestEngine_NewDay_OpensActivities: a client that is playing at midnight gets the
// activities that open then, whole and once, with the tasks of the ones that have
// their own list, before the day's change its proxies wait for. It had to log in again.
func TestEngine_NewDay_OpensActivities(t *testing.T) {
	// far from any window of the data, so only what the test opens opens
	day := time.Date(2031, 3, 4, 0, 0, 0, 0, gamedata.Zone())
	var login, list uint32 // a 7-day login and a page with a task list of its own (TotalTaskProxy)
	for _, id := range sortedKeys(activityConfigs) {
		config := activityConfigs[id]
		if login == 0 && config.Type == activityType7DaysLogin {
			login = id
		}
		if list == 0 && slices.ContainsFunc(taskActivities, func(task activityConfig) bool { return task.ID == id }) && len(activityTaskIDs(config, day)) > 0 {
			list = id
		}
	}
	if login == 0 || list == 0 {
		t.Fatalf("no activities to try with: %d, %d", login, list)
	}
	opensAt(t, login, day)
	opensAt(t, list, day)
	game := newGame(t)
	c := newTestCommander(t, game.DB, day)

	sent := freshDay(t, game, c.ID, day)
	var told []uint32
	position := map[int]int{}
	for i, one := range sent {
		position[one.ID] = i
		if msg, ok := one.Msg.(*protobuf.SC_11201); ok {
			told = append(told, msg.GetActivityInfo().GetId())
			if stop := msg.GetActivityInfo().GetStopTime(); stop != uint32(day.AddDate(0, 0, 10).Unix()) {
				t.Errorf("%d ends at %v", msg.GetActivityInfo().GetId(), time.Unix(int64(stop), 0))
			}
		}
	}
	slices.Sort(told)
	want := []uint32{login, list}
	slices.Sort(want)
	if !slices.Equal(told, want) {
		t.Fatalf("told %v, what opens is %v", told, want)
	}
	tasks := sentOf[*protobuf.SC_20203](t, sent)
	if len(tasks.GetInfo()) != 1 || tasks.GetInfo()[0].GetActId() != list || len(tasks.GetInfo()[0].GetTasks()) != len(activityTaskIDs(activityConfigs[list], day)) {
		t.Errorf("the tasks of %d: %v", list, tasks)
	}
	if position[11201] > position[20203] || position[20203] > position[20015] {
		t.Errorf("sent in the wrong order: %v", sentIDs(sent))
	}

	for _, one := range freshDay(t, game, c.ID, day.AddDate(0, 0, 1)) {
		if msg, ok := one.Msg.(*protobuf.SC_11201); ok {
			t.Errorf("%d told again the next day", msg.GetActivityInfo().GetId())
		}
	}
}
