package game

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
)

// leftOutRows are the rows of the tables loadGameData left out for not fitting the
// type it reads them as (gamedata.LeftOutRow), by "table as type".
type leftOutRows struct {
	mu   sync.Mutex
	rows map[string]*leftOutTable
}

type leftOutTable struct {
	ids   []uint32
	first string // why the first one doesn't fit
	odd   []uint32
}

var leftOut = leftOutRows{rows: map[string]*leftOutTable{}}

func (l *leftOutRows) add(table, as string, id uint32, err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	key := table + " as " + as
	kept := l.rows[key]
	if kept == nil {
		kept = &leftOutTable{first: err.Error()}
		l.rows[key] = kept
	}
	kept.ids = append(kept.ids, id)
	if !strings.Contains(err.Error(), "cannot unmarshal string into") {
		kept.odd = append(kept.odd, id)
	}
}

// leftOutKnown are the rows that may be left out: nothing hangs from them.
var leftOutKnown = map[string][]uint32{
	// two test stages of the client, whose loot is "" and not a list
	"expedition_data_template as game.expeditionAwardsConfig": {1250825, 1250826},
	// the airport, with no arguments of its own and the type 0 it reads as
	"land_based_template as game.landBase": {13},
}

// leftOutEmpty are the tables whose rows without what the reader looks for have "" there
// instead of a list: those are left out, and only a row with something else counts. So it
// is with the ones read as a struct with no name, by the few columns they are looked up by.
var leftOutEmpty = map[string]string{
	"activity_single_enemy as game.variableEnemy":    "a stage without targets to choose",
	"activity_event_worldboss as game.actBossConfig": "a boss without stages of its own",
}

// unknown are the rows left out that nobody has looked at, by table.
func (l *leftOutRows) unknown() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	var found []string
	for table, left := range l.rows {
		if strings.HasPrefix(table, " as ") {
			continue // read apart on purpose, for the rows that have what it looks for
		}
		ids := left.ids
		if leftOutEmpty[table] != "" || strings.Contains(table, " as struct {") {
			ids = left.odd
		}
		for _, id := range ids {
			if !slices.Contains(leftOutKnown[table], id) {
				found = append(found, fmt.Sprintf("%s: %d rows left out, among them %d (the first one: %s)", table, len(left.ids), id, left.first))
				break
			}
		}
	}
	slices.Sort(found)
	return found
}

// TestOracle_Data_RowsLeftOut: every row of the tables the server reads fits the type it
// is read as. One that doesn't is left out without a word, and what it holds isn't there
// (the thirteen combined menus of the island's restaurants, for an unlock_type of -1): a
// table of a new client version with an odd row shows up here. The tables read when they
// are first needed are looked at when the whole run ends (run, in testmain_test.go).
func TestOracle_Data_RowsLeftOut(t *testing.T) {
	for _, table := range leftOut.unknown() {
		t.Error(table)
	}
}
