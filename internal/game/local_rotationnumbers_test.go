//go:build !core

package game

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
)

// numberedBefore is the rotations' file as it was before its rotations were numbered
// again: released, with the two that begin the line now still one, or with them split.
// One with no number of then is the second half of the one before it.
func numberedBefore(t *testing.T, after gamedata.RotationConfig, split bool) gamedata.RotationConfig {
	t.Helper()
	before := after
	before.Generation, before.Renumbers, before.Rotations = after.Renumbers, "", nil
	for _, rotation := range after.Rotations {
		half := rotation.Was == ""
		if !half {
			rotation.ID, rotation.Was = rotation.Was, ""
		}
		if last := len(before.Rotations) - 1; half || !split && rotation.ID == "h05" {
			before.Rotations[last].Events = append(slices.Clone(before.Rotations[last].Events), rotation.Events...)
			continue
		}
		before.Rotations = append(before.Rotations, rotation)
	}
	return before
}

// TestLocal_Rotation_NewNumbers: a base that played every rotation under the old
// numbers finds in each one, under its new number, all that was done in it: whichever
// was being played at the update, whichever is the active one at the first start with
// the new numbers, and whether the h04 of then was one or two. The numbers r01 to r06
// were others' and are now the ones of the past, and the new r03 is half of the old
// h02: all of them were played in the same base. Nothing is in another rotation, nothing is
// lost, and the start after changes nothing.
func TestLocal_Rotation_NewNumbers(t *testing.T) {
	after, _, ok, err := gamedata.ReadRotation()
	if err != nil || !ok {
		t.Fatal("no rotations in the data", err)
	}
	if after.Renumbers == "" || after.Renumbers == after.Generation {
		t.Fatalf("the data's rotations renumber %q as %q", after.Renumbers, after.Generation)
	}
	// what each rotation has and no other: the activities and the tasks to tell them by
	own := map[string]map[string][]uint32{}
	owners := map[string]map[uint32]int{"activity": {}, "task": {}}
	scopes := map[string]rotationScope{}
	for _, rotation := range after.Rotations {
		scopes[rotation.ID] = rotationScopeOf(rotation, after.Rotations)
		for kind, times := range owners {
			for _, n := range scopes[rotation.ID].ids(kind) {
				times[n]++
			}
		}
	}
	for _, rotation := range after.Rotations {
		if rotation.Was == "" && rotation.ID != "r03" {
			t.Errorf("%s doesn't say the number it had: what was done in it stays behind", rotation.ID)
		}
		own[rotation.ID] = map[string][]uint32{}
		for kind, times := range owners {
			for _, n := range scopes[rotation.ID].ids(kind) {
				if times[n] == 1 {
					own[rotation.ID][kind] = append(own[rotation.ID][kind], n)
				}
			}
		}
		if len(own[rotation.ID]["activity"]) == 0 {
			t.Fatalf("%s has no activity of its own: the test proves nothing", rotation.ID)
		}
	}
	with := func(config gamedata.RotationConfig, active string) gamedata.RotationConfig {
		config.Active = active
		return config
	}
	now := func(old string) string { // the number a rotation has
		for _, rotation := range after.Rotations {
			if rotation.Was == old {
				return rotation.ID
			}
		}
		return old
	}
	for old, want := range map[string]string{"r08": "r14", "h04": "r05", "h03": "r04", "h02": "r02", "h01": "r01", "r14": "r20"} {
		if got := now(old); got != want {
			t.Fatalf("%s is %s, want %s", old, got, want)
		}
	}

	for _, split := range []bool{false, true} {
		before := numberedBefore(t, after, split)
		for _, test := range []struct{ name, played, first string }{
			{"goes on with the one played", "r08", "r14"},
			{"the number played is another's now", "r08", "r08"}, // r08 typed from habit
			{"starts with the one the files bring", "r05", "r19"},
			{"goes on with the first half", "h04", "r05"},
			{"the second half first", "h04", "r06"},
			{"goes on with a half of the past", "h02", "r02"},
			{"the other half of the past first", "h02", "r03"},
			{"the number played is a new one's now", "r03", "r03"},
			{"the number played is the one of the past's now", "r04", "r04"},
			{"the last one", "r14", "r20"},
			{"no rotation", "r08", ""},
		} {
			t.Run(fmt.Sprintf("%s, split %t", test.name, split), func(t *testing.T) {
				store := newBase(t)
				commander := int64(newTestCommander(t, store, time.Now()).ID)
				start := func(config gamedata.RotationConfig) {
					t.Helper()
					if err := store.InTx(context.Background(), func(q *db.Queries) error {
						if err := renumberRotations(context.Background(), q, config, time.Now()); err != nil {
							return err
						}
						if err := switchRotation(context.Background(), q, config, time.Now()); err != nil {
							return err
						}
						return mergeReplaced(context.Background(), q, config, time.Now())
					}); err != nil {
						t.Fatal(err)
					}
				}
				play := func(id string) { // under its new number
					for _, n := range own[id]["activity"] {
						seed(t, store, "commander_activities", db.SlotRow{"commander_id": commander, "activity_id": int64(n), "data1": int64(n) + 1, "data2": int64(0), "data3": int64(0), "data4": int64(0), "data1_list": "[]", "str_data1": ""})
					}
					for _, n := range own[id]["task"] {
						seed(t, store, "commander_tasks", db.SlotRow{"commander_id": commander, "task_id": int64(n), "progress": int64(n) + 1, "accept_time": int64(5), "submit_time": int64(77)})
					}
				}
				for _, rotation := range before.Rotations {
					start(with(before, rotation.ID))
					play(now(rotation.ID))
					if !split && rotation.ID == "h04" {
						play(now("h05"))
					}
					if rotation.ID == "h02" {
						play("r03")
					}
				}
				start(with(before, test.played))
				packs := fmt.Sprintf(rotationPacksMailed, commander)
				for key, mark := range map[string]string{packs: test.played + ":2026-12-21", mapEventSetting: test.played + ":2"} {
					if err := store.SetLocalSetting(t.Context(), key, []byte(mark)); err != nil {
						t.Fatal(err)
					}
				}

				for range 2 { // the second start finds it done
					start(with(after, test.first))
					for key, want := range map[string]string{packs: now(test.played) + ":2026-12-21", mapEventSetting: now(test.played) + ":2"} {
						if mark, err := store.GetLocalSetting(t.Context(), key); err != nil || string(mark) != want {
							t.Errorf("%s is %q, want %q (%v)", key, mark, want, err)
						}
					}
				}
				// the second half of one that was split stays live until it is entered
				live := map[string]bool{"r03": true, "r06": !split}
				for _, rotation := range slices.Concat(after.Rotations, after.Rotations[:4]) {
					start(with(after, rotation.ID))
					live[rotation.ID] = false
					for _, table := range []struct{ name, column, kind, value string }{
						{"commander_activities", "activity_id", "activity", "data1"}, {"commander_tasks", "task_id", "task", "progress"},
					} {
						want := own[rotation.ID][table.kind]
						rows := rowsOf(t, store, table.name, table.column, want...)
						if len(rows) != len(want) {
							t.Errorf("%s: %d rows of %s, want %d", rotation.ID, len(rows), table.name, len(want))
						}
						for _, row := range rows {
							if n := slotInt(row[table.column]); slotInt(row[table.value]) != n+1 {
								t.Errorf("%s: %s %d has %d", rotation.ID, table.kind, n, slotInt(row[table.value]))
							}
						}
						// and nothing of another one's is live
						for id, others := range own {
							if id == rotation.ID || live[id] {
								continue
							}
							if rows := rowsOf(t, store, table.name, table.column, others[table.kind]...); len(rows) != 0 {
								t.Errorf("with %s active, %d rows of %s are %s's", rotation.ID, len(rows), table.name, id)
							}
						}
					}
				}
			})
		}
	}
}

// TestLocal_Rotation_NewNumbersOfABaseThatWentBack: of a rotation saved under both
// numbers, the last one saved stays and the other is set apart; the marks are renumbered
// once.
func TestLocal_Rotation_NewNumbersOfABaseThatWentBack(t *testing.T) {
	store := newBase(t)
	config := gamedata.RotationConfig{Generation: "new", Renumbers: "old", Rotations: []gamedata.RotationEntry{{ID: "r07", Was: "r05"}, {ID: "r08", Was: "r06"}}}
	at := time.Unix(1_800_000_000, 0)
	slot := func(day, activity int) rotationSlot {
		return rotationSlot{SavedAt: at.AddDate(0, 0, day).Format(time.RFC3339), Tables: map[string][]db.SlotRow{"commander_activities": {{"activity_id": int64(activity)}}}}
	}
	err := store.InTx(t.Context(), func(q *db.Queries) error {
		for key, saved := range map[string]rotationSlot{
			"rotation/slot/new/r07": slot(1, 13), "rotation/slot/old/r05": slot(2, 1), // the old one is the last
			"rotation/slot/new/r08": slot(4, 14), "rotation/slot/old/r06": slot(3, 2),
		} {
			if err := writeSlotJSON(t.Context(), q, key, saved); err != nil {
				return err
			}
		}
		for range 2 {
			if err := renumberRotations(t.Context(), q, config, at); err != nil {
				return err
			}
		}
		for key, want := range map[string]int64{"rotation/slot/new/r07": 1, "rotation/slot/new/r08": 14, "rotation/slot/old/r05": 0, "rotation/slot/old/r06": 0,
			"rotation/slot-old/" + at.Format("20060102-150405") + "/new/r07": 13, "rotation/slot-old/" + at.Format("20060102-150405") + "/new/r08": 2} {
			var got rotationSlot
			if _, err := readSlotJSON(t.Context(), q, key, &got); err != nil {
				return err
			}
			var id int64
			if rows := got.Tables["commander_activities"]; len(rows) > 0 {
				id = slotInt(rows[0]["activity_id"])
			}
			if id != want {
				t.Errorf("%s holds %d, want %d", key, id, want)
			}
		}
		// a mark written after the numbers changed is the new set's: r05 of it stays
		if err := q.SetLocalSetting(t.Context(), mapEventSetting, []byte("r05:2")); err != nil {
			return err
		}
		if err := renumberRotations(t.Context(), q, config, at); err != nil {
			return err
		}
		if mark, err := q.GetLocalSetting(t.Context(), mapEventSetting); err != nil || string(mark) != "r05:2" {
			t.Errorf("the mark is %q (%v)", mark, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
