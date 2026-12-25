package game

import (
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
}

// leftOutKnown are the rows that may be left out: nothing hangs from them.
var leftOutKnown = map[string][]uint32{
	// two test stages of the client, whose loot is "" and not a list
	"expedition_data_template as game.expeditionAwardsConfig": {1250825, 1250826},
}

// TestOracle_Data_RowsLeftOut: every row of the tables the server reads fits the type it
// is read as. One that doesn't is left out without a word, and what it holds isn't there
// (the thirteen combined menus of the island's restaurants, for an unlock_type of -1): a
// table of a new client version with an odd row shows up here.
func TestOracle_Data_RowsLeftOut(t *testing.T) {
	leftOut.mu.Lock()
	defer leftOut.mu.Unlock()
	for table, left := range leftOut.rows {
		if strings.HasPrefix(table, " as ") {
			continue // read apart on purpose, for the rows that have what it looks for
		}
		for _, id := range left.ids {
			if !slices.Contains(leftOutKnown[table], id) {
				t.Errorf("%s: %d rows left out, among them %d (the first one: %s)", table, len(left.ids), id, left.first)
				break
			}
		}
	}
}
