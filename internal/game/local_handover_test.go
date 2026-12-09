//go:build !core

package game

// The Operational Handover's count on finishing (local_handover.go).

import "testing"

// TestLocal_Handover_LowerCount: with chapter_handover.json on, of the
// sorties with a permit the server counted as finished at most the num the
// game counts are paid; those without a permit do not count; off, all.
func TestLocal_Handover_LowerCount(t *testing.T) {
	t.Run("on", func(t *testing.T) {
		paid := uint32(0)
		var passes []bool
		for range 4 {
			passes = append(passes, localHandoverPastClient(true, &paid, 2))
		}
		if passes[0] || passes[1] || !passes[2] || !passes[3] {
			t.Errorf("with num 2: %v (the first two are paid, the others not)", passes)
		}
		if localHandoverPastClient(false, &paid, 0) {
			t.Error("a sortie without a permit was left out of the count")
		}
	})
	t.Run("off", func(t *testing.T) {
		if !inProcessApart(t, map[string]*string{"chapter_handover.json": text(`{"enabled": false}`)}) {
			return
		}
		paid := uint32(0)
		for range 3 {
			if localHandoverPastClient(true, &paid, 0) {
				t.Fatal("with the option off a sortie was deducted")
			}
		}
	})
}
