//go:build !core

package gateway

import "testing"

// TestLocal_TablesGate_NotReady: with the local CDN running, a login waits
// for the server tables file: refused while it is not set up or not made,
// let through once it is.
func TestLocal_TablesGate_NotReady(t *testing.T) {
	for _, tc := range []struct {
		name         string
		serverTables string
		made         bool
		refused      bool
	}{
		{"not set up", "", false, true},
		{"set up, not made", "servidor/tablas", false, true},
		{"made", "servidor/tablas", true, false},
	} {
		if got := tablesNotReady(tc.serverTables, tc.made) != ""; got != tc.refused {
			t.Errorf("%s: refused %v, want %v", tc.name, got, tc.refused)
		}
	}
}

// TestLocal_TablesGate_CDNOff: with the local CDN off the game is the
// official one and every login goes on.
func TestLocal_TablesGate_CDNOff(t *testing.T) {
	if cdn.running.Load() {
		t.Skip("the local CDN runs in this process")
	}
	if r := tablesLoginRefusal(); r != 0 {
		t.Fatalf("with the CDN off a login was refused with %d", r)
	}
}
