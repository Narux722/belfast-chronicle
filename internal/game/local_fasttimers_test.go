//go:build !core

package game

import "testing"

// TestLocal_FastTimers_FactorOne: factor 1 is the official wait, with no cap
// of its own (the default cap only applies with neither seconds nor factor),
// and a factor over 1 is ignored: a wait is never made longer.
func TestLocal_FastTimers_FactorOne(t *testing.T) {
	if err := withConfig(t, "fast_timers.json", text(`{"enabled": true, "factor": 1}`), loadFastTimers); err != nil {
		t.Fatal(err)
	}
	for _, system := range []string{timerBuild, timerCommission, timerResearch} {
		if got := fastTime64(system, 3600); got != 3600 {
			t.Errorf("%s: 3600 s -> %d, expected the official 3600", system, got)
		}
	}
	if err := withConfig(t, "fast_timers.json", text(`{"enabled": true, "factor": 0.5}`), loadFastTimers); err != nil {
		t.Fatal(err)
	}
	if got := fastTime64(timerBuild, 3600); got != 1800 {
		t.Errorf("factor 0.5: 3600 s -> %d, expected 1800", got)
	}
	if err := withConfig(t, "fast_timers.json", text(`{"enabled": true, "factor": 2, "seconds": 600}`), loadFastTimers); err != nil {
		t.Fatal(err)
	}
	if got := fastTime64(timerBuild, 3600); got != 600 {
		t.Errorf("factor 2 (ignored) with a 600 s cap: 3600 s -> %d, expected 600", got)
	}
}
