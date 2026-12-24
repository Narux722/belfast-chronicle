//go:build !core

package game

// Pages a rotation had twice. The client keeps some pages of an event with the rows
// of two of its runs, the first one's and a rerun's, and a rotation opened both: the
// same frame or the same list of missions, side by side. One of them stays, and
// "replaced" in event_rotation.json says which stands in for which.
//
// What a commander did in the one that leaves goes to the one that stays, once, at the
// first start with the rotation active (after its slot is back, for one that was
// played and left), wherever it was done, another rotation's slot too: each mission
// keeps the greater progress of the two, and one claimed in either stays claimed, so
// nothing is lost and nothing is paid again. Both pages have the same missions, and a
// frame's go by the number of the task; two runs of an event that aren't the same rows
// go by what each thing is (local_rotationruns.go). The rows of the page that leaves are kept apart in the settings,
// like those of a rotation started over.
//
// An event that is in another rotation now (one that was split, or one that was out of
// its time) takes its state along the same way: takeMovedRows.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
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
	replaced := replacedPages(rotation)
	gone := slices.Sorted(maps.Keys(replaced)) // the pages that leave
	ranks := map[uint32]uint32{}               // the rankings that stand in for another, by its currency
	for from, to := range replaced {
		if activityConfigs[from].Type == activityTypePtRank && activityConfigs[to].Type == activityTypePtRank {
			ranks[activityConfigs[from].ConfigID] = to
		}
	}
	if err := setAsideDropped(ctx, queries, config, rotation, now); err != nil {
		return err
	}
	if err := takeMovedRows(ctx, queries, config, rotation, gone); err != nil {
		return err
	}
	for _, from := range gone {
		to := replaced[from]
		var moved rotationSlot
		var err error
		if a, b := activityConfigs[from], activityConfigs[to]; a.ID != 0 && b.ID != 0 && anotherRun(a, b) {
			moved, err = mergeRun(ctx, queries, a, b, ranks, now)
		} else {
			moved, err = mergeActivity(ctx, queries, a, b)
		}
		if err != nil {
			return fmt.Errorf("activity %d to %d: %w", from, to, err)
		}
		if len(moved.Tables) == 0 {
			continue
		}
		if err := handOutRest(ctx, queries, activityConfigs[to], now); err != nil {
			return fmt.Errorf("activity %d to %d: %w", from, to, err)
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

// handOutRest hands out the missions missing in the days of a list that came along: the
// page that stands in may have one the other didn't, and the game asks for a day only
// while it has none of it. With a day in part its page can't be drawn
// (SkinTemplatePage:UpdateTask).
func handOutRest(ctx context.Context, queries *db.Queries, list activityConfig, now time.Time) error {
	if list.Type != activityTypeTaskList {
		return nil
	}
	commanders, err := queries.ListCommanderIDs(ctx)
	if err != nil {
		return err
	}
	for _, commander := range commanders {
		for _, day := range taskListDays(list) {
			var missing []uint32
			for _, id := range day {
				_, err := queries.GetTask(ctx, db.GetTaskParams{CommanderID: commander, TaskID: id})
				if errors.Is(err, sql.ErrNoRows) {
					missing = append(missing, id)
				} else if err != nil {
					return err
				}
			}
			if len(missing) == len(day) {
				continue // the game asks for it when its time comes
			}
			if _, err := acceptTasks(ctx, queries, commander, missing, uint32(now.Unix())); err != nil {
				return err
			}
		}
	}
	return nil
}

// replacedPages are a rotation's replaced pages, each with the one that stands in for it.
func replacedPages(rotation gamedata.RotationEntry) map[uint32]uint32 {
	pages := map[uint32]uint32{}
	for id, to := range rotation.Replaced {
		if n, err := strconv.ParseUint(id, 10, 32); err == nil {
			pages[uint32(n)] = to
		}
	}
	return pages
}

// setAsideDropped keeps apart what was done in the activities rotation opened before and
// doesn't any more (Dropped): its rows would stay live for good, of a page nobody sees.
func setAsideDropped(ctx context.Context, queries *db.Queries, config gamedata.RotationConfig, rotation gamedata.RotationEntry, now time.Time) error {
	opened := map[uint32]bool{} // by any of them, with their tasks
	for _, other := range config.Rotations {
		for _, event := range other.Events {
			for _, id := range event.Activities {
				opened[id] = true
				for _, task := range pageTasksOf(activityConfigs[id]) {
					opened[task] = true
				}
			}
		}
	}
	var scope rotationScope
	for _, id := range rotation.Dropped {
		if opened[id] {
			continue
		}
		scope.Activities = append(scope.Activities, id)
		for _, task := range pageTasksOf(activityConfigs[id]) {
			if !opened[task] {
				scope.Tasks = append(scope.Tasks, task)
			}
		}
	}
	slot, err := takeRotationRows(ctx, queries, scope)
	if err != nil || len(slot.Tables) == 0 {
		return err
	}
	slot.SavedAt = now.Format(time.RFC3339)
	key := rotationSlotKey(rotationOldSlotPrefix+now.Format("20060102-150405")+"/", config.Generation, rotation.ID+"/dropped")
	if err := writeSlotJSON(ctx, queries, key, slot); err != nil {
		return err
	}
	logger.WithFields("Rotation").Info(fmt.Sprintf("rotation %s: what was done in %v, which it no longer opens, is set aside", rotation.ID, scope.Activities))
	return nil
}

// takeMovedRows brings back what the slots of other rotations hold of the active one:
// an activity that changed rotation takes with it what was done in it, wherever it was
// played, and so does a page that leaves for the one that stands in for it (gone). What
// both rotations open is each one's own and stays. The rows leave that slot and are
// joined to the live ones: the greater progress where both have a row, the live row in
// the tables that hold no progress.
func takeMovedRows(ctx context.Context, queries *db.Queries, config gamedata.RotationConfig, active gamedata.RotationEntry, gone []uint32) error {
	scope := rotationScopeOf(active, config.Rotations)
	for _, id := range gone {
		scope.Activities = append(scope.Activities, id)
		scope.Tasks = append(scope.Tasks, pageTasksOf(activityConfigs[id])...)
	}
	for _, other := range config.Rotations {
		if other.ID == active.ID {
			continue
		}
		key := rotationSlotKey(rotationSlotPrefix, config.Generation, other.ID)
		var slot rotationSlot
		found, err := readSlotJSON(ctx, queries, key, &slot)
		if err != nil {
			return err
		}
		if !found || len(slot.Tables) == 0 {
			continue
		}
		theirs := rotationScopeOf(other, config.Rotations)
		moved := 0
		// a parent before the tables that reference it, as a slot is put back
		for i := len(rotationSlotTables) - 1; i >= 0; i-- {
			entry := rotationSlotTables[i]
			var out []db.SlotRow
			slot.Tables[entry.table] = slices.DeleteFunc(slot.Tables[entry.table], func(row db.SlotRow) bool {
				id := uint32(slotInt(row[entry.column]))
				if !slices.Contains(scope.ids(entry.kind), id) || slices.Contains(theirs.ids(entry.kind), id) {
					return false
				}
				out = append(out, row)
				return true
			})
			if len(slot.Tables[entry.table]) == 0 {
				delete(slot.Tables, entry.table)
			}
			if len(out) == 0 {
				continue
			}
			if has, err := queries.HasTable(ctx, entry.table); err != nil {
				return err
			} else if !has {
				continue
			}
			keys, err := queries.KeyColumns(ctx, entry.table)
			if err != nil {
				return err
			}
			var ids []uint32
			for _, row := range out {
				ids = append(ids, uint32(slotInt(row[entry.column])))
			}
			slices.Sort(ids)
			live, err := queries.TakeRows(ctx, entry.table, entry.column, slices.Compact(ids), nil)
			if err != nil {
				return err
			}
			if err := queries.PutRows(ctx, entry.table, mergeRows(out, live, keys, progressFields[entry.table], nil)); err != nil {
				return err
			}
			moved += len(out)
		}
		if moved == 0 {
			continue
		}
		if err := writeSlotJSON(ctx, queries, key, slot); err != nil {
			return err
		}
		logger.WithFields("Rotation").Info(fmt.Sprintf("rotation %s: %d rows of its activities were saved with %s, which had them before", active.ID, moved, other.ID))
	}
	return nil
}

// progressFields are the fields of each table that only grow: of two rows of the same
// thing, the greater of each.
var progressFields = map[string][]string{
	"commander_activities":          {"data1", "data2", "data3", "data4"},
	"commander_activity_key_values": {"value"},
	"commander_activity_tasks":      {"progress", "finished"},
	"commander_minigame_hubs":       {"used_cnt", "ultimate"},
	"commander_minigame_scores":     {"score"},
	"commander_tasks":               {"progress", "submit_time"},
	"chapter_progress":              {"progress", "kill_boss_count", "kill_enemy_count", "take_box_count", "defeat_count", "today_defeat_count", "pass_count"},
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

	if oldTasks, newTasks = pageTasksOf(from), pageTasksOf(to); len(oldTasks) == 0 {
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
		pairs := pairMissions(oldTasks, newTasks)
		renamed := make([]db.SlotRow, 0, len(taken))
		for _, row := range taken {
			task, same := pairs[uint32(slotInt(row["task_id"]))]
			if !same {
				continue
			}
			copied := db.SlotRow{}
			for name, value := range row {
				copied[name] = value
			}
			copied["task_id"] = int64(task)
			renamed = append(renamed, copied)
		}
		merged := mergeRows(renamed, current, []string{"commander_id", "task_id"}, []string{"progress", "submit_time"}, nil)
		if err := queries.PutRows(ctx, "commander_tasks", merged); err != nil {
			return slot, err
		}
	}
	return slot, nil
}

// pageTasksOf are the missions of a page whose config_data are missions, none for the
// others: an extra stage's is [stage, 5000, 50, 0.36, 0.6, 10], the terms of its score,
// and 10 and 50 are missions of the main story.
func pageTasksOf(config activityConfig) []uint32 {
	if !rotationTaskTypes[config.Type] {
		return nil
	}
	return rotationTasksOf(config)
}

// joinSlot joins what a slot holds to the live rows, as takeMovedRows does with a part
// of one: the greater progress where both have a row.
func joinSlot(ctx context.Context, queries *db.Queries, slot rotationSlot) error {
	columns := map[string]string{}
	for _, entry := range rotationSlotTables {
		columns[entry.table] = entry.column
	}
	for _, table := range restoreSlotTables(slot) {
		rows := slot.Tables[table]
		if has, err := queries.HasTable(ctx, table); err != nil {
			return err
		} else if !has || columns[table] == "" {
			continue
		}
		if table == "commander_tasks" { // the main story's: only where there is none (local_rotationswitch.go)
			var err error
			if rows, err = keepForeignTaskRows(ctx, queries, rows, rotationTaskUniverse()); err != nil {
				return err
			}
		}
		keys, err := queries.KeyColumns(ctx, table)
		if err != nil {
			return err
		}
		var ids []uint32
		for _, row := range rows {
			ids = append(ids, uint32(slotInt(row[columns[table]])))
		}
		slices.Sort(ids)
		live, err := queries.TakeRows(ctx, table, columns[table], slices.Compact(ids), nil)
		if err != nil {
			return err
		}
		if err := queries.PutRows(ctx, table, mergeRows(rows, live, keys, progressFields[table], nil)); err != nil {
			return err
		}
	}
	return nil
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
