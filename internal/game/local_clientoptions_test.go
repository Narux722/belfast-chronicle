//go:build !core

package game

import (
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestLocal_ClientOptions_Rows: the speeds and the sorties cap of
// client_options.json reach the game as rows of the tables file; off,
// nothing goes and the game does the official.
func TestLocal_ClientOptions_Rows(t *testing.T) {
	rows := func() map[string]any {
		out := map[string]any{}
		clientOptionsRows(func(table, key, field string, value any) { out[table+"."+key+"."+field] = value })
		return out
	}
	saved := clientOptions
	t.Cleanup(func() { clientOptions = saved })

	clientOptions.on, clientOptions.battleSpeeds, clientOptions.multipleSorties = false, nil, 0
	if got := rows(); len(got) != 0 {
		t.Fatalf("off: %v", got)
	}

	clientOptions.on, clientOptions.battleSpeeds, clientOptions.multipleSorties = true, []uint32{1, 2, 4, 6, 8}, 99
	got := rows()
	if speeds, _ := got["mod_constants.MOD_BATTLE_SPEEDS.value"].([]uint32); !slices.Equal(speeds, []uint32{1, 2, 4, 6, 8}) {
		t.Errorf("speeds: %v", got["mod_constants.MOD_BATTLE_SPEEDS.value"])
	}
	for _, key := range multipleSortiesKeys {
		if got["gameset."+key+".key_value"] != uint32(99) {
			t.Errorf("%s: %v", key, got["gameset."+key+".key_value"])
		}
	}
}

// TestLocal_ClientOptions_ClearingMode: with clearing_mode_anytime the game
// is told and the server takes a Clearing Mode sortie on a stage never won;
// off, it runs as a normal one.
func TestLocal_ClientOptions_ClearingMode(t *testing.T) {
	saved := clientOptions
	t.Cleanup(func() { clientOptions = saved })
	store := newBase(t)
	commander := newTestCommander(t, store, time.Now())
	loop := func() bool {
		on, err := sortieLoopMode(t.Context(), store.Queries, commander.ID, &protobuf.CS_13101{Id: proto.Uint32(101), LoopFlag: proto.Uint32(1)})
		if err != nil {
			t.Fatal(err)
		}
		return on
	}
	told := func() any {
		var value any
		clientOptionsRows(func(table, key, field string, v any) {
			if table == clientConstantsTable && key == "MOD_CLEARING_MODE_ANYTIME" {
				value = v
			}
		})
		return value
	}
	for _, c := range []struct {
		on, anytime bool
	}{{false, true}, {true, false}, {true, true}} {
		clientOptions.on, clientOptions.clearingAnytime = c.on, c.anytime
		want := c.on && c.anytime
		if loop() != want || (told() == true) != want {
			t.Errorf("on %t, anytime %t: sortie in Clearing Mode %t, the game told %v", c.on, c.anytime, loop(), told())
		}
	}
}

// TestLocal_DailyRaids_ClientRows: the attempts and the days of the Daily
// Raids reach the game from daily_raids.json, so the game shows the real
// count and the counter goes out unchanged.
func TestLocal_DailyRaids_ClientRows(t *testing.T) {
	saved := dailyRaidsPlus
	t.Cleanup(func() { dailyRaidsPlus = saved })
	dailyRaidsPlus = dailyRaidsPlusConfig{Enabled: true, AttemptsPerDay: 5, AllDaysOpen: true}
	out := map[string]any{}
	clientSyncRaidsAndMeta(func(table, key, field string, value any) {
		if table == "expedition_daily_template" {
			out[key+"."+field] = value
		}
	}, date(2026, 12, 11, 12, 0))
	if out["201.limit_time"] != uint32(5) {
		t.Errorf("Escort's attempts: %v", out["201.limit_time"])
	}
	if days, _ := out["201.weekday"].([]uint32); len(days) != 7 {
		t.Errorf("Escort's days: %v", out["201.weekday"])
	}
	level := dailyLevels[201]
	if level == nil {
		t.Fatal("no Escort Mission in the tables")
	}
	for used := uint32(0); used <= 5; used++ {
		if got := dailyRaidClientReportedUsed(level, used); got != used {
			t.Errorf("used %d reported as %d", used, got)
		}
	}
}
