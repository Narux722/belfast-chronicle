//go:build !core

package game

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
)

// TestLocal_Rotation_SplitInTwo: two rotations are two each now. r01 had, when it was
// h04, all from April 2021 to July 2022, and is r01 and r02; h02 had all from April 2019
// to November 2020, and is h02 and h03. What a commander did in the old one goes to the
// half that has each event, with nothing lost and nothing in the wrong half, whether the
// old one was already left when the data changed, was the active one and went on, or
// was left for the other half in that same start.
func TestLocal_Rotation_SplitInTwo(t *testing.T) {
	for one, two := range map[string]string{"r01": "r02", "h02": "h03"} {
		t.Run(one, func(t *testing.T) { splitInTwo(t, one, two) })
	}
}

func splitInTwo(t *testing.T, one, two string) {
	after, _, ok, err := gamedata.ReadRotation()
	if err != nil || !ok {
		t.Fatal("no rotations in the data", err)
	}
	first, found := after.Find(one)
	second, both := after.Find(two)
	if !found || !both {
		t.Fatalf("%s and %s are not both in the data", one, two)
	}
	before := after
	before.Rotations = nil
	for _, rotation := range after.Rotations {
		switch rotation.ID {
		case one:
			rotation.Events = append(slices.Clone(first.Events), second.Events...)
		case two:
			continue
		}
		before.Rotations = append(before.Rotations, rotation)
	}
	with := func(config gamedata.RotationConfig, active string) gamedata.RotationConfig {
		config.Active = active
		return config
	}
	// what each half has and no other rotation of the test: a campaign several rotations
	// open, as 3x Core Data, is nobody's own (and has no progress)
	third, _ := after.Find("r10")
	shared := rotationScopeOf(third, after.Rotations)
	scopes := map[string]rotationScope{one: rotationScopeOf(first, after.Rotations), two: rotationScopeOf(second, after.Rotations)}
	own := map[string]map[string][]uint32{}
	for id, other := range map[string]string{one: two, two: one} {
		own[id] = map[string][]uint32{}
		for _, kind := range []string{"activity", "task"} {
			for _, n := range scopes[id].ids(kind) {
				if !slices.Contains(scopes[other].ids(kind), n) && !slices.Contains(shared.ids(kind), n) {
					own[id][kind] = append(own[id][kind], n)
				}
			}
			if len(own[id][kind]) == 0 {
				t.Fatalf("%s has no %s of its own: the test proves nothing", id, kind)
			}
		}
	}

	for name, starts := range map[string][]gamedata.RotationConfig{
		"left before the split":      {with(before, "r10"), with(after, "r10")},
		"active through the split":   {with(after, one)},
		"active, then another one":   {with(after, one), with(after, "r10")},
		"left in the same start":     {with(after, "r10")},
		"to its half in one start":   nil,
		"played on in the old slot":  {with(before, "r10"), with(before, one), with(before, "r10")},
		"the first half comes first": {with(before, "r10"), with(after, one)},
	} {
		t.Run(name, func(t *testing.T) {
			store := newBase(t)
			commander := int64(newTestCommander(t, store, time.Now()).ID)
			start := func(config gamedata.RotationConfig) {
				t.Helper()
				if err := store.InTx(context.Background(), func(q *db.Queries) error {
					if err := switchRotation(context.Background(), q, config, time.Now()); err != nil {
						return err
					}
					return mergeReplaced(context.Background(), q, config, time.Now())
				}); err != nil {
					t.Fatal(err)
				}
			}
			start(with(before, one))
			for _, half := range own {
				for _, id := range half["activity"] {
					seed(t, store, "commander_activities", db.SlotRow{"commander_id": commander, "activity_id": int64(id), "data1": int64(id) + 1, "data2": int64(0), "data3": int64(0), "data4": int64(0), "data1_list": "[]", "str_data1": ""})
				}
				for _, id := range half["task"] {
					seed(t, store, "commander_tasks", db.SlotRow{"commander_id": commander, "task_id": int64(id), "progress": int64(id) + 1, "accept_time": int64(5), "submit_time": int64(77)})
				}
			}
			check := func(id string) {
				t.Helper()
				for _, table := range []struct{ name, column, kind, value string }{
					{"commander_activities", "activity_id", "activity", "data1"}, {"commander_tasks", "task_id", "task", "progress"},
				} {
					want := own[id][table.kind]
					rows := rowsOf(t, store, table.name, table.column, want...)
					if len(rows) != len(want) {
						t.Errorf("%s: %d rows of %s, want %d", id, len(rows), table.name, len(want))
					}
					for _, row := range rows {
						if n := slotInt(row[table.column]); slotInt(row[table.value]) != n+1 {
							t.Errorf("%s: %s %d has %d", id, table.kind, n, slotInt(row[table.value]))
						}
					}
				}
			}
			for _, config := range starts {
				start(config)
			}
			for _, id := range []string{two, one, two, "r10", one} {
				start(with(after, id))
				if id != "r10" {
					check(id)
				}
			}
		})
	}
}
