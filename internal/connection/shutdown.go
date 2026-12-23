package connection

import (
	"net"
	"sync"
	"sync/atomic"
	"time"
)

// An orderly stop: the server takes no new connection, lets the requests
// being handled finish, and then tells every client and closes it.

// lastWrite is what a game has to read what is on its way to it, and the
// notice, once everyone is disconnected.
const lastWrite = time.Second

// shutdownState is what Server keeps for it.
type shutdownState struct {
	stopping   atomic.Bool
	listenerMu sync.Mutex
	listener   net.Listener
	handling   atomic.Int64 // the requests being handled right now
}

// listening records the listener Run accepts on, for Shutdown to close.
func (server *Server) listening(listener net.Listener) {
	server.listenerMu.Lock()
	server.listener = listener
	server.listenerMu.Unlock()
}

// Addr is the address the server listens on, nil before Run does.
func (server *Server) Addr() net.Addr {
	server.listenerMu.Lock()
	defer server.listenerMu.Unlock()
	if server.listener == nil {
		return nil
	}
	return server.listener.Addr()
}

// idle waits until no request is being handled, or until deadline.
func (server *Server) idle(deadline time.Time) bool {
	for server.handling.Load() > 0 {
		if !time.Now().Before(deadline) {
			return false
		}
		time.Sleep(5 * time.Millisecond)
	}
	return true
}

// Shutdown stops the server in order. It closes the listener (Run returns
// nil), waits for the requests being handled, sends SC_10999 with reason to
// every client and closes it, and waits again for a request that began
// meanwhile: a closed client starts no other. All of it takes wait at most,
// and lastWrite more if a game stopped reading; unfinished tells that a request was still being handled by then.
func (server *Server) Shutdown(reason uint8, wait time.Duration) (unfinished bool) {
	deadline := time.Now().Add(wait)
	server.stopping.Store(true)
	server.listenerMu.Lock()
	if server.listener != nil {
		server.listener.Close()
	}
	server.listenerMu.Unlock()
	server.idle(deadline)
	server.DisconnectAll(reason)
	return !server.idle(deadline)
}
