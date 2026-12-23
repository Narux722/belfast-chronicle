package gateway

import (
	"maps"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/consts"
	"github.com/ggmolly/belfast/internal/logger"
)

// An account plays from one place at a time, as on the official server: the
// game has a message for the device left behind (login_loginMediator_kickOtherLogin,
// SC_10999 with reason 1). Two sessions of one commander would each go on
// from what they read at login and overwrite the other's changes.

// sessions is the connection each account last logged into the game server
// with. A commander belongs to one account, whichever way it is logged into
// (the SDK's guest or an inner login), so this covers the commander as well.
type sessions struct {
	mu        sync.Mutex
	byAccount map[uint32]*connection.Client
	// left is the last request of the accounts whose connection closed, for
	// the game that comes back and sends it again (connection/left.go).
	left map[uint32]*connection.Left
}

// takeOverTimeout is how long a login waits for the session it replaces to
// finish the request it is on. The game takes no answer to its login after 6
// seconds, and then asks for nothing more [client: support/network/
// sendwindow.lua]; a request still running is waited for later, when the game
// sends it again (connection/left.go).
const takeOverTimeout = 3 * time.Second

// takeOver makes client the only session of account. The one it replaces is
// told it was logged in on another device, which takes the game back to its
// title screen without coming back on its own, and is closed before the login
// goes on: no request of its runs after. A game that reconnects takes over
// from its own dead connection the same way.
func (gateway *Gateway) takeOver(client *connection.Client, account uint32) {
	open := &gateway.sessions
	open.mu.Lock()
	previous := open.byAccount[account]
	if previous == client {
		open.mu.Unlock()
		return
	}
	if open.byAccount == nil {
		open.byAccount = make(map[uint32]*connection.Client)
	}
	open.byAccount[account] = client
	left := open.left[account]
	delete(open.left, account)
	open.mu.Unlock()
	client.OnClose(func() {
		open.mu.Lock()
		defer open.mu.Unlock()
		if open.byAccount[account] == client {
			delete(open.byAccount, account)
			if open.left == nil {
				open.left = make(map[uint32]*connection.Left)
			}
			maps.DeleteFunc(open.left, func(_ uint32, left *connection.Left) bool { return left.Expired() })
			open.left[account] = client.Left()
		}
	})
	if previous == nil {
		client.Carry(left)
		return
	}

	closed := make(chan struct{})
	previous.OnClose(func() { close(closed) })
	log := logger.WithFields("Gateway", logger.FieldValue("account", account), logger.FieldValue("from", client.IP), logger.FieldValue("replaced", previous.IP))
	if err := previous.Kick(consts.DR_LOGGED_IN_ON_ANOTHER_DEVICE); err != nil {
		previous.Close()
	}
	select {
	case <-closed:
		log.Info("logged in again: the previous session was closed")
	case <-time.After(takeOverTimeout):
		previous.Close()
		log.Warn("logged in again: the previous session did not finish its request in time and was cut")
	}
	client.Carry(previous.Left())
}
