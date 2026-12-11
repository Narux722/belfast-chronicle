package entrypoint

// A warning when the server or its back-office listens beyond this machine:
// on an address other machines reach, anyone who reaches it can use it (the
// back-office may even run without a password). The server still starts;
// the address is the operator's choice.

import (
	"net"
	"strings"

	"github.com/ggmolly/belfast/internal/logger"
)

// isLoopback tells whether a listen address (host:port) is this machine's
// loopback only: localhost or an IP of 127.0.0.0/8 or ::1. An empty host
// (":80") listens on every address, so it is not.
func isLoopback(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// warnBeyondLoopback logs a warning, under scope, when what (the game
// server, the back-office) listens on an address other machines may reach.
func warnBeyondLoopback(scope, what, addr string) {
	if isLoopback(addr) {
		return
	}
	logger.LogEvent(scope, "Listen", what+" listens on "+addr+", not only on this machine's loopback: other machines may reach it", logger.LOG_LEVEL_WARN)
}
