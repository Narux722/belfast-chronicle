package e2e

import (
	"testing"
	"time"
)

// TestEventLoginDump logs in as commander 1 on the copy and dumps the whole
// login burst (SC_11200, SC_20201, SC_20001...) for analysis.
func TestEventLoginDump(t *testing.T) {
	env := evSetup(t)
	c, burst, err := LoginCommander(env.addr, env.db, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	burst = append(burst, c.Drain(time.Second)...)
	t.Logf("burst %d: %v", len(burst), Names(burst))
	evDump(t, env, "login_c1.json", burst)
}
