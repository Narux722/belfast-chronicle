//go:build !core

package game

// The Daily Raids count the game sees (dailylevels.go and
// local_dailyraids.go): SC_13201.count_list, the real count whatever
// client_limit says (the game reads the attempts from the server's tables),
// and with the feature off.

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"testing"

	"github.com/ggmolly/belfast/internal/db"
)

// withFields is the real JSON of server\<name> with these fields changed.
func withFields(t *testing.T, name string, changes map[string]any) *string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(realData, "EN", "server", name))
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		t.Fatal(err)
	}
	for k, v := range changes {
		m[k] = v
	}
	out, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return text(string(out))
}

// raidDaily is a daily Daily Raid with a limit (the lowest id).
func dailyRaid(t *testing.T) *dailyLevel {
	t.Helper()
	var ids []uint32
	for id, level := range dailyLevels {
		if level.limit > 0 && level.limitType == dailyResetDay {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		t.Fatal("no daily Daily Raid with a limit")
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return dailyLevels[ids[0]]
}

func TestCharacterization_DailyRaids_Count(t *testing.T) {
	level := dailyRaid(t)
	now := dayShop
	state := func(t *testing.T, used uint32) map[uint32]uint32 {
		t.Helper()
		game := newGame(t)
		c := newTestCommander(t, game.DB, now)
		if used > 0 {
			if err := game.DB.SaveDailyLevelCount(context.Background(), db.SaveDailyLevelCountParams{CommanderID: c.ID, DailyID: level.id, Count: used, Period: level.periodStart(now)}); err != nil {
				t.Fatal(err)
			}
		}
		msg, err := dailyLevelState(context.Background(), game.DB.Queries, c.ID, now)
		if err != nil {
			t.Fatal(err)
		}
		m := map[uint32]uint32{}
		for _, e := range msg.GetCountList() {
			m[e.GetId()] = e.GetCount()
		}
		return m
	}
	t.Logf("raid %d: the table's limit %d", level.id, level.limit)
	t.Run("client_limit_10", func(t *testing.T) {
		if err := withConfig(t, dailyRaidsPlusFile, withFields(t, dailyRaidsPlusFile, map[string]any{"enabled": true, "attempts_per_day": 10, "client_limit": 10}), loadDailyRaidsPlus); err != nil {
			t.Fatal(err)
		}
		if dailyRaidLimit(level) != 10 || dailyRaidClientLimit(level) != 10 {
			t.Fatalf("limits %d / %d", dailyRaidLimit(level), dailyRaidClientLimit(level))
		}
		for _, used := range []uint32{0, 3, 7, 10} {
			if got := state(t, used)[level.id]; got != used {
				t.Errorf("used %d: the game sees %d, the real one was expected", used, got)
			}
		}
	})
	// client_limit is ignored: the game gets the attempts from the server's
	// tables, so with any value it sees the real count (it used to translate
	// the count for a game showing its own 3, a value the game did not show)
	t.Run("client_limit_0", func(t *testing.T) {
		if err := withConfig(t, dailyRaidsPlusFile, withFields(t, dailyRaidsPlusFile, map[string]any{"enabled": true, "attempts_per_day": 10, "client_limit": 0}), loadDailyRaidsPlus); err != nil {
			t.Fatal(err)
		}
		if dailyRaidClientLimit(level) != 10 {
			t.Fatalf("limit the game sees %d, the server's is 10", dailyRaidClientLimit(level))
		}
		for used := uint32(0); used <= 10; used++ {
			if got := state(t, used)[level.id]; got != used {
				t.Errorf("used %d: the game sees %d, the real one was expected", used, got)
			}
		}
	})
	t.Run("all_raids_listed", func(t *testing.T) {
		m := state(t, 0)
		for id, l := range dailyLevels {
			if _, ok := m[id]; ok != (l.limit > 0) {
				t.Errorf("raid %d (limit %d) listed %v", id, l.limit, ok)
			}
		}
	})
	t.Run("off", func(t *testing.T) {
		if err := withConfig(t, dailyRaidsPlusFile, withEnabled(t, dailyRaidsPlusFile, false), loadDailyRaidsPlus); err != nil {
			t.Fatal(err)
		}
		if dailyRaidLimit(level) != level.limit {
			t.Fatalf("limit %d, the table says %d", dailyRaidLimit(level), level.limit)
		}
		if m := state(t, 0); len(m) != 0 {
			t.Fatalf("without attempts the engine lists nothing, it listed %v", m)
		}
		if m := state(t, 2); len(m) != 1 || m[level.id] != 2 {
			t.Fatalf("with 2 used: %v", m)
		}
	})
}

// With all_daily_reset the weekly ones count per day; with all_days_open all
// open every day.
func TestCharacterization_DailyRaids_PeriodAndDays(t *testing.T) {
	// always the same ones (the lowest ids): dailyLevels is a map; the closed
	// one, one that opens some days of the week
	var ids []uint32
	for id := range dailyLevels {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	var weekly, closed *dailyLevel
	for _, id := range ids {
		l := dailyLevels[id]
		if l.limit > 0 && l.limitType == dailyResetWeek && weekly == nil {
			weekly = l
		}
		if l.limit > 0 && len(l.weekdays) > 0 && len(l.weekdays) < 7 && closed == nil {
			closed = l
		}
	}
	monday := date(2026, 11, 30, 12, 0)
	t.Run("on", func(t *testing.T) {
		if err := withConfig(t, dailyRaidsPlusFile, withFields(t, dailyRaidsPlusFile, map[string]any{"enabled": true, "all_daily_reset": true, "all_days_open": true}), loadDailyRaidsPlus); err != nil {
			t.Fatal(err)
		}
		if weekly != nil && weekly.periodStart(monday.AddDate(0, 0, 2)) != startOfDay(monday.AddDate(0, 0, 2)).Unix() {
			t.Error("weekly: the period is not the day")
		}
		if closed != nil {
			for d := 0; d < 7; d++ {
				if !closed.open(monday.AddDate(0, 0, d)) {
					t.Errorf("raid %d closed on day %d", closed.id, d)
				}
			}
		}
	})
	t.Run("off", func(t *testing.T) {
		if err := withConfig(t, dailyRaidsPlusFile, withEnabled(t, dailyRaidsPlusFile, false), loadDailyRaidsPlus); err != nil {
			t.Fatal(err)
		}
		if weekly != nil && weekly.periodStart(monday.AddDate(0, 0, 2)) != periodStart(monday.AddDate(0, 0, 2), week).Unix() {
			t.Error("weekly: the period is not the week")
		}
		if closed != nil {
			// its weekdays, inside its date window if it has one
			for d := 0; d < 7; d++ {
				day := monday.AddDate(0, 0, d)
				want := slices.Contains(closed.weekdays, serverWeekday(day)) && (closed.period == nil || closed.period.Open(day))
				if got := closed.open(day); got != want {
					t.Errorf("raid %d on %v: open %v, expected %v (days %v)", closed.id, day.Weekday(), got, want, closed.weekdays)
				}
			}
		}
	})
	if weekly == nil || closed == nil {
		t.Logf("no weekly raid (%v) or with days (%v) in the table", weekly != nil, closed != nil)
	}
}
