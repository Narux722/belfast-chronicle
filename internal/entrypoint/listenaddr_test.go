package entrypoint

import "testing"

// TestEngine_Listen_Loopback: the addresses only this machine reaches are
// the loopback's; every address (an empty host), a LAN address and a
// name other than localhost get the warning.
func TestEngine_Listen_Loopback(t *testing.T) {
	for addr, want := range map[string]bool{
		"127.0.0.1:80":   true,
		"127.0.0.2:8081": true,
		"localhost:80":   true,
		"LocalHost:80":   true,
		"[::1]:80":       true,
		"127.0.0.1":      true,
		":80":            false,
		"0.0.0.0:80":     false,
		"[::]:80":        false,
		"192.168.1.5:80": false,
		"10.0.2.2:80":    false,
		"example.com:80": false,
	} {
		if got := isLoopback(addr); got != want {
			t.Errorf("isLoopback(%q) = %v, %v expected", addr, got, want)
		}
	}
}
