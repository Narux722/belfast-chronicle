//go:build !core

package gateway

import (
	"sync/atomic"

	"github.com/ggmolly/belfast/internal/logger"
)

// The game logs in only when this server can give it its tables file: the
// rows of the game's own tables that the server changes. Without that file
// a modified game keeps its own tables while the server works with others,
// and it would show what the server does not give. With the local CDN on,
// a login is refused while the file is not set up or could not be made; the
// game shows that the server is not ready.

// loginGateNotReady is the refusal the game shows as the server not being
// ready (client 9.3.397: controller/command/login/userlogincommand.lua,
// login_gate_not_ready).
const loginGateNotReady = 13

// tablesGateTold keeps the server's reason from repeating on every login.
var tablesGateTold atomic.Bool

func init() { loginRefusalExt = tablesLoginRefusal }

// tablesLoginRefusal is 13 while the local CDN is on and its tables file is
// not set up or not made, and 0 otherwise. With the CDN off the game is not
// modified at all, and the start-up log already says what that means.
func tablesLoginRefusal() uint32 {
	if !cdn.running.Load() {
		return 0
	}
	cfg, _, _, _, _ := cdn.snapshot()
	cdn.mu.Lock()
	made := cdn.tables != nil
	cdn.mu.Unlock()
	reason := tablesNotReady(cfg.ServerTables, made)
	if reason == "" {
		tablesGateTold.Store(false)
		return 0
	}
	if !tablesGateTold.Swap(true) {
		logger.LogEvent("Gateway", "Login", reason+": logins are refused (the game shows the server as not ready) until it is", logger.LOG_LEVEL_ERROR)
	}
	return loginGateNotReady
}

// tablesNotReady says why the running local CDN can't give the game its
// tables file, or "" when it can.
func tablesNotReady(serverTables string, made bool) string {
	switch {
	case serverTables == "":
		return "the local CDN has no server_tables"
	case !made:
		return "the server tables file could not be made (see the LocalCDN lines)"
	}
	return ""
}
