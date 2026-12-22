//go:build !core

package game

// The Specialized Core cap the game receives (layer, local_corecap.go).

import (
	"slices"
	"testing"
	"time"
)

// TestLocal_CoreCap_GameWithoutCap: with specialized_cores.json on, the game
// receives through the tables an urpt_chapter_max cap it does not reach (on
// retiring ships, CalcDestoryRes cut to 5000 what the server gave whole);
// off, the game keeps its own.
func TestLocal_CoreCap_GameWithoutCap(t *testing.T) {
	for _, tc := range []struct {
		name     string
		config   string
		limitCap bool
	}{
		{"on", `{"enabled": true}`, true},
		{"off", `{"enabled": false}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !inProcessApart(t, map[string]*string{"specialized_cores.json": text(tc.config)}) {
				return
			}
			row, ok := ClientDerived(time.Now())["gameset"]["urpt_chapter_max"]
			if !tc.limitCap {
				if ok {
					t.Fatalf("off, the game receives %v", row)
				}
				return
			}
			got, _ := row["description"].([]uint32)
			if !slices.Equal(got, []uint32{specializedCoreCap[0], specializedCoreClientCap}) {
				t.Fatalf("urpt_chapter_max %v, expected [%d %d]", row, specializedCoreCap[0], specializedCoreClientCap)
			}
		})
	}
}

// TestLocal_CoreCap_WithoutCap: off (specialized_cores.json), the engine's
// monthly cap; on, no cap, and limit_list has what the month gave, which is
// what the game counted; off again, the cap counts it.
func TestLocal_CoreCap_WithoutCap(t *testing.T) {
	if err := withConfig(t, specializedCoresFile, text(`{"enabled": false}`), loadSpecializedCores); err != nil {
		t.Fatal(err)
	}
	capOfCores(t, func(give func(uint32) uint32, limit func(time.Time) uint32) {
		if err := withConfig(t, specializedCoresFile, text(`{"enabled": true}`), loadSpecializedCores); err != nil {
			t.Fatal(err)
		}
		if got := give(7000); got != 7000 {
			t.Errorf("layer on: %d of 7000 were given", got)
		}
		if got := limit(time.Now()); got != 12000 {
			t.Errorf("layer on: limit_list %d, the game counted 12000", got)
		}
		if err := withConfig(t, specializedCoresFile, text(`{"enabled": false}`), loadSpecializedCores); err != nil {
			t.Fatal(err)
		}
		if got := give(10); got != 0 {
			t.Errorf("off again, past the month's cap: %d were given", got)
		}
	})
}
