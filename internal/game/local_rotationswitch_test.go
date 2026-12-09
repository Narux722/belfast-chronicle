//go:build !core

package game

import (
	"context"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// rotationOfTest builds a configuration with two rotations that share hub 50
// (Sail Boat): rA with minigame 5047 and mission list 5625, rB with minigame
// 5626.
func rotationOfTest(active string) gamedata.RotationConfig {
	return gamedata.RotationConfig{
		Active:     active,
		Generation: "test",
		Rotations: []gamedata.RotationEntry{
			{ID: "rA", Events: []gamedata.RotationEvent{{Name: "a", Activities: []uint32{5047, 5625}}}},
			{ID: "rB", Events: []gamedata.RotationEvent{{Name: "b", Activities: []uint32{5626}}}},
		},
	}
}

// rowsOf counts a table's live rows for some ids (it takes them out and puts
// them back).
func rowsOf(t *testing.T, store *db.Store, table, column string, ids ...uint32) []db.SlotRow {
	t.Helper()
	var rows []db.SlotRow
	err := store.InTx(context.Background(), func(q *db.Queries) error {
		var err error
		if rows, err = q.TakeRows(context.Background(), table, column, ids, nil); err != nil {
			return err
		}
		return q.PutRows(context.Background(), table, rows)
	})
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func change(t *testing.T, store *db.Store, config gamedata.RotationConfig) {
	t.Helper()
	err := store.InTx(context.Background(), func(q *db.Queries) error {
		return switchRotation(context.Background(), q, config, time.Now())
	})
	if err != nil {
		t.Fatal(err)
	}
}

func seed(t *testing.T, store *db.Store, table string, rows ...db.SlotRow) {
	t.Helper()
	err := store.InTx(context.Background(), func(q *db.Queries) error {
		return q.PutRows(context.Background(), table, rows)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// On changing rotation the state of the events of the one left goes to its
// slot and comes back on resuming it; what two rotations share (hub 50)
// stays one per rotation; --restart sets aside what was saved without
// restoring it.
func TestLocal_Rotation_ChangeOfSlot(t *testing.T) {
	if _, ok := activityConfigs[5047]; !ok {
		t.Skip("no activity 5047 in the data")
	}
	store := newBase(t)
	commander := newTestCommander(t, store, time.Now())
	id := int64(commander.ID)

	// first run with slots: nothing to save, rA stays as the current one
	change(t, store, rotationOfTest("rA"))
	seed(t, store, "commander_activities", db.SlotRow{"commander_id": id, "activity_id": int64(5047), "data1": int64(7), "data2": int64(0), "data3": int64(0), "data4": int64(0), "data1_list": "", "str_data1": ""})
	seed(t, store, "commander_minigame_hubs", db.SlotRow{"commander_id": id, "hub_id": int64(50), "used_cnt": int64(3), "ultimate": int64(0), "opened_at": int64(0)})
	task := activityConfigs[5625].tasks
	if len(task) == 0 {
		t.Fatal("5625 brings no tasks")
	}
	seed(t, store, "commander_tasks", db.SlotRow{"commander_id": id, "task_id": int64(task[0]), "progress": int64(2), "accept_time": int64(100), "submit_time": int64(0)})
	// a task that belongs to no rotation does not move
	seed(t, store, "commander_tasks", db.SlotRow{"commander_id": id, "task_id": int64(7201), "progress": int64(1), "accept_time": int64(100), "submit_time": int64(0)})

	// rA -> rB: rA's things leave the live tables
	change(t, store, rotationOfTest("rB"))
	if n := len(rowsOf(t, store, "commander_activities", "activity_id", 5047)); n != 0 {
		t.Errorf("activity 5047 is still live after leaving rA: %d rows", n)
	}
	if n := len(rowsOf(t, store, "commander_minigame_hubs", "hub_id", 50)); n != 0 {
		t.Errorf("rA's hub 50 is still live in rB: %d rows", n)
	}
	if n := len(rowsOf(t, store, "commander_tasks", "task_id", task[0])); n != 0 {
		t.Errorf("rA's task %d is still live in rB", task[0])
	}
	if n := len(rowsOf(t, store, "commander_tasks", "task_id", 7201)); n != 1 {
		t.Errorf("daily task 7201 moved with the rotation: %d rows", n)
	}
	// in rB hub 50 starts from zero and advances on its own
	seed(t, store, "commander_minigame_hubs", db.SlotRow{"commander_id": id, "hub_id": int64(50), "used_cnt": int64(9), "ultimate": int64(1), "opened_at": int64(0)})

	// rB -> rA: rA's things come back, rB's stay saved
	change(t, store, rotationOfTest("rA"))
	hub := rowsOf(t, store, "commander_minigame_hubs", "hub_id", 50)
	if len(hub) != 1 || hub[0]["used_cnt"] != int64(3) {
		t.Errorf("rA's hub 50 did not come back as it was: %v", hub)
	}
	act := rowsOf(t, store, "commander_activities", "activity_id", 5047)
	if len(act) != 1 || act[0]["data1"] != int64(7) {
		t.Errorf("activity 5047 did not come back as it was: %v", act)
	}
	if n := len(rowsOf(t, store, "commander_tasks", "task_id", task[0])); n != 1 {
		t.Errorf("task %d did not come back with rA", task[0])
	}

	// the same rotation again: nothing changes
	change(t, store, rotationOfTest("rA"))
	if hub := rowsOf(t, store, "commander_minigame_hubs", "hub_id", 50); len(hub) != 1 || hub[0]["used_cnt"] != int64(3) {
		t.Errorf("starting again with the same rotation touched the hub: %v", hub)
	}

	// rA -> rB: rB's hub comes back with its own
	change(t, store, rotationOfTest("rB"))
	if hub := rowsOf(t, store, "commander_minigame_hubs", "hub_id", 50); len(hub) != 1 || hub[0]["used_cnt"] != int64(9) {
		t.Errorf("rB's hub 50 did not come back as it was: %v", hub)
	}

	// starting rA anew while in rB: rA's saved state is not restored
	other := rotationOfTest("rA")
	other.Restart.ID, other.Restart.Token = "rA", "token-1"
	change(t, store, other)
	if n := len(rowsOf(t, store, "commander_activities", "activity_id", 5047)); n != 0 {
		t.Errorf("rA started again brought its old state: %d rows", n)
	}
	// the same token does not start again: what is played afterwards stays
	seed(t, store, "commander_minigame_hubs", db.SlotRow{"commander_id": id, "hub_id": int64(50), "used_cnt": int64(1), "ultimate": int64(0), "opened_at": int64(0)})
	change(t, store, other)
	if hub := rowsOf(t, store, "commander_minigame_hubs", "hub_id", 50); len(hub) != 1 || hub[0]["used_cnt"] != int64(1) {
		t.Errorf("the restart token was applied twice: %v", hub)
	}
	// and what was set aside is still in the database (nothing is lost)
	err := store.InTx(context.Background(), func(q *db.Queries) error {
		var current rotationCurrent
		if _, err := readSlotJSON(context.Background(), q, rotationCurrentKey, &current); err != nil {
			return err
		}
		if current.ID != "rA" || current.Generation != "test" {
			t.Errorf("the saved current rotation is %+v", current)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// A sortie in progress on a map of an event that is not open is closed on
// changing rotation; a campaign one stays.
func TestLocal_Rotation_SortieInMapClosed(t *testing.T) {
	var closed uint32
	for chapter, activity := range chapterActIDs() {
		if activity == 0 {
			continue
		}
		if _, open := openActivity(activity, time.Now()); !open {
			closed = chapter
			break
		}
	}
	if closed == 0 {
		t.Skip("no closed event chapters in the data")
	}
	store := newBase(t)
	one := newTestCommander(t, store, time.Now())
	two := newTestCommander(t, store, time.Now())
	save := func(commander, chapter uint32) {
		state, _ := proto.MarshalOptions{AllowPartial: true}.Marshal(&protobuf.CURRENTCHAPTERINFO{Id: proto.Uint32(chapter)})
		err := store.InTx(context.Background(), func(q *db.Queries) error {
			return q.SaveChapterState(context.Background(), db.SaveChapterStateParams{CommanderID: commander, State: state})
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	save(one.ID, closed)
	save(two.ID, 101)
	change(t, store, rotationOfTest("rA"))
	err := store.InTx(context.Background(), func(q *db.Queries) error {
		stay, err := q.ListChapterStateOwners(context.Background())
		if err != nil {
			return err
		}
		if len(stay) != 1 || stay[0] != two.ID {
			t.Errorf("the sorties of %v are left; only the campaign one (%d) was expected", stay, two.ID)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// The Black Friday pass (7301: config_data are pass groups, 1-13; it shares
// missions with 2026's, 7306, listed in the other rotation as in the
// proposal) and the DAL collaboration's boss rush (50256: config_data are
// its series, 1-6) do not take campaign missions 1-13 ("Clear 1-1"…) with
// the rotation; those of the pass groups do belong to the rotation. A
// campaign mission an old binary already saved in a slot comes back only if
// there is no live row.
func TestLocal_Rotation_MissionsOfCampaignStay(t *testing.T) {
	pass, ok := activityConfigs[7301]
	if !ok || !isPassType(pass.Type) {
		t.Skip("no pass 7301 in the data")
	}
	if tasks := rotationTasksOf(activityConfigs[50256]); len(tasks) != 0 {
		t.Errorf("boss rush 50256 gives tasks %v", tasks)
	}
	if random, ok := activityConfigs[50344]; ok && len(randomDailyPools()[50344]) > 0 && !slices.Equal(rotationTasksOf(random), randomDailyPools()[50344]) {
		t.Errorf("random missions 50344 do not carry their pool: %v", rotationTasksOf(random))
	}
	ofPass := rotationTasksOf(pass)
	if len(ofPass) == 0 {
		t.Fatal("pass 7301 does not give its groups' tasks")
	}
	for _, task := range ofPass {
		if task >= 1 && task <= 13 {
			t.Fatalf("pass 7301 gives campaign task %d", task)
		}
	}
	config := gamedata.RotationConfig{Active: "rP", Generation: "test", Rotations: []gamedata.RotationEntry{
		{ID: "rP", Events: []gamedata.RotationEvent{{Name: "bf", Activities: []uint32{7301, 50256}}}},
		{ID: "rQ", Events: []gamedata.RotationEvent{{Name: "another", Activities: []uint32{5626, 7306}}}},
	}}
	reach := rotationScopeOf(config.Rotations[0], config.Rotations)
	for _, task := range reach.Tasks {
		if task >= 1 && task <= 13 {
			t.Fatalf("the rotation's scope has campaign mission %d", task)
		}
	}
	store := newBase(t)
	commander := newTestCommander(t, store, time.Now())
	id := int64(commander.ID)
	change(t, store, config)
	seed(t, store, "commander_tasks", db.SlotRow{"commander_id": id, "task_id": int64(5), "progress": int64(1), "accept_time": int64(100), "submit_time": int64(0)})
	seed(t, store, "commander_tasks", db.SlotRow{"commander_id": id, "task_id": int64(ofPass[0]), "progress": int64(2), "accept_time": int64(100), "submit_time": int64(0)})
	config.Active = "rQ"
	change(t, store, config)
	if n := len(rowsOf(t, store, "commander_tasks", "task_id", 5)); n != 1 {
		t.Errorf("campaign mission 5 went away with the rotation: %d rows", n)
	}
	if n := len(rowsOf(t, store, "commander_tasks", "task_id", ofPass[0])); n != 0 {
		t.Errorf("the pass's task %d is still live outside its rotation", ofPass[0])
	}
	// an old slot with campaign mission 6 (a previous binary): it comes back
	// only if it is not live; 5, live, wins over the saved one
	err := store.InTx(context.Background(), func(q *db.Queries) error {
		var slot rotationSlot
		key := rotationSlotKey(rotationSlotPrefix, "test", "rP")
		if _, err := readSlotJSON(context.Background(), q, key, &slot); err != nil {
			return err
		}
		slot.Tables["commander_tasks"] = append(slot.Tables["commander_tasks"],
			db.SlotRow{"commander_id": id, "task_id": int64(6), "progress": int64(3), "accept_time": int64(100), "submit_time": int64(0)},
			db.SlotRow{"commander_id": id, "task_id": int64(5), "progress": int64(9), "accept_time": int64(100), "submit_time": int64(0)})
		return writeSlotJSON(context.Background(), q, key, slot)
	})
	if err != nil {
		t.Fatal(err)
	}
	config.Active = "rP"
	change(t, store, config)
	if rows := rowsOf(t, store, "commander_tasks", "task_id", 5); len(rows) != 1 || rows[0]["progress"] != int64(1) {
		t.Errorf("live mission 5 was overwritten by the slot's: %v", rows)
	}
	if n := len(rowsOf(t, store, "commander_tasks", "task_id", 6)); n != 1 {
		t.Errorf("mission 6 saved by an old binary did not come back: %d rows", n)
	}
	if n := len(rowsOf(t, store, "commander_tasks", "task_id", ofPass[0])); n != 1 {
		t.Errorf("the pass's task %d did not come back with its rotation", ofPass[0])
	}
}
