//go:build !core

package game

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
)

// TestLocal_Rotation_ReplacedPagesAreTheSame: in the file of the repo, the pages that
// stand in for another are the same page: open in their rotation, which no longer
// opens the other, with the same missions in the same order and what each gives.
func TestLocal_Rotation_ReplacedPagesAreTheSame(t *testing.T) {
	config, _, ok, err := gamedata.ReadRotation()
	if err != nil || !ok {
		t.Skip("no event_rotation.json")
	}
	pairs := 0
	for _, rotation := range config.Rotations {
		opened := map[uint32]bool{}
		for _, event := range rotation.Events {
			for _, id := range event.Activities {
				opened[id] = true
			}
		}
		for id, to := range rotation.Replaced {
			pairs++
			n, err := strconv.ParseUint(id, 10, 32)
			if err != nil {
				t.Fatalf("%s: %q is no activity", rotation.ID, id)
			}
			from := uint32(n)
			if opened[from] || !opened[to] {
				t.Errorf("%s: %d is open %v and %d, which stands in for it, %v", rotation.ID, from, opened[from], to, opened[to])
			}
			a, b := activityConfigs[from], activityConfigs[to]
			if a.ID == 0 || b.ID == 0 || a.Type != b.Type {
				t.Errorf("%s: %d and %d are not of one type", rotation.ID, from, to)
				continue
			}
			if a.Type == activityTypePTOther {
				one, two := framePoints(a), framePoints(b)
				if len(one) == 0 || len(one) != len(two) {
					t.Errorf("%s: the frames of %d and %d have %d and %d tasks", rotation.ID, from, to, len(one), len(two))
				}
				for task, points := range one {
					if two[task] != points {
						t.Errorf("%s: task %d gives %d points in %d and %d in %d", rotation.ID, task, points, from, two[task], to)
					}
				}
				continue
			}
			one, two := checkIDs(a.ConfigData), checkIDs(b.ConfigData)
			if len(one) == 0 || len(one) != len(two) {
				t.Errorf("%s: %d and %d list %d and %d missions", rotation.ID, from, to, len(one), len(two))
				continue
			}
			for i := range one {
				x, y := taskConfigs[one[i]], taskConfigs[two[i]]
				if x.TargetNum != y.TargetNum || !slices.EqualFunc(x.awards, y.awards, slices.Equal[[]uint32]) {
					t.Errorf("%s: mission %d of %d is not mission %d of %d", rotation.ID, one[i], from, two[i], to)
				}
			}
		}
	}
	t.Logf("%d pages", pairs)
}

// TestLocal_Rotation_ReplacedPageKeepsWhatWasDone: what was done in the page that
// leaves is in the one that stays: the greater progress, and what was claimed in
// either, claimed. Once: a second start changes nothing, and its rows are kept apart.
func TestLocal_Rotation_ReplacedPageKeepsWhatWasDone(t *testing.T) {
	const list, listStays, frame, frameStays = 5699, 1000049, 5700, 1000048 // Return From the Beyond; the frame of Substellar Crepuscule
	if activityConfigs[list].ID == 0 || activityConfigs[frameStays].ID == 0 {
		t.Skip("the data has no Substellar Crepuscule")
	}
	old, stays := checkIDs(activityConfigs[list].ConfigData), checkIDs(activityConfigs[listStays].ConfigData)
	points := framePoints(activityConfigs[frame])
	var frameTasks []uint32
	for task := range points {
		frameTasks = append(frameTasks, task)
	}
	slices.Sort(frameTasks)
	if len(old) < 4 || len(old) != len(stays) || len(frameTasks) < 3 {
		t.Fatalf("%d and %d missions, %d tasks of the frame", len(old), len(stays), len(frameTasks))
	}
	config := gamedata.RotationConfig{Active: "rA", Generation: "test", Rotations: []gamedata.RotationEntry{{
		ID:       "rA",
		Events:   []gamedata.RotationEvent{{Name: "a", Activities: []uint32{listStays, frameStays}}},
		Replaced: map[string]uint32{strconv.Itoa(list): listStays, strconv.Itoa(frame): frameStays},
	}}}
	store := newBase(t)
	commander := int64(newTestCommander(t, store, time.Now()).ID)
	task := func(id uint32, progress, claimed int64) db.SlotRow {
		return db.SlotRow{"commander_id": commander, "task_id": int64(id), "progress": progress, "accept_time": int64(5), "submit_time": claimed}
	}
	activity := func(id uint32, data1, data2, data3 int64) db.SlotRow {
		return db.SlotRow{"commander_id": commander, "activity_id": int64(id), "data1": data1, "data2": data2, "data3": data3, "data4": int64(0), "data1_list": "[]", "str_data1": ""}
	}
	reached := func(act, id uint32, claimed bool) db.SlotRow {
		return db.SlotRow{"commander_id": commander, "act_id": int64(act), "task_id": int64(id), "progress": int64(1), "finished": claimed}
	}
	seed(t, store, "commander_tasks",
		task(old[0], 10, 77), task(stays[0], 3, 0), // claimed in the one that leaves
		task(old[1], 2, 0), task(stays[1], 10, 88), // and in the one that stays
		task(old[2], 9, 0), task(stays[2], 4, 0), // reached, not claimed
		task(old[3], 1, 0)) // the other never got to it
	a, b, c := frameTasks[0], frameTasks[1], frameTasks[2]
	seed(t, store, "commander_activity_tasks",
		reached(frame, a, true), reached(frame, b, true), // the first only here
		reached(frameStays, b, true), reached(frameStays, c, true))
	seed(t, store, "commander_activities",
		activity(list, 100, 0, 7), activity(listStays, 200, 0, 3),
		activity(frame, points[a]+points[b], 0, 0), activity(frameStays, points[b]+points[c], 1, 0))

	merge := func() {
		t.Helper()
		err := store.InTx(context.Background(), func(q *db.Queries) error {
			return mergeReplaced(context.Background(), q, config, time.Unix(1_800_000_000, 0))
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	check := func(when string) {
		t.Helper()
		got := map[uint32][2]int64{}
		for _, row := range rowsOf(t, store, "commander_tasks", "task_id", append(slices.Clone(old[:4]), stays[:4]...)...) {
			got[uint32(slotInt(row["task_id"]))] = [2]int64{slotInt(row["progress"]), slotInt(row["submit_time"])}
		}
		want := map[uint32][2]int64{stays[0]: {10, 77}, stays[1]: {10, 88}, stays[2]: {9, 0}, stays[3]: {1, 0}}
		for id, row := range want {
			if got[id] != row {
				t.Errorf("%s: mission %d has %v, want %v", when, id, got[id], row)
			}
		}
		if len(got) != len(want) {
			t.Errorf("%s: %v, the missions of the page that leaves should be gone", when, got)
		}
		done := map[uint32]bool{}
		for _, row := range rowsOf(t, store, "commander_activity_tasks", "act_id", frame, frameStays) {
			if slotInt(row["act_id"]) != frameStays {
				t.Errorf("%s: a task of the frame that leaves is still there: %v", when, row)
			}
			done[uint32(slotInt(row["task_id"]))] = slotInt(row["finished"]) == 1
		}
		if !done[a] || !done[b] || !done[c] || len(done) != 3 {
			t.Errorf("%s: the frame's tasks claimed are %v", when, done)
		}
		rows := map[uint32]db.SlotRow{}
		for _, row := range rowsOf(t, store, "commander_activities", "activity_id", list, listStays, frame, frameStays) {
			rows[uint32(slotInt(row["activity_id"]))] = row
		}
		if len(rows) != 2 || slotInt(rows[listStays]["data3"]) != 7 {
			t.Errorf("%s: the list's page is %v", when, rows)
		}
		if got, want := slotInt(rows[frameStays]["data1"]), points[a]+points[b]+points[c]; got != want || slotInt(rows[frameStays]["data2"]) != 1 {
			t.Errorf("%s: the frame has %d points and claimed %v, want %d and 1", when, got, rows[frameStays]["data2"], want)
		}
	}
	merge()
	check("first start")
	merge()
	check("second start")
	apart := false
	err := store.InTx(context.Background(), func(q *db.Queries) error {
		raw, err := q.GetLocalSetting(context.Background(), rotationSlotKey(rotationOldSlotPrefix+time.Unix(1_800_000_000, 0).Format("20060102-150405")+"/", "test", "rA/"+strconv.Itoa(list)))
		apart = strings.Contains(string(raw), "commander_tasks")
		return err
	})
	if err != nil || !apart {
		t.Errorf("the rows of the page that leaves were not kept apart (%v)", err)
	}
}

// TestLocal_Rotation_ReplacedPageOfAnotherSlot: a page two rotations had, done in one
// and saved with it: the one that stays has it claimed even if the other rotation is
// not played again, and that slot no longer holds it.
func TestLocal_Rotation_ReplacedPageOfAnotherSlot(t *testing.T) {
	const gone, stays, neighbour = 50323, 5105, 5047 // Beneath Clear, Starry Skies, and a page of the other rotation
	old, own := checkIDs(activityConfigs[gone].ConfigData), checkIDs(activityConfigs[stays].ConfigData)
	if len(old) == 0 || len(old) != len(own) {
		t.Skip("the data has no Beneath Clear, Starry Skies")
	}
	before := gamedata.RotationConfig{Active: "rB", Generation: "test", Rotations: []gamedata.RotationEntry{
		{ID: "rA", Events: []gamedata.RotationEvent{{Name: "a", Activities: []uint32{stays}}}},
		{ID: "rB", Events: []gamedata.RotationEvent{{Name: "b", Activities: []uint32{gone, neighbour}}}},
	}}
	after := before
	after.Active = "rA"
	after.Rotations = []gamedata.RotationEntry{
		{ID: "rA", Events: before.Rotations[0].Events, Replaced: map[string]uint32{strconv.Itoa(gone): stays}},
		{ID: "rB", Events: []gamedata.RotationEvent{{Name: "b", Activities: []uint32{neighbour}}}},
	}
	store := newBase(t)
	commander := int64(newTestCommander(t, store, time.Now()).ID)
	change(t, store, before)
	seed(t, store, "commander_tasks", db.SlotRow{"commander_id": commander, "task_id": int64(old[0]), "progress": int64(10), "accept_time": int64(5), "submit_time": int64(77)})
	for _, id := range []int64{gone, neighbour} {
		seed(t, store, "commander_activities", db.SlotRow{"commander_id": commander, "activity_id": id, "data1": int64(9), "data2": int64(0), "data3": int64(7), "data4": int64(0), "data1_list": "[]", "str_data1": ""})
	}
	for range 2 {
		err := store.InTx(context.Background(), func(q *db.Queries) error {
			if err := switchRotation(context.Background(), q, after, time.Now()); err != nil {
				return err
			}
			return mergeReplaced(context.Background(), q, after, time.Now())
		})
		if err != nil {
			t.Fatal(err)
		}
		rows := rowsOf(t, store, "commander_tasks", "task_id", old[0], own[0])
		if len(rows) != 1 || slotInt(rows[0]["task_id"]) != int64(own[0]) || slotInt(rows[0]["submit_time"]) != 77 {
			t.Errorf("the mission claimed in the other rotation is %v, want %d claimed", rows, own[0])
		}
	}
	change(t, store, before) // the other rotation again, with the file of before: what is left in its slot
	if rows := rowsOf(t, store, "commander_activities", "activity_id", gone, neighbour); len(rows) != 1 || slotInt(rows[0]["activity_id"]) != neighbour {
		t.Errorf("the slot of the other rotation gave back %v, want only %d", rows, neighbour)
	}
}

// TestLocal_Rotation_ActivityTakesItsStateAlong: an activity that is in another rotation
// now, one that was split or one that was in the wrong season, has there what was done
// in it, with its mini-game, and what the other rotation keeps stays in its slot.
func TestLocal_Rotation_ActivityTakesItsStateAlong(t *testing.T) {
	const moved, stays, hub = 5047, 5321, 50 // a mini-game and its hub, and a page of the other rotation
	if activityConfigs[moved].ConfigID != hub {
		t.Skipf("activity %d has hub %d", moved, activityConfigs[moved].ConfigID)
	}
	before := gamedata.RotationConfig{Active: "rB", Generation: "test", Rotations: []gamedata.RotationEntry{
		{ID: "rA"}, {ID: "rB", Events: []gamedata.RotationEvent{{Name: "b", Activities: []uint32{moved, stays}}}},
	}}
	after := gamedata.RotationConfig{Active: "rA", Generation: "test", Rotations: []gamedata.RotationEntry{
		{ID: "rA", Events: []gamedata.RotationEvent{{Name: "a", Activities: []uint32{moved}}}},
		{ID: "rB", Events: []gamedata.RotationEvent{{Name: "b", Activities: []uint32{stays}}}},
	}}
	store := newBase(t)
	commander := int64(newTestCommander(t, store, time.Now()).ID)
	change(t, store, before)
	for _, id := range []int64{moved, stays} {
		seed(t, store, "commander_activities", db.SlotRow{"commander_id": commander, "activity_id": id, "data1": int64(7), "data2": int64(0), "data3": int64(0), "data4": int64(0), "data1_list": "[]", "str_data1": ""})
	}
	seed(t, store, "commander_minigame_hubs", db.SlotRow{"commander_id": commander, "hub_id": int64(hub), "used_cnt": int64(3), "ultimate": int64(0), "opened_at": int64(0)})
	for range 2 {
		err := store.InTx(context.Background(), func(q *db.Queries) error {
			if err := switchRotation(context.Background(), q, after, time.Now()); err != nil {
				return err
			}
			return mergeReplaced(context.Background(), q, after, time.Now())
		})
		if err != nil {
			t.Fatal(err)
		}
		if rows := rowsOf(t, store, "commander_activities", "activity_id", moved, stays); len(rows) != 1 || slotInt(rows[0]["activity_id"]) != moved || slotInt(rows[0]["data1"]) != 7 {
			t.Errorf("the rotation that has the activity now sees %v", rows)
		}
		if rows := rowsOf(t, store, "commander_minigame_hubs", "hub_id", hub); len(rows) != 1 || slotInt(rows[0]["used_cnt"]) != 3 {
			t.Errorf("its mini-game is %v", rows)
		}
	}
	after.Active = "rB"
	change(t, store, after)
	if rows := rowsOf(t, store, "commander_activities", "activity_id", moved, stays); len(rows) != 1 || slotInt(rows[0]["activity_id"]) != stays {
		t.Errorf("the other rotation comes back with %v, want its own page", rows)
	}
}

// TestLocal_Rotation_SlotTablesHaveWholeKeys: two rows are the same thing by the
// table's key, which mergeRows reads as numbers.
func TestLocal_Rotation_SlotTablesHaveWholeKeys(t *testing.T) {
	store := newBase(t)
	for _, entry := range rotationSlotTables {
		var keys []string
		err := store.InTx(context.Background(), func(q *db.Queries) error {
			var err error
			keys, err = q.KeyColumns(context.Background(), entry.table)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		// the auction's is one row a commander, and one rotation has it
		if !slices.Contains(keys, entry.column) && entry.table != "commander_auction" {
			t.Errorf("%s: its key %v has no %s", entry.table, keys, entry.column)
		}
		for _, key := range keys {
			if strings.HasSuffix(key, "name") || strings.HasPrefix(key, "str_") {
				t.Errorf("%s: %s isn't a number", entry.table, key)
			}
		}
	}
}
