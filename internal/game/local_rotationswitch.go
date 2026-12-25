//go:build !core

package game

// Moving between event rotations without breaking the game or the commander's
// data. A rotation is a save slot for its
// events' state:
//
//   - at startup, when the active rotation is not the one the base was last
//     run with, the event state of the rotation left (the rows keyed by its
//     activities, its mini-game hubs and games, and its activities' tasks)
//     leaves the live tables for a JSON value of the settings table
//     (rotation/slot/<generation>/<id>), and the state the commander had in the
//     rotation entered comes back from its own slot. Nothing is deleted: a
//     rotation left is resumed where it was;
//   - what is the commander's own stays where it is: ships, items, resources,
//     skins, chapter progress (the War Archives read it too), mails;
//   - what can't outlive its event is closed as the official server does at an
//     event's end: a sortie under way on a map of an event that is not open
//     is dropped; a lent ship (type 15) goes back (syncNpcLoans at login) and
//     its activity is lendable again when the rotation is resumed;
//   - `belfast events use <id> --restart` starts a rotation over: its saved
//     state goes to rotation/slot-old/... (kept, not restored).
//
// A state with ids two rotations share (the Sail Boat hub 50 of two Tempesta
// events) is thereby one per rotation. What an atelier holds (the materials,
// the recipes made) isn't of an activity: it goes with the commander, and the
// client tells the one of Ryza from the one of Yumia by the version of each
// recipe.
// Rows of an activity no rotation in the file lists (the official calendar's,
// the rotations of before the chronological set) are never touched: they stay
// live and whichever rotation opens that activity finds them.

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	rotationCurrentKey    = "rotation/current"
	rotationSlotPrefix    = "rotation/slot/"
	rotationOldSlotPrefix = "rotation/slot-old/"
	rotationRestartKey    = "rotation/restart-token"
)

// rotationScope is what belongs to a rotation in the base.
type rotationScope struct {
	Activities []uint32 `json:"activities"`
	Hubs       []uint32 `json:"hubs,omitempty"`
	Games      []uint32 `json:"games,omitempty"`
	Tasks      []uint32 `json:"tasks,omitempty"`
}

func (scope rotationScope) ids(kind string) []uint32 {
	switch kind {
	case "activity":
		return scope.Activities
	case "hub":
		return scope.Hubs
	case "game":
		return scope.Games
	case "task":
		return scope.Tasks
	}
	return nil
}

// rotationCurrent is the rotation the base was last run with.
type rotationCurrent struct {
	ID         string        `json:"id"`
	Generation string        `json:"generation"`
	Since      string        `json:"since"`
	Scope      rotationScope `json:"scope"`
}

// rotationSlot is a rotation's saved event state.
type rotationSlot struct {
	SavedAt string                  `json:"saved_at"`
	Tables  map[string][]db.SlotRow `json:"tables"`
}

// rotationSlotTables are the tables holding event state, with the column
// that ties a row to a rotation. Not here on purpose: chapter_progress and the
// other chapter_* tables (progress of a map is the commander's, the War
// Archives show it), commander_task_counters (the commander's own totals) and
// everything not about events.
var rotationSlotTables = []struct{ table, column, kind string }{
	{"commander_activities", "activity_id", "activity"},
	{"commander_activity_key_values", "activity_id", "activity"},
	{"commander_activity_tasks", "act_id", "activity"},
	{"activity_fleet_ships", "activity_id", "activity"},
	{"activity_fleet_meowfficers", "activity_id", "activity"},
	{"activity_boss_marks", "activity_id", "activity"},
	// challenge_ships and challenge_meowfficers cascade from challenge_runs:
	// taken before it (or the cascade drops them unsaved), restored after it
	// (restoreSlotTables goes in reverse)
	{"challenge_meowfficers", "activity_id", "activity"},
	{"challenge_records", "activity_id", "activity"},
	{"challenge_ships", "activity_id", "activity"},
	{"challenge_runs", "activity_id", "activity"},
	{"commander_auction", "activity_id", "activity"},
	{"commander_city_rebuild", "activity_id", "activity"},
	{"commander_city_rebuild_buffs", "activity_id", "activity"},
	{"commander_city_rebuild_units", "activity_id", "activity"},
	{"commander_coloring_awards", "activity_id", "activity"},
	{"commander_coloring_cells", "activity_id", "activity"},
	{"commander_feast_invitations", "activity_id", "activity"},
	{"commander_feast_ships", "activity_id", "activity"},
	{"commander_feasts", "activity_id", "activity"},
	{"commander_island_nodes", "activity_id", "activity"},
	{"new_server_shop_goods", "activity_id", "activity"},
	{"new_server_shop_sub_goods", "activity_id", "activity"},
	{"commander_minigame_hubs", "hub_id", "hub"},
	{"commander_minigame_data", "game_id", "game"},
	{"commander_minigame_scores", "game_id", "game"},
	{"commander_minigame_values", "game_id", "game"},
	{"commander_tasks", "task_id", "task"},
}

// rotationTaskTypes are the activity types whose config_data lists tasks kept
// in commander_tasks (the task lists, the skin magazines' pools, the events'
// own missions).
var rotationTaskTypes = map[uint32]bool{
	activityTypeTasks: true, activityTypeTaskList: true, activityTypeTaskPool: true, activityTypeTaskRyza: true,
	activityTypeNotTraceable: true, activityTypePtHei5: true, activityTypeBossRushDalCollab: true,
	activityTypeRandomDailyTask: true, activityTypeURExchange: true,
}

// rotationTasksOf are an activity's own tasks, as rotationTaskTypes reads
// them: a pass's are its groups' tasks (config_data are battlepass task
// groups: 7301 lists 1-13 and 7306 41-53, the main story's "Clear 1-1"...),
// the collab boss rush has none (config_data are its series), the others'
// are their config_data. Read as task ids, the groups and series took main
// story tasks out with the rotation.
func rotationTasksOf(config activityConfig) []uint32 {
	switch {
	case config.Type == activityTypeBossRushDalCollab:
		return nil
	case config.Type == activityTypeRandomDailyTask:
		// its config_data is empty: the pool is its UR exchange's "Daily Random
		// Missions" (randomdaily.go); left out, the day's draws outlived the
		// rotation
		return randomDailyPools()[config.ID]
	case isPassType(config.Type):
		groups, _ := passGroups(config, time.Time{})
		var tasks []uint32
		for _, group := range groups {
			tasks = append(tasks, group.tasks...)
		}
		return tasks
	}
	return checkIDs(config.ConfigData)
}

// rotationTaskUniverse is every task some activity owns (rotationTasksOf):
// the only tasks a rotation slot may hold.
func rotationTaskUniverse() map[uint32]bool {
	out := map[uint32]bool{}
	for _, config := range activityConfigs {
		if rotationTaskTypes[config.Type] {
			for _, task := range rotationTasksOf(config) {
				out[task] = true
			}
		}
	}
	return out
}

// rotationScopeOf is the scope of a rotation, with the tables as it has them.
func rotationScopeOf(rotation gamedata.RotationEntry, all []gamedata.RotationEntry) rotationScope {
	var scope rotationScope
	own := map[uint32]bool{}
	for _, event := range rotation.Events {
		for _, id := range event.Activities {
			if _, ok := activityConfigs[id]; ok && !own[id] {
				own[id] = true
				scope.Activities = append(scope.Activities, id)
			}
		}
	}
	// by its own rules, not the active rotation's: r08 plays Sweet Workshop (game 50)
	// in another hub than r14, and what each has of it is its own
	games, _ := gamedata.RotationTable[struct {
		HubID uint32 `json:"hub_id"`
	}](rotation, "mini_game")
	// the tasks of activities no rotation lists stay out of every scope, but the ones of
	// a run that ended and nobody can open: its missions are the ones of the run listed
	listed := map[uint32]bool{}
	for _, other := range all {
		for _, event := range other.Events {
			for _, id := range event.Activities {
				listed[id] = true
			}
		}
	}
	foreign := map[uint32]bool{}
	for id, config := range activityConfigs {
		_, gallery := permanentActivities[id]
		if !listed[id] && rotationTaskTypes[config.Type] && (gallery || !stopped(config)) {
			for _, task := range rotationTasksOf(config) {
				foreign[task] = true
			}
		}
	}
	hubs, tasks := map[uint32]bool{}, map[uint32]bool{}
	for _, id := range scope.Activities {
		config := activityConfigs[id]
		if config.Type == activityTypeMiniGameHub && config.ConfigID != 0 {
			hubs[config.ConfigID] = true
		}
		if rotationTaskTypes[config.Type] {
			for _, task := range rotationTasksOf(config) {
				if _, ok := taskConfigs[task]; ok && !foreign[task] {
					tasks[task] = true
				}
			}
		}
	}
	for hub := range hubs {
		scope.Hubs = append(scope.Hubs, hub)
	}
	for id, game := range games {
		if hubs[game.HubID] {
			scope.Games = append(scope.Games, id)
		}
	}
	for task := range tasks {
		scope.Tasks = append(scope.Tasks, task)
	}
	slices.Sort(scope.Activities)
	slices.Sort(scope.Hubs)
	slices.Sort(scope.Games)
	slices.Sort(scope.Tasks)
	return scope
}

// stopped tells whether an activity is closed for good: its time is "stop".
func stopped(config activityConfig) bool {
	return !config.Time.Always && config.Time.NewUser == nil && config.Time.Start.IsZero() && config.Time.End.IsZero()
}

// activityTypeMiniGameHub is ActivityConst.ACTIVITY_TYPE_MINIGAME: config_id
// its mini_game_hub.
const activityTypeMiniGameHub = 57

func rotationSlotKey(prefix, generation, id string) string {
	return prefix + generation + "/" + id
}

func readSlotJSON(ctx context.Context, queries *db.Queries, key string, into any) (bool, error) {
	raw, err := queries.GetLocalSetting(ctx, key)
	if err != nil || raw == nil {
		return false, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	return true, decoder.Decode(into)
}

func writeSlotJSON(ctx context.Context, queries *db.Queries, key string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return queries.SetLocalSetting(ctx, key, raw)
}

// startLocal runs the rotation switch and then starts the layer's background
// loops (Register calls it right after loading the game data): the switch
// first, alone with the base, and a failed one stops the server.
func (game *Game) startLocal() {
	dataLoadedOnce.Do(func() { close(dataLoaded) }) // local_clientfile.go
	if err := game.rotationSwitch(); err != nil {
		panic(err.Error())
	}
	go game.infiniteResourcesLoop() // local_infiniteresources.go
	go game.shopRefreshLoop()       // local_shoprefresh.go
	go game.guildBotsLoop()         // local_guildbots.go
	go game.botBossesLoop()         // local_worldbossbots.go
	go game.finishedPagesLoop()     // local_finishedpages.go
}

// rotationSwitch runs once at startup, before anyone can log in and before
// the background loops (the guild bots' would contend for the base). A
// failure stops the start: the base is as it was
// (one transaction) but the tables are already the new rotation's, and a
// session played that way would mix both rotations' state at the next switch.
func (game *Game) rotationSwitch() error {
	if game.DB == nil {
		return nil
	}
	config, _, ok, err := gamedata.ReadRotation()
	if err != nil || !ok {
		return game.rotationUnread(err)
	}
	ctx := context.Background()
	err = game.DB.InTx(ctx, func(queries *db.Queries) error {
		now := time.Now()
		if err := renumberRotations(ctx, queries, config, now); err != nil { // local_rotationnumbers.go
			return err
		}
		if err := switchRotation(ctx, queries, config, now); err != nil {
			return err
		}
		return mergeReplaced(ctx, queries, config, now) // local_rotationreplaced.go
	})
	if err != nil {
		logger.WithFields("Rotation").Warn("ROTATION SWITCH FAILED, the base was left as it was: " + err.Error())
		return fmt.Errorf("rotation switch to %q failed (the base was left as it was; start again, or `events use` the rotation before): %w", config.Active, err)
	}
	return nil
}

// rotationUnread is what a start without event_rotation.json does: with one that can't
// be read, or a base that was playing a rotation, it stops. The official calendar in its
// place would close the events being played, and what the server settles of a closed
// event when a commander enters (a lent ship leaves, for good) can't be undone.
func (game *Game) rotationUnread(unread error) error {
	if unread != nil {
		return fmt.Errorf("%s can't be read: mend it, or take it away to play the official calendar: %w", gamedata.RotationFile, unread)
	}
	var current rotationCurrent
	if _, err := readSlotJSON(context.Background(), game.DB.Queries, rotationCurrentKey, &current); err != nil {
		return err
	}
	if current.ID != "" {
		return fmt.Errorf("%s isn't there and the base was playing rotation %s: put it back (`events official` leaves a rotation without losing what was done in it)", gamedata.RotationFile, current.ID)
	}
	return nil
}

// switchRotation moves the event state between the live tables and the
// rotation slots when the active rotation changed, and closes what can't
// outlive its event.
func switchRotation(ctx context.Context, queries *db.Queries, config gamedata.RotationConfig, now time.Time) error {
	var active rotationCurrent
	if rotation, found := config.Find(config.Active); found {
		active = rotationCurrent{ID: rotation.ID, Generation: config.Generation, Since: now.In(gamedata.Zone()).Format(time.DateOnly),
			Scope: rotationScopeOf(rotation, config.Rotations)}
	}
	var current rotationCurrent
	known, err := readSlotJSON(ctx, queries, rotationCurrentKey, &current)
	if err != nil {
		return err
	}
	// a restart asked with `events use <id> --restart`: once per token
	restart := false
	if config.Restart.Token != "" && config.Restart.ID == active.ID {
		raw, err := queries.GetLocalSetting(ctx, rotationRestartKey)
		if err != nil {
			return err
		}
		restart = string(raw) != config.Restart.Token
	}
	same := known && current.ID == active.ID && current.Generation == active.Generation
	if same && !restart {
		// the same rotation: its scope follows the file (an activity added to it)
		if !slices.Equal(current.Scope.Activities, active.Scope.Activities) || !slices.Equal(current.Scope.Tasks, active.Scope.Tasks) {
			active.Since = current.Since
			return writeSlotJSON(ctx, queries, rotationCurrentKey, active)
		}
		return nil
	}
	saved, restored := 0, 0
	universe := rotationTaskUniverse()
	if known && current.ID != "" {
		// leaving current: its state to its slot (on top of what the slot had
		// of tables the base no longer fills). A scope stored by an older
		// binary may name main story tasks (rotationTasksOf): they stay live
		current.Scope.Tasks = slices.DeleteFunc(current.Scope.Tasks, func(task uint32) bool { return !universe[task] })
		slot, err := takeRotationRows(ctx, queries, current.Scope)
		if err != nil {
			return err
		}
		slot.SavedAt = now.Format(time.RFC3339)
		for _, rows := range slot.Tables {
			saved += len(rows)
		}
		prefix := rotationSlotPrefix
		if same && restart {
			// started over: what there was is kept apart, never restored
			prefix = rotationOldSlotPrefix + now.Format("20060102-150405") + "/"
		} else if err := setSlotApart(ctx, queries, rotationSlotKey(rotationSlotPrefix, current.Generation, current.ID), current, now); err != nil {
			return err
		}
		if err := writeSlotJSON(ctx, queries, rotationSlotKey(prefix, current.Generation, current.ID), slot); err != nil {
			return err
		}
	}
	if active.ID != "" {
		key := rotationSlotKey(rotationSlotPrefix, active.Generation, active.ID)
		var slot rotationSlot
		found, err := readSlotJSON(ctx, queries, key, &slot)
		if err != nil {
			return err
		}
		switch {
		case found && restart && !same:
			// started over while away: the saved state is set apart
			if err := writeSlotJSON(ctx, queries, rotationSlotKey(rotationOldSlotPrefix+now.Format("20060102-150405")+"/", active.Generation, active.ID), slot); err != nil {
				return err
			}
			if err := queries.SetLocalSetting(ctx, key, []byte("{}")); err != nil {
				return err
			}
		case found && !restart:
			for _, table := range restoreSlotTables(slot) {
				rows := slot.Tables[table]
				if has, err := queries.HasTable(ctx, table); err != nil {
					return err
				} else if !has {
					continue
				}
				if table == "commander_tasks" {
					// main story tasks an older binary saved here (rotationTasksOf)
					// come back only where the live table has no row of theirs:
					// never on top of the commander's progress since
					var err error
					if rows, err = keepForeignTaskRows(ctx, queries, rows, universe); err != nil {
						return err
					}
				}
				if err := queries.PutRows(ctx, table, rows); err != nil {
					return err
				}
				restored += len(rows)
			}
			// restored: the slot is empty until the rotation is left again
			if err := queries.SetLocalSetting(ctx, key, []byte("{}")); err != nil {
				return err
			}
		}
	}
	if restart {
		if err := queries.SetLocalSetting(ctx, rotationRestartKey, []byte(config.Restart.Token)); err != nil {
			return err
		}
	}
	dropped, err := closeForeignSorties(ctx, queries, now)
	if err != nil {
		return err
	}
	if err := writeSlotJSON(ctx, queries, rotationCurrentKey, active); err != nil {
		return err
	}
	from := current.ID
	if !known {
		from = "(first run with rotation slots)"
	} else if from == "" {
		from = "official calendar"
	}
	to := active.ID
	if to == "" {
		to = "official calendar"
	}
	logger.WithFields("Rotation").Info(fmt.Sprintf("switched %s -> %s%s: %d rows of event state saved to the slot left, %d restored, %d sorties on closed event maps dropped",
		from, to, map[bool]string{true: " (started over)", false: ""}[restart], saved, restored, dropped))
	return nil
}

// setSlotApart keeps what the slot of the rotation being left still holds, if anything:
// it is emptied when the rotation is entered, and nothing kept is written over.
func setSlotApart(ctx context.Context, queries *db.Queries, key string, current rotationCurrent, now time.Time) error {
	var there rotationSlot
	if _, err := readSlotJSON(ctx, queries, key, &there); err != nil || len(there.Tables) == 0 {
		return err
	}
	logger.WithFields("Rotation").Warn("the slot of " + current.ID + " had something saved while it was the active rotation: it is set apart")
	return writeSlotJSON(ctx, queries, rotationSlotKey(rotationOldSlotPrefix+now.Format("20060102-150405")+"/", current.Generation, current.ID), there)
}

// restoreSlotTables is the order to put a slot's tables back: rotationSlotTables
// in reverse (a parent before the tables that reference it), then any other
// table the slot holds, sorted.
func restoreSlotTables(slot rotationSlot) []string {
	var out []string
	known := map[string]bool{}
	for i := len(rotationSlotTables) - 1; i >= 0; i-- {
		table := rotationSlotTables[i].table
		known[table] = true
		if _, ok := slot.Tables[table]; ok {
			out = append(out, table)
		}
	}
	var rest []string
	for table := range slot.Tables {
		if !known[table] {
			rest = append(rest, table)
		}
	}
	slices.Sort(rest)
	return append(out, rest...)
}

// keepForeignTaskRows drops from a slot's commander_tasks rows the ones of a
// task no activity owns (universe) that the live table already has.
func keepForeignTaskRows(ctx context.Context, queries *db.Queries, rows []db.SlotRow, universe map[uint32]bool) ([]db.SlotRow, error) {
	out := rows[:0:0]
	for _, row := range rows {
		task, commander := slotInt(row["task_id"]), slotInt(row["commander_id"])
		if !universe[uint32(task)] {
			_, err := queries.GetTask(ctx, db.GetTaskParams{CommanderID: uint32(commander), TaskID: uint32(task)})
			if err == nil {
				continue // live: the commander's own progress wins
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return nil, err
			}
		}
		out = append(out, row)
	}
	return out, nil
}

// slotInt is a slot row's integer column: int64 from the live tables,
// json.Number once read back from a slot (readSlotJSON).
func slotInt(value any) int64 {
	switch v := value.(type) {
	case int64:
		return v
	case json.Number:
		n, _ := v.Int64()
		return n
	case float64:
		return int64(v)
	case bool: // a BOOLEAN column
		if v {
			return 1
		}
	}
	return 0
}

// takeRotationRows moves a scope's rows out of the live tables.
func takeRotationRows(ctx context.Context, queries *db.Queries, scope rotationScope) (rotationSlot, error) {
	slot := rotationSlot{Tables: map[string][]db.SlotRow{}}
	// a ship still lent (list npcLoanList, value 1) stays live: syncNpcLoans
	// takes the ship back at the next login, as at an event's end, and its
	// activity is saved as not lent yet, so resuming the rotation lends it again
	lent := map[int64]bool{}
	for _, entry := range rotationSlotTables {
		ids := scope.ids(entry.kind)
		if len(ids) == 0 {
			continue
		}
		if has, err := queries.HasTable(ctx, entry.table); err != nil {
			return slot, err
		} else if !has {
			continue
		}
		var skip func(db.SlotRow) bool
		if entry.table == "commander_activity_key_values" {
			skip = func(row db.SlotRow) bool {
				list, _ := row["list_key"].(int64)
				value, _ := row["value"].(int64)
				if list == npcLoanList && value == 1 {
					activity, _ := row["activity_id"].(int64)
					lent[activity] = true
					return true
				}
				return false
			}
		}
		rows, err := queries.TakeRows(ctx, entry.table, entry.column, ids, skip)
		if err != nil {
			return slot, fmt.Errorf("%s: %w", entry.table, err)
		}
		if len(rows) > 0 {
			slot.Tables[entry.table] = rows
		}
	}
	// key values are read after the activities' rows (the table order): the
	// lent ones are known now
	for _, row := range slot.Tables["commander_activities"] {
		if activity, _ := row["activity_id"].(int64); lent[activity] {
			row["data1"], row["data2"] = int64(0), int64(0)
		}
	}
	return slot, nil
}

// closeForeignSorties drops the sorties under way on a map of an event that
// is not open (the rotation it belongs to was left): the client would be
// sent into a closed map at login.
func closeForeignSorties(ctx context.Context, queries *db.Queries, now time.Time) (int, error) {
	owners, err := queries.ListChapterStateOwners(ctx)
	if err != nil {
		return 0, err
	}
	dropped := 0
	for _, commanderID := range owners {
		row, err := queries.GetChapterState(ctx, commanderID)
		if err != nil {
			return dropped, err
		}
		info := &protobuf.CURRENTCHAPTERINFO{}
		if (proto.UnmarshalOptions{AllowPartial: true}).Unmarshal(row.State, info) != nil {
			continue
		}
		activity := chapterActIDs()[info.GetId()]
		if activity == 0 {
			continue
		}
		if _, open := openActivity(activity, now); open {
			continue
		}
		if err := queries.DeleteChapterState(ctx, commanderID); err != nil {
			return dropped, err
		}
		dropped++
	}
	return dropped, nil
}

// The layer comes in through the engine's extension points.
func init() {
	serverStartExt = (*Game).startLocal
}
