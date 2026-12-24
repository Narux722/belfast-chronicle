package game

import (
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Turntable_Wheel: the wheel of Good Morning Azur Lane, whose
// button never says a place, spins once a day, gives each ship's missions
// once, and the furniture after the seventh. It refused every spin.
func TestEngine_Turntable_Wheel(t *testing.T) {
	official(t)
	const wheel, ocean = 30274, 55121
	config := openTestActivity(t, wheel, activityTypeTurntable)
	row := turningRows()[config.ConfigID]
	if row.TotalNum != 7 || len(row.TaskTable) != 7 {
		t.Fatalf("the wheel's row: %+v", row)
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	ask := func(cmd uint32) *protobuf.SC_11203 {
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(wheel), Cmd: proto.Uint32(cmd)})
	}
	var drawn []uint32
	for day := 1; day <= row.TotalNum; day++ {
		config.Time.Start = startOfDay(time.Now()).AddDate(0, 0, 1-day)
		activityConfigs[wheel] = config
		spin := ask(1)
		if spin.GetResult() != 0 || len(spin.GetNumber()) != 1 || slices.Contains(drawn, spin.GetNumber()[0]) {
			t.Fatalf("day %d: %v, after %v", day, spin, drawn)
		}
		drawn = append(drawn, spin.GetNumber()[0])
		if ask(1).GetResult() == 0 || ask(2).GetResult() == 0 {
			t.Fatalf("day %d: another spin, or this one closed, with its missions to do", day)
		}
		for _, id := range row.TaskTable[spin.GetNumber()[0]-1] {
			if _, err := game.DB.GetTask(t.Context(), db.GetTaskParams{CommanderID: c.ID, TaskID: id}); err != nil {
				t.Fatalf("day %d: the mission %d isn't there: %v", day, id, err)
			}
			if _, err := game.DB.SubmitTask(t.Context(), db.SubmitTaskParams{CommanderID: c.ID, TaskID: id, SubmitTime: uint32(time.Now().Unix())}); err != nil {
				t.Fatal(err)
			}
		}
		if closed := ask(2); closed.GetResult() != 0 {
			t.Fatalf("day %d: closing it answers %v", day, closed)
		}
		if day < row.TotalNum && ask(1).GetResult() == 0 {
			t.Fatalf("day %d: a second spin", day)
		}
	}
	if prize := ask(1); prize.GetResult() != 0 || givenOf(prize.GetAwardList(), dropTypeFurniture, ocean) != 1 {
		t.Errorf("the seven done give %v", prize)
	}
	if ask(1).GetResult() == 0 {
		t.Error("the prize was given twice")
	}
}
