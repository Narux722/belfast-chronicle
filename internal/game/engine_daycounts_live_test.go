package game

import (
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_NewDay_EventCounts: a commander playing through midnight is told the counts
// of the new day the client doesn't work out nor ask for: the expedition's points, the
// fireworks and the Mid-Autumn dice; an event with none isn't told.
func TestEngine_NewDay_EventCounts(t *testing.T) {
	var opened []uint32
	kinds := map[uint32]bool{}
	for id, config := range activityConfigs {
		if slices.Contains(dayCountActivities, config.Type) && !kinds[config.Type] {
			kinds[config.Type] = true
			opened = append(opened, id)
		}
	}
	if len(opened) == 0 {
		t.Skip("no event with a count of the day")
	}
	for _, id := range opened {
		openFrom(t, id, activityConfigs[id].Type, 2)
	}
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now()).ID
	day := startOfDay(time.Now()).AddDate(0, 0, 1)
	told := map[uint32]uint32{}
	last := ""
	for _, sent := range freshDay(t, game, commander, day) {
		if push, ok := sent.Msg.(*protobuf.SC_11201); ok {
			told[push.GetActivityInfo().GetId()] = push.GetActivityInfo().GetData1() + push.GetActivityInfo().GetData3()
		}
		last = string(sent.Msg.ProtoReflect().Descriptor().Name())
	}
	for _, id := range opened {
		if _, ok := told[id]; !ok {
			t.Errorf("the activity %d (type %d) isn't told at midnight", id, activityConfigs[id].Type)
		}
	}
	if last != "SC_20015" {
		t.Errorf("the new day ends with %s", last)
	}
}
