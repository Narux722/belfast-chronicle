package gamedata

import "sync/atomic"

// The tables don't change while the server runs: editing the data, the rules
// or the rotation takes a restart. What is costly to read and read often is
// kept once read, for the data dir it came from. Forget drops it for a caller
// that rewrote the data under a running process (the tests do).

// keptSettings is a settings table as read from a data dir.
type keptSettings struct {
	dir    string
	values map[string]uint32
}

var gamesetKept atomic.Pointer[keptSettings]

// keptGameset is the gameset read before from the current data dir, nil for
// none. It is shared: its callers only read it.
func keptGameset() map[string]uint32 {
	if kept := gamesetKept.Load(); kept != nil && kept.dir == RegionDir() {
		return kept.values
	}
	return nil
}

// keepGameset keeps the gameset just read from the current data dir.
func keepGameset(values map[string]uint32) {
	gamesetKept.Store(&keptSettings{dir: RegionDir(), values: values})
}

// Forget drops what was kept of the tables: the next read comes from the
// files again.
func Forget() {
	gamesetKept.Store(nil)
}
