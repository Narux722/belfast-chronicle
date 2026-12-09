//go:build !core

package game

// Almost instant timers (fasttimers.go and the blocks that send the state
// again or answer 0 to the old timer in fleettech.go, blueprintresearch.go,
// commissions_run.go, technology.go, guildevents.go and shopping.go).

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

func TestCharacterization_FastTimes_BySystem(t *testing.T) {
	t.Run("real_config", func(t *testing.T) {
		// seconds 5 for every system
		for _, sys := range fastSystems {
			if !fastOn(sys) {
				t.Errorf("%s off", sys)
				continue
			}
			for _, c := range [][2]int64{{3600, 5}, {6, 5}, {5, 5}, {3, 3}, {1, 1}, {0, 0}} {
				if got := fastTime64(sys, c[0]); got != c[1] {
					t.Errorf("%s: %d s -> %d, expected %d", sys, c[0], got, c[1])
				}
			}
			if got := fastDuration(sys, time.Hour+300*time.Millisecond); got != 5*time.Second {
				t.Errorf("%s: 1 h -> %v", sys, got)
			}
			if got := fastTime(sys, 7200); got != 5 {
				t.Errorf("%s: fastTime 7200 -> %d", sys, got)
			}
		}
	})
	t.Run("by_system", func(t *testing.T) {
		config := `{"enabled": true, "seconds": 5, "systems": {
			"build": {"enabled": false},
			"lesson": {"seconds": 60},
			"research": {"seconds": 0, "factor": 0.5},
			"commission": {"factor": 0.1}}}`
		if err := withConfig(t, "fast_timers.json", text(config), loadFastTimers); err != nil {
			t.Fatal(err)
		}
		cases := map[string]int64{
			timerBuild:      3600, // off: the same
			timerLesson:     60,   // su tope
			timerResearch:   1800, // its factor, without a cap
			timerCommission: 5,    // factor 0.1 (360) and the general cap
			timerFleetTech:  5,    // the general one
		}
		for sys, want := range cases {
			if got := fastTime64(sys, 3600); got != want {
				t.Errorf("%s: 3600 s -> %d, expected %d", sys, got, want)
			}
		}
		if fastOn(timerBuild) || !fastOn(timerLesson) {
			t.Error("wrongly on")
		}
	})
	t.Run("factor_rounds_up_and_minimum_1", func(t *testing.T) {
		if err := withConfig(t, "fast_timers.json", text(`{"enabled": true, "factor": 0.1}`), loadFastTimers); err != nil {
			t.Fatal(err)
		}
		for _, c := range [][2]int64{{3600, 360}, {15, 2}, {2, 1}, {1, 1}} {
			if got := fastTime64(timerBuild, c[0]); got != c[1] {
				t.Errorf("%d s -> %d, expected %d", c[0], got, c[1])
			}
		}
	})
	t.Run("off", func(t *testing.T) {
		if err := withConfig(t, "fast_timers.json", text(`{"enabled": false, "seconds": 5}`), loadFastTimers); err != nil {
			t.Fatal(err)
		}
		for _, sys := range fastSystems {
			if fastOn(sys) || fastTime64(sys, 3600) != 3600 || fastDuration(sys, time.Hour) != time.Hour {
				t.Errorf("%s shortened with the feature off", sys)
			}
		}
	})
}

// Fleet Technology's old timer (CS_64003 of a research the server already
// finished): with fast timers it answers 0 and sends the state again
// (SC_64000) afterwards; without them, the usual refusal.
func TestCharacterization_FastTimes_EndFleetTechnique(t *testing.T) {
	finish := func(t *testing.T) (uint32, []int) {
		t.Helper()
		game := newGame(t)
		c := newTestCommander(t, game.DB, dayShop)
		client := fakeClient(c.ID)
		if err := game.handleFinishFleetTech(client, &protobuf.CS_64003{TechGroupId: proto.Uint32(1)}); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_64004](t, client, 64004).GetResult(), idsSent(t, client)
	}
	t.Run("on", func(t *testing.T) {
		r, ids := finish(t)
		if r != 0 || len(ids) != 2 || ids[0] != 64004 || ids[1] != 64000 {
			t.Fatalf("result %d, sent %v; expected 0 and SC_64004, SC_64000", r, ids)
		}
	})
	t.Run("off", func(t *testing.T) {
		if err := withConfig(t, "fast_timers.json", text(`{"enabled": true, "seconds": 5, "systems": {"fleet_tech": {"enabled": false}}}`), loadFastTimers); err != nil {
			t.Fatal(err)
		}
		r, ids := finish(t)
		if r == 0 || len(ids) != 1 {
			t.Fatalf("result %d, sent %v; expected the refusal alone", r, ids)
		}
	})
}

// On login, the running constructions are shortened (shorten_running);
// without shorten_running or with the feature off, they stay as they were.
func TestCharacterization_FastTimes_OnEnter(t *testing.T) {
	const template = 101171
	tc := func(t *testing.T, shortens bool) {
		t.Helper()
		game := newGame(t)
		c := newTestCommander(t, game.DB, dayShop)
		ctx := context.Background()
		now := time.Now().Unix()
		// a construction started 10 s ago that lasts an hour
		b, err := game.DB.CreateBuild(ctx, db.CreateBuildParams{CommanderID: c.ID, PoolID: 2, TemplateID: template, Duration: 3600, FinishTime: now - 10 + 3600})
		if err != nil {
			t.Fatal(err)
		}
		if err := game.shortenRunningTimers(ctx, c.ID); err != nil {
			t.Fatal(err)
		}
		builds, err := game.DB.ListBuilds(ctx, c.ID)
		if err != nil || len(builds) != 1 {
			t.Fatalf("%v %v", builds, err)
		}
		got := builds[0]
		if !shortens {
			if got.Duration != 3600 || got.FinishTime != b.FinishTime {
				t.Fatalf("it changed: %+v", got)
			}
			return
		}
		want := fastTime(timerBuild, buildTimes[template])
		if buildTimes[template] == 0 {
			want = fastTime(timerBuild, 3600)
		}
		if got.Duration != want || got.FinishTime != buildStartTime(b)+int64(want) {
			t.Fatalf("duration %d end %d; expected %d and %d", got.Duration, got.FinishTime, want, buildStartTime(b)+int64(want))
		}
	}
	t.Run("on", func(t *testing.T) {
		if !fastTimers.shortenRunning {
			t.Fatal("shorten_running off in the real configuration")
		}
		tc(t, true)
	})
	t.Run("without_shorten_running", func(t *testing.T) {
		if err := withConfig(t, "fast_timers.json", text(`{"enabled": true, "seconds": 5, "shorten_running": false}`), loadFastTimers); err != nil {
			t.Fatal(err)
		}
		tc(t, false)
	})
	t.Run("off", func(t *testing.T) {
		if err := withConfig(t, "fast_timers.json", text(`{"enabled": false}`), loadFastTimers); err != nil {
			t.Fatal(err)
		}
		tc(t, false)
	})
}
