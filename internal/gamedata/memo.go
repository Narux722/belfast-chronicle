package gamedata

import (
	"encoding/json"
	"fmt"
	"sync"
	"sync/atomic"
)

// The tables don't change while the server runs: editing the data, the rules
// or the rotation takes a restart. What is read is kept, for the data dir it
// came from: a table as its file, overlay and rules leave it, and the gameset
// settings decoded. Forget drops it all for a caller that rewrote the data
// under a running process (the tests do).
//
// The load at start reads every table, many of them several times, and
// decodes each into what the server uses: once it is over the large ones are
// let go (Trim), or the server would hold the whole data dir in memory for
// nothing. A table read afterwards is one the running server asks for, and
// stays.

// keptLarge is the size from which a table is let go when the load ends.
const keptLarge = 1 << 20

// keptFile is a table as file() gave it the first time.
type keptFile struct {
	once sync.Once
	raw  []byte
	err  error
	read atomic.Bool // raw and err are set
}

// kept is what was read from a data dir.
type kept struct {
	dir   string
	files sync.Map // table name -> *keptFile

	gamesetOnce     sync.Once
	gameset         map[string]uint32
	gamesetErr      error
	descriptions    map[string]json.RawMessage
	descriptionsErr error
}

var keptData atomic.Pointer[kept]

// keptOf is what was read from the current data dir, empty the first time
// and after another dir was in use.
func keptOf() *kept {
	dir := RegionDir()
	for {
		current := keptData.Load()
		if current != nil && current.dir == dir {
			return current
		}
		fresh := &kept{dir: dir}
		if keptData.CompareAndSwap(current, fresh) {
			return fresh
		}
	}
}

// keptTable is a table read once: read gives it the first time. What it
// returns is shared, and its callers only decode it.
func keptTable(name string, read func(string) ([]byte, error)) ([]byte, error) {
	entry, _ := keptOf().files.LoadOrStore(name, &keptFile{})
	table := entry.(*keptFile)
	table.once.Do(func() {
		table.raw, table.err = read(name)
		table.read.Store(true)
	})
	return table.raw, table.err
}

// Trim lets go of the large tables that were kept: for the end of the load,
// which decoded each of them into what the server uses. One read again
// afterwards is kept from then on.
func Trim() {
	data := keptData.Load()
	if data == nil {
		return
	}
	data.files.Range(func(name, entry any) bool {
		if table := entry.(*keptFile); table.read.Load() && len(table.raw) >= keptLarge {
			data.files.Delete(name)
		}
		return true
	})
}

// keptGameset is the gameset settings decoded once: each setting's key_value
// and its description as it is written, each with the error of its own
// decoding. Both maps are shared and read-only.
func keptGameset() *kept {
	data := keptOf()
	data.gamesetOnce.Do(func() {
		raw, err := file("gameset")
		if err != nil {
			data.gamesetErr, data.descriptionsErr = err, err
			return
		}
		var values map[string]struct {
			KeyValue uint32 `json:"key_value"`
		}
		if err := json.Unmarshal(raw, &values); err != nil {
			data.gamesetErr = fmt.Errorf("config table gameset: %w", err)
		} else {
			data.gameset = make(map[string]uint32, len(values))
			for key, row := range values {
				data.gameset[key] = row.KeyValue
			}
		}
		var lists map[string]struct {
			Description json.RawMessage `json:"description"`
		}
		if err := json.Unmarshal(raw, &lists); err != nil {
			data.descriptionsErr = fmt.Errorf("config table gameset: %w", err)
		} else {
			data.descriptions = make(map[string]json.RawMessage, len(lists))
			for key, row := range lists {
				data.descriptions[key] = row.Description
			}
		}
	})
	return data
}

// Forget drops what was kept of the tables: the next read comes from the
// files again.
func Forget() {
	keptData.Store(nil)
}
