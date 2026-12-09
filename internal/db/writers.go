package db

// One writer at a time. SQLite lets a single transaction write: a second one
// that asks for the write lock while another holds it waits by sleeping and
// asking again, and each of those sleeps lasts a tick of the system clock
// (some 16 ms on Windows) however short the wait needed was. The requests of
// a client and the server's background work write through different
// connections, so a request that came right behind another's transaction
// paid one or more ticks.
//
// The transactions of this process take turns before they ask SQLite: the
// next one starts the moment the one before ends. A writer outside the
// process still goes through SQLite's own wait, and so does a turn that
// doesn't come within turnWait (a transaction started inside another's, which
// SQLite refuses on its own): nothing here can wait forever.

import "time"

// turnWait is how long a writer waits for its turn before going on without
// it: SQLite's own wait for the lock (busy_timeout in Open).
var turnWait = 5 * time.Second

// writeTurn is held by the writer whose turn it is.
type writeTurn chan struct{}

func newWriteTurn() writeTurn { return make(writeTurn, 1) }

// take waits for the turn and returns what gives it back.
func (turn writeTurn) take() func() {
	select {
	case turn <- struct{}{}:
		return func() { <-turn }
	default:
	}
	timer := time.NewTimer(turnWait)
	defer timer.Stop()
	select {
	case turn <- struct{}{}:
		return func() { <-turn }
	case <-timer.C:
		return func() {}
	}
}
