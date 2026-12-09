package game

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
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
