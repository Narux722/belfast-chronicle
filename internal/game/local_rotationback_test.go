//go:build !core

package game

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
)

// TestLocal_Rotation_BackToTheOldNumbersAndAgain: a base that goes back to the version
// before, with its numbers, and comes to the new one again has all that was done in the
// rotation being played, before going back and while it was back.
func TestLocal_Rotation_BackToTheOldNumbersAndAgain(t *testing.T) {
	const played, alone, neighbour = 5047, 5321, 5105
	rotations := func(played, other string, was bool) []gamedata.RotationEntry {
		a := gamedata.RotationEntry{ID: played, Events: []gamedata.RotationEvent{{Name: "a", Activities: []uint32{5047, 5321}}}}
		b := gamedata.RotationEntry{ID: other, Events: []gamedata.RotationEvent{{Name: "b", Activities: []uint32{5105}}}}
		if was {
			a.Was, b.Was = "r08", "r09"
		}
		return []gamedata.RotationEntry{a, b}
	}
	old := gamedata.RotationConfig{Active: "r08", Generation: "old", Rotations: rotations("r08", "r09", false)}
	fresh := gamedata.RotationConfig{Active: "r14", Generation: "new", Renumbers: "old", Rotations: rotations("r14", "r15", true)}
	store := newBase(t)
	commander := int64(newTestCommander(t, store, time.Now()).ID)
	at := time.Unix(1_800_000_000, 0)
	start := func(config gamedata.RotationConfig) {
		t.Helper()
		at = at.Add(time.Hour)
		err := store.InTx(context.Background(), func(q *db.Queries) error {
			if err := renumberRotations(context.Background(), q, config, at); err != nil {
				return err
			}
			if err := switchRotation(context.Background(), q, config, at); err != nil {
				return err
			}
			return mergeReplaced(context.Background(), q, config, at)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	activity := func(id, data1 int64) db.SlotRow {
		return db.SlotRow{"commander_id": commander, "activity_id": id, "data1": data1, "data2": int64(0), "data3": int64(0), "data4": int64(0), "data1_list": "[]", "str_data1": ""}
	}
	check := func(when string, want map[int64]int64) {
		t.Helper()
		got := map[int64]int64{}
		for _, row := range rowsOf(t, store, "commander_activities", "activity_id", played, alone, neighbour) {
			got[slotInt(row["activity_id"])] = slotInt(row["data1"])
		}
		if len(got) != len(want) {
			t.Errorf("%s: %v, want %v", when, got, want)
		}
		for id, data1 := range want {
			if got[id] != data1 {
				t.Errorf("%s: %d has %d, want %d", when, id, got[id], data1)
			}
		}
	}
	start(old)
	start(fresh)
	seed(t, store, "commander_activities", activity(played, 50), activity(alone, 7))
	start(old) // back: it is another rotation for that version, and starts empty
	check("back", map[int64]int64{})
	seed(t, store, "commander_activities", activity(played, 9))
	for range 2 {
		start(fresh)
		check("again", map[int64]int64{played: 50, alone: 7})
	}
	other := fresh
	other.Active = "r15"
	start(other)
	check("in another", map[int64]int64{})
	start(fresh)
	check("from another", map[int64]int64{played: 50, alone: 7})
}

// TestLocal_Rotation_ReplacedStageLeavesTheStory: an extra stage that stands in for
// another has no missions: the numbers of its score aren't the main story's, and a start
// with nothing to move keeps nothing apart.
func TestLocal_Rotation_ReplacedStageLeavesTheStory(t *testing.T) {
	const extraChapterRank = 36 // ACTIVITY_TYPE_EXTRA_CHAPTER_RANK
	var from, to activityConfig
	for _, a := range activityConfigs {
		for _, b := range activityConfigs {
			if a.Type == extraChapterRank && b.Type == a.Type && a.ID < b.ID && !anotherRun(a, b) && len(checkIDs(a.ConfigData)) > 4 {
				if from.ID == 0 || a.ID < from.ID || a.ID == from.ID && b.ID < to.ID {
					from, to = a, b
				}
			}
		}
	}
	if from.ID == 0 {
		t.Skip("the data has no two extra stages")
	}
	story := checkIDs(from.ConfigData)[2]
	if _, ok := taskConfigs[story]; !ok {
		t.Fatalf("%d isn't a mission", story)
	}
	store := newBase(t)
	commander := int64(newTestCommander(t, store, time.Now()).ID)
	seed(t, store, "commander_tasks", db.SlotRow{"commander_id": commander, "task_id": int64(story), "progress": int64(1), "accept_time": int64(5), "submit_time": int64(77)})
	for name, rotation := range map[string]gamedata.RotationEntry{
		"replaced": {ID: "rA", Events: []gamedata.RotationEvent{{Name: "a", Activities: []uint32{to.ID}}}, Replaced: map[string]uint32{strconv.Itoa(int(from.ID)): to.ID}},
		"dropped":  {ID: "rA", Dropped: []uint32{from.ID}},
	} {
		config := gamedata.RotationConfig{Active: "rA", Generation: "test", Rotations: []gamedata.RotationEntry{rotation}}
		err := store.InTx(context.Background(), func(q *db.Queries) error {
			if err := mergeReplaced(context.Background(), q, config, time.Now()); err != nil {
				return err
			}
			keys, err := q.LocalSettingKeys(context.Background(), rotationOldSlotPrefix)
			if len(keys) != 0 {
				t.Errorf("%s: kept apart %v", name, keys)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		if rows := rowsOf(t, store, "commander_tasks", "task_id", story); len(rows) != 1 || slotInt(rows[0]["submit_time"]) != 77 {
			t.Errorf("%s: the mission %d of the main story is %v", name, story, rows)
		}
	}
}
