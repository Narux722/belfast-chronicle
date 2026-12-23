//go:build !core

package game

// Pages a rotation had twice. The client keeps some pages of an event with the rows
// of two of its runs, the first one's and a rerun's, and a rotation opened both: the
// same frame or the same list of missions, side by side. One of them stays, and
// "replaced" in event_rotation.json says which stands in for which.
//
// What a commander did in the one that leaves goes to the one that stays, once, at the
// first start with the rotation active (after its slot is back, for one that was
// played and left), wherever it was done, another rotation's slot too: each mission keeps the greater progress of the two, and one
// claimed in either stays claimed, so nothing is lost and nothing is paid again. Both
// pages have the same missions in the same order (the client's rows), a list of
// missions by place and a frame by the number of the task. The rows of the page that
// leaves are kept apart in the settings, like those of a rotation started over.

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

// mergeReplaced moves what was done in the active rotation's replaced pages.
func mergeReplaced(ctx context.Context, queries *db.Queries, config gamedata.RotationConfig, now time.Time) error {
	rotation, found := config.Find(config.Active)
	if !found {
		return nil
	}
	var gone []uint32
	for id := range rotation.Replaced {
		if n, err := strconv.ParseUint(id, 10, 32); err == nil {
			gone = append(gone, uint32(n))
		}
	}
	slices.Sort(gone)
	for _, from := range gone {
		to := rotation.Replaced[strconv.FormatUint(uint64(from), 10)]
		if err := takeFromSlots(ctx, queries, config, activityConfigs[from]); err != nil {
			return fmt.Errorf("activity %d in the slots: %w", from, err)
		}
		moved, err := mergeActivity(ctx, queries, activityConfigs[from], activityConfigs[to])
		if err != nil {
			return fmt.Errorf("activity %d to %d: %w", from, to, err)
		}
		if len(moved.Tables) == 0 {
			continue
		}
		moved.SavedAt = now.Format(time.RFC3339)
		key := rotationSlotKey(rotationOldSlotPrefix+now.Format("20060102-150405")+"/", config.Generation, fmt.Sprintf("%s/%d", rotation.ID, from))
		if err := writeSlotJSON(ctx, queries, key, moved); err != nil {
			return err
		}
		logger.WithFields("Rotation").Info(fmt.Sprintf("rotation %s: what was done in %d is in %d, the page that stands in for it", rotation.ID, from, to))
	}
	return nil
}

// takeFromSlots brings back what was done in a page that leaves when another rotation
// holds it: a page two rotations in a row had is saved with the one it was played in,
// and the page that stays would pay again what was claimed there. The rows leave that
// slot, whose rotation no longer opens the page, and are joined to the live ones.
func takeFromSlots(ctx context.Context, queries *db.Queries, config gamedata.RotationConfig, from activityConfig) error {
	tasks := map[int64]bool{}
	for _, task := range checkIDs(from.ConfigData) {
		tasks[int64(task)] = true
	}
	tables := []struct {
		table, column string
		mine          func(int64) bool
		key, fields   []string
	}{
		{"commander_activity_tasks", "act_id", func(id int64) bool { return id == int64(from.ID) }, []string{"commander_id", "act_id", "task_id"}, []string{"progress", "finished"}},
		{"commander_activities", "activity_id", func(id int64) bool { return id == int64(from.ID) }, []string{"commander_id", "activity_id"}, []string{"data1", "data2", "data3", "data4"}},
		{"commander_activity_key_values", "activity_id", func(id int64) bool { return id == int64(from.ID) }, []string{"commander_id", "activity_id", "list_key", "item_key"}, []string{"value"}},
		{"commander_tasks", "task_id", func(id int64) bool { return tasks[id] }, []string{"commander_id", "task_id"}, []string{"progress", "submit_time"}},
	}
	for _, other := range config.Rotations {
		if other.ID == config.Active {
			continue
		}
		key := rotationSlotKey(rotationSlotPrefix, config.Generation, other.ID)
		var slot rotationSlot
		found, err := readSlotJSON(ctx, queries, key, &slot)
		if err != nil {
			return err
		}
		if !found || slot.Tables == nil {
			continue
		}
		taken := false
		for _, one := range tables {
			var out []db.SlotRow
			slot.Tables[one.table] = slices.DeleteFunc(slot.Tables[one.table], func(row db.SlotRow) bool {
				if !one.mine(slotInt(row[one.column])) {
					return false
				}
				out = append(out, row)
				return true
			})
			if len(slot.Tables[one.table]) == 0 {
				delete(slot.Tables, one.table)
			}
			if len(out) == 0 {
				continue
			}
			taken = true
			ids := []uint32{from.ID}
			if one.table == "commander_tasks" {
				ids = checkIDs(from.ConfigData)
			}
			live, err := queries.TakeRows(ctx, one.table, one.column, ids, nil)
			if err != nil {
				return err
			}
			if err := queries.PutRows(ctx, one.table, mergeRows(out, live, one.key, one.fields, nil)); err != nil {
				return err
			}
		}
		if taken {
			if err := writeSlotJSON(ctx, queries, key, slot); err != nil {
				return err
			}
		}
	}
	return nil
}

// mergeActivity takes the rows of from and leaves in those of to the greater of the
// two; it returns the rows taken.
func mergeActivity(ctx context.Context, queries *db.Queries, from, to activityConfig) (rotationSlot, error) {
	slot := rotationSlot{Tables: map[string][]db.SlotRow{}}
	if from.ID == 0 || to.ID == 0 || from.Type != to.Type {
		return slot, nil
	}
	oldTasks, newTasks := checkIDs(from.ConfigData), checkIDs(to.ConfigData)
	if len(oldTasks) != len(newTasks) {
		return slot, nil // not the same page: its rows stay where they are
	}
	// the points of the frame's tasks claimed only in the page that leaves
	extra := map[int64]int64{}
	points := framePoints(to)

	// tasks before the activity: the frame's points need to know which are new
	taken, err := queries.TakeRows(ctx, "commander_activity_tasks", "act_id", []uint32{from.ID}, nil)
	if err != nil {
		return slot, err
	}
	if len(taken) > 0 {
		slot.Tables["commander_activity_tasks"] = taken
		current, err := queries.TakeRows(ctx, "commander_activity_tasks", "act_id", []uint32{to.ID}, nil)
		if err != nil {
			return slot, err
		}
		merged := mergeRows(taken, current, []string{"commander_id", "task_id"}, []string{"progress", "finished"}, func(row, other db.SlotRow) {
			row["act_id"] = int64(to.ID)
			if slotInt(row["finished"]) != 0 && (other == nil || slotInt(other["finished"]) == 0) {
				extra[slotInt(row["commander_id"])] += points[uint32(slotInt(row["task_id"]))]
			}
		})
		if err := queries.PutRows(ctx, "commander_activity_tasks", merged); err != nil {
			return slot, err
		}
	}

	if taken, err = queries.TakeRows(ctx, "commander_activities", "activity_id", []uint32{from.ID}, nil); err != nil {
		return slot, err
	}
	if len(taken) > 0 {
		slot.Tables["commander_activities"] = taken
		current, err := queries.TakeRows(ctx, "commander_activities", "activity_id", []uint32{to.ID}, nil)
		if err != nil {
			return slot, err
		}
		for _, row := range current {
			row["data1"] = slotInt(row["data1"]) + extra[slotInt(row["commander_id"])]
		}
		// data1 a frame's points or the day a list began, data2 the frame claimed,
		// data3 the day a list shows
		merged := mergeRows(taken, current, []string{"commander_id"}, []string{"data1", "data2", "data3", "data4"}, func(row, _ db.SlotRow) {
			row["activity_id"] = int64(to.ID)
		})
		if err := queries.PutRows(ctx, "commander_activities", merged); err != nil {
			return slot, err
		}
	}

	if taken, err = queries.TakeRows(ctx, "commander_activity_key_values", "activity_id", []uint32{from.ID}, nil); err != nil {
		return slot, err
	}
	if len(taken) > 0 {
		slot.Tables["commander_activity_key_values"] = taken
		current, err := queries.TakeRows(ctx, "commander_activity_key_values", "activity_id", []uint32{to.ID}, nil)
		if err != nil {
			return slot, err
		}
		merged := mergeRows(taken, current, []string{"commander_id", "list_key", "item_key"}, []string{"value"}, func(row, _ db.SlotRow) {
			row["activity_id"] = int64(to.ID)
		})
		if err := queries.PutRows(ctx, "commander_activity_key_values", merged); err != nil {
			return slot, err
		}
	}

	if len(oldTasks) == 0 {
		return slot, nil
	}
	if taken, err = queries.TakeRows(ctx, "commander_tasks", "task_id", oldTasks, nil); err != nil {
		return slot, err
	}
	if len(taken) > 0 {
		slot.Tables["commander_tasks"] = taken
		current, err := queries.TakeRows(ctx, "commander_tasks", "task_id", newTasks, nil)
		if err != nil {
			return slot, err
		}
		place := map[int64]int64{}
		for i, task := range oldTasks {
			place[int64(task)] = int64(newTasks[i])
		}
		renamed := make([]db.SlotRow, 0, len(taken))
		for _, row := range taken {
			copied := db.SlotRow{}
			for name, value := range row {
				copied[name] = value
			}
			copied["task_id"] = place[slotInt(row["task_id"])]
			renamed = append(renamed, copied)
		}
		merged := mergeRows(renamed, current, []string{"commander_id", "task_id"}, []string{"progress", "submit_time"}, nil)
		if err := queries.PutRows(ctx, "commander_tasks", merged); err != nil {
			return slot, err
		}
	}
	return slot, nil
}

// mergeRows are the rows of from over those of to, matched by key: a row both have is
// to's with the greater value of each of the fields. each, when given, gets each row
// of from (a copy) and the one of to it met, nil without one, before they are joined.
func mergeRows(from, to []db.SlotRow, key, fields []string, each func(row, other db.SlotRow)) []db.SlotRow {
	id := func(row db.SlotRow) string {
		text := ""
		for _, name := range key {
			text += strconv.FormatInt(slotInt(row[name]), 10) + "/"
		}
		return text
	}
	out := slices.Clone(to)
	at := map[string]int{}
	for i, row := range out {
		at[id(row)] = i
	}
	for _, row := range from {
		copied := db.SlotRow{}
		for name, value := range row {
			copied[name] = value
		}
		i, both := at[id(row)]
		var other db.SlotRow
		if both {
			other = out[i]
		}
		if each != nil {
			each(copied, other)
		}
		if !both {
			out = append(out, copied)
			continue
		}
		for _, field := range fields {
			other[field] = max(slotInt(other[field]), slotInt(copied[field]))
		}
	}
	return out
}

// framePoints are the points of each task of a frame page, nil for another page.
func framePoints(config activityConfig) map[uint32]int64 {
	if config.Type != activityTypePTOther {
		return nil
	}
	tables := eventPages()
	if tables == nil {
		return nil
	}
	points := map[uint32]int64{}
	for _, task := range tables.frames[config.ConfigID].tasks() {
		points[task.id] = int64(task.points)
	}
	return points
}
