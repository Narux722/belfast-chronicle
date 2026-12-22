package game

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"google.golang.org/protobuf/proto"
)

// templatesOfFile picks, always the same ones, two templates of the same
// Archive group with different stars and one from each of three other
// groups.
func templatesOfFile(t *testing.T) ([2]uint32, [3]uint32) {
	t.Helper()
	ids := make([]uint32, 0, len(ownableShips))
	for id := range ownableShips {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	byGroup := map[uint32][]uint32{}
	var groups []uint32
	for _, id := range ids {
		group := shipGroup(id)
		if !archiveGroups[group] {
			continue
		}
		if len(byGroup[group]) == 0 {
			groups = append(groups, group)
		}
		byGroup[group] = append(byGroup[group], id)
	}
	var pair [2]uint32
	var others [3]uint32
	n := 0
	for _, group := range groups {
		templates := byGroup[group]
		last := templates[len(templates)-1]
		if pair[0] == 0 && len(templates) > 1 && ownableShips[templates[0]].Star < ownableShips[last].Star {
			pair = [2]uint32{templates[0], last}
			continue
		}
		if n < len(others) {
			others[n] = templates[0]
			n++
		}
	}
	if pair[0] == 0 || n < len(others) {
		t.Fatalf("the data does not give a group with two templates and three others: %v %v", pair, others)
	}
	return pair, others
}

// TestPerf_Archive_RaisesTheSameAsShipByShip: building the Archive entries
// from the ships reading the entries once and writing only the ones a ship
// raises leaves the same as one UPDATE per ship. The scenario has what sets
// them apart: two ships of the same group (the entry rises to the best value
// of the two), an entry below its ship, one above it (not touched), one
// halfway (only what it lacks rises), a ship with an oath and a group
// without an entry (not created).
func TestPerf_Archive_RaisesTheSameAsShipByShip(t *testing.T) {
	pair, others := templatesOfFile(t)
	ctx := t.Context()
	build := func() (*Game, uint32) {
		t.Helper()
		game := newGame(t)
		c := newTestCommander(t, game.DB, time.Now())
		for _, template := range []uint32{pair[0], pair[1], others[0], others[1], others[2]} {
			inTx(t, game, c.ID, func(tx *Tx) error {
				_, err := tx.addShip(template, 0)
				return err
			})
		}
		ships, err := game.DB.ListShipsByCommander(ctx, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, ship := range ships {
			change := db.UpdateShipBattleStateParams{ID: ship.ID, CommanderID: c.ID, Level: ship.Level, Exp: ship.Exp, Intimacy: ship.Intimacy, Energy: ship.Energy}
			switch ship.TemplateID {
			case pair[0]:
				change.Level, change.Intimacy = 90, 7000
			case pair[1]:
				change.Level, change.Intimacy = 40, 9000
			case others[0]:
				change.Level, change.Intimacy = 70, 6000
				if err := game.DB.ProposeShip(ctx, db.ProposeShipParams{Propose: 1, ID: ship.ID, CommanderID: c.ID}); err != nil {
					t.Fatal(err)
				}
			case others[1]:
				change.Level, change.Intimacy = 50, 5500
			case others[2]:
				change.Level, change.Intimacy = 30, 5200
			default:
				continue // the ship the commander starts with
			}
			if err := game.DB.UpdateShipBattleState(ctx, change); err != nil {
				t.Fatal(err)
			}
		}
		// the entries, as a server that did not raise them would leave them
		set := func(template, level, affinity, stars, oath uint32) {
			t.Helper()
			n, err := game.DB.ArchivesSetShipGroup(ctx, db.ArchivesSetShipGroupParams{
				CommanderID: c.ID, GroupID: shipGroup(template), LvMax: level, IntimacyMax: affinity, Star: stars, MarryFlag: oath})
			if err != nil || n != 1 {
				t.Fatalf("entry of group %d: %d rows, %v", shipGroup(template), n, err)
			}
		}
		set(pair[0], 1, 0, 1, 0)         // below its two ships
		set(others[0], 70, 100, 1, 0)    // halfway: the level is already there
		set(others[1], 125, 20000, 6, 1) // above: not touched
		if n, err := game.DB.ArchivesDeleteShipGroup(ctx, db.ArchivesDeleteShipGroupParams{CommanderID: c.ID, GroupID: shipGroup(others[2])}); err != nil || n != 1 {
			t.Fatalf("deleting group %d's entry: %d rows, %v", shipGroup(others[2]), n, err)
		}
		return game, c.ID
	}
	logins := func(game *Game, commander uint32) []db.CommanderShipGroup {
		t.Helper()
		groups, err := game.DB.ListShipGroups(ctx, commander)
		if err != nil {
			t.Fatal(err)
		}
		for i := range groups {
			groups[i].CommanderID = 0 // each database numbers its commander
		}
		slices.SortFunc(groups, func(a, b db.CommanderShipGroup) int { return int(a.GroupID) - int(b.GroupID) })
		return groups
	}

	// as it was: one UPDATE per ship
	old, oldCommander := build()
	ships, err := old.DB.ListShipsByCommander(ctx, oldCommander)
	if err != nil {
		t.Fatal(err)
	}
	for _, ship := range ships {
		if _, err := raiseShipGroup(ctx, old.DB.Queries, ship); err != nil {
			t.Fatal(err)
		}
	}
	fresh, newCommander := build()
	if err := raiseShipGroups(ctx, fresh.DB.Queries, newCommander); err != nil {
		t.Fatal(err)
	}
	expected, obtained := logins(old, oldCommander), logins(fresh, newCommander)
	if !slices.Equal(expected, obtained) {
		t.Fatalf("the entries are not left as with one UPDATE per ship:\n now    %+v\n before %+v", obtained, expected)
	}

	// and what had to happen, happened
	by := map[uint32]db.CommanderShipGroup{}
	for _, login := range obtained {
		by[login.GroupID] = login
	}
	if e := by[shipGroup(pair[0])]; e.LvMax != 90 || e.IntimacyMax != 9000 || e.Star != ownableShips[pair[1]].Star {
		t.Errorf("two ships of the same group: %+v, expected level 90, affinity 9000 and the best one's stars (%d)", e, ownableShips[pair[1]].Star)
	}
	if e := by[shipGroup(others[0])]; e.LvMax != 70 || e.IntimacyMax != 6000 || e.MarryFlag != 1 {
		t.Errorf("the halfway entry: %+v, expected level 70, affinity 6000 and the oath", e)
	}
	if e := by[shipGroup(others[1])]; e.LvMax != 125 || e.IntimacyMax != 20000 || e.Star != 6 || e.MarryFlag != 1 {
		t.Errorf("the entry above its ship changed: %+v", e)
	}
	if _, this := by[shipGroup(others[2])]; this {
		t.Error("the entry of a group that did not have it was created")
	}
	// again, with nothing to raise: nothing changes
	if err := raiseShipGroups(ctx, fresh.DB.Queries, newCommander); err != nil {
		t.Fatal(err)
	}
	if other := logins(fresh, newCommander); !slices.Equal(obtained, other) {
		t.Errorf("a second pass changed the entries:\n %+v\n %+v", other, obtained)
	}
}

// TestPerf_Tasks_OneReadPerPass: the progress of the tasks computed from the
// commander's state gives the same with a single read of the frontier town,
// of the claimed tasks, of the activities' lists and of the open activities
// for all the tasks of a pass as reading everything again for each task,
// which is what it did. It runs on a copy of a real database (PERF_DB),
// with every task of the data: it is where there is an open town, claimed
// tasks and lists with something.
func TestPerf_Tasks_OneReadPerPass(t *testing.T) {
	origin := os.Getenv("PERF_DB")
	if origin == "" {
		t.Skip("no PERF_DB: the comparison needs a database with state")
	}
	dup := filepath.Join(t.TempDir(), "belfast.db")
	if err := copyFile(origin, dup); err != nil {
		t.Fatal(err)
	}
	game := &Game{DB: openBase(t, dup)}
	ctx := t.Context()
	ids := make([]uint32, 0, len(taskConfigs))
	for id := range taskConfigs {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	a := newQuestState(ctx, game.DB.Queries, 1)
	computed, withValue, different := 0, 0, 0
	for _, id := range ids {
		config := taskConfigs[id]
		value, ok, err := a.progress(config)
		singleValue, singleOk, singleErr := newQuestState(ctx, game.DB.Queries, 1).progress(config)
		if (err == nil) != (singleErr == nil) || ok != singleOk || value != singleValue {
			different++
			if different <= 10 {
				t.Errorf("task %d (sub type %d): %d %v %v in the pass, %d %v %v alone", id, config.SubType, value, ok, err, singleValue, singleOk, singleErr)
			}
		}
		if ok {
			computed++
			if value > 0 {
				withValue++
			}
		}
	}
	if computed == 0 || withValue == 0 {
		t.Fatalf("the comparison looked at nothing: %d tasks computed, %d with progress", computed, withValue)
	}
	t.Logf("%d tasks, %d computed from the state (%d with progress), %d different", len(ids), computed, withValue, different)
}

// TestPerf_Commit_OneShipRead: the three passes that work progress out after
// a request's task events (the research catch-up tasks, the tasks whose
// progress is a state, the META ships' missions) give the same with the dock
// read once for the three as with each reading it on its own, which is what
// they did. It runs on copies of a real database (PERF_DB), with one event of
// every sub type the META missions count, so the three of them have work.
func TestPerf_Commit_OneShipRead(t *testing.T) {
	origin := os.Getenv("PERF_DB")
	if origin == "" {
		t.Skip("no PERF_DB: the comparison needs a database with state")
	}
	now := time.Now()
	type outcome struct {
		pushes   []string
		progress map[uint32]uint32
		shared   bool
	}
	run := func(share bool) outcome {
		dup := filepath.Join(t.TempDir(), "belfast.db")
		if err := copyFile(origin, dup); err != nil {
			t.Fatal(err)
		}
		game := &Game{DB: openBase(t, dup)}
		ctx := t.Context()
		out := outcome{progress: map[uint32]uint32{}}
		wire := func(msg proto.Message) string {
			raw, err := proto.MarshalOptions{Deterministic: true}.Marshal(msg)
			if err != nil {
				t.Fatal(err)
			}
			return fmt.Sprintf("%T %x", msg, raw)
		}
		err := game.DB.InTx(ctx, func(queries *db.Queries) error {
			dock, err := queries.ListShipsByCommander(ctx, 1)
			if err != nil {
				return err
			}
			var fleet []uint32
			for _, ship := range dock[:min(6, len(dock))] {
				fleet = append(fleet, ship.ID)
			}
			events := []TaskEvent{{SubType: 4000000, Count: 1}}
			for _, subType := range slices.Sorted(maps.Keys(metaTaskSubTypes())) {
				events = append(events, TaskEvent{SubType: subType, Target: 100, Count: 1, Fleet: fleet})
			}
			var ships *commanderShips
			if share {
				ships = newCommanderShips(ctx, queries, 1)
			}
			catchup, err := tecCatchupProgress(ctx, queries, 1, now, ships)
			if err != nil {
				return err
			}
			for _, id := range slices.Sorted(maps.Keys(catchup)) {
				out.pushes = append(out.pushes, fmt.Sprintf("catch-up %d=%d", id, catchup[id]))
			}
			derived, err := derivedQuestsAfterEvents(ctx, queries, 1, len(events) > 0, ships)
			if err != nil {
				return err
			}
			for _, msg := range derived {
				out.pushes = append(out.pushes, wire(msg))
			}
			meta, err := countMetaTasks(ctx, queries, 1, events, now, ships)
			if err != nil {
				return err
			}
			for _, msg := range meta {
				out.pushes = append(out.pushes, wire(msg))
			}
			tasks, err := queries.ListTasks(ctx, 1)
			if err != nil {
				return err
			}
			for _, task := range tasks {
				out.progress[task.TaskID] = task.Progress
			}
			out.shared = ships != nil && ships.read
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	apart, once := run(false), run(true)

	// what each pass works out from the ships, value by value: the catch-up
	// facts and the progress of every task of the data computed from the state
	dup := filepath.Join(t.TempDir(), "belfast.db")
	if err := copyFile(origin, dup); err != nil {
		t.Fatal(err)
	}
	game := &Game{DB: openBase(t, dup)}
	ctx := t.Context()
	shared := newCommanderShips(ctx, game.DB.Queries, 1)
	factsApart, err := loadTecCatchupFacts(ctx, game.DB.Queries, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	factsOnce, err := loadTecCatchupFacts(ctx, game.DB.Queries, 1, shared)
	if err != nil {
		t.Fatal(err)
	}
	if len(factsOnce.levels) == 0 || !reflect.DeepEqual(factsApart, factsOnce) {
		t.Errorf("the catch-up facts differ or are empty: %d and %d ship groups", len(factsApart.levels), len(factsOnce.levels))
	}
	stateApart, stateOnce := newQuestState(ctx, game.DB.Queries, 1), newQuestState(ctx, game.DB.Queries, 1)
	stateOnce.shared = shared
	computed, withValue, different := 0, 0, 0
	for _, id := range slices.Sorted(maps.Keys(taskConfigs)) {
		config := taskConfigs[id]
		value, ok, err := stateApart.progress(config)
		onceValue, onceOk, onceErr := stateOnce.progress(config)
		if (err == nil) != (onceErr == nil) || ok != onceOk || value != onceValue {
			different++
			if different <= 10 {
				t.Errorf("task %d (sub type %d): %d %v %v each reading, %d %v %v with one read", id, config.SubType, value, ok, err, onceValue, onceOk, onceErr)
			}
		}
		if ok {
			computed++
			if value > 0 {
				withValue++
			}
		}
	}
	if computed == 0 || withValue == 0 {
		t.Fatalf("the comparison looked at nothing: %d tasks computed, %d with progress", computed, withValue)
	}
	t.Logf("%d ship groups in the catch-up facts; %d tasks computed from the state (%d with progress), %d different", len(factsOnce.levels), computed, withValue, different)
	if !once.shared {
		t.Fatal("the comparison looked at nothing: no pass asked for the ships")
	}
	if len(once.progress) == 0 {
		t.Fatal("the comparison looked at nothing: the commander has no tasks")
	}
	if !slices.Equal(apart.pushes, once.pushes) {
		t.Errorf("the pushes differ:\n each reading: %d %v\n one read: %d %v", len(apart.pushes), apart.pushes, len(once.pushes), once.pushes)
	}
	if !maps.Equal(apart.progress, once.progress) {
		t.Errorf("the tasks' progress differs (%d and %d tasks)", len(apart.progress), len(once.progress))
	}
	t.Logf("%d pushes and %d tasks, the same both ways", len(once.pushes), len(once.progress))
}
