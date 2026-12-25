//go:build !core

package game

// "$ day" (layer, local_gmday.go) and events unlocked from the first day
// (layer, gamedata/local_eventunlock.go), 2026-12-04.

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
	"github.com/ggmolly/belfast/internal/region"
)

// TestLocal_DayGM_NextDayWithSameHourOfCut: "$ day" moves to the server's
// next day by moving whole days, so the day keeps starting at the zone's
// midnight (01:00 UTC with UTC-1). An old shift that is not whole days
// (321480 s, 3d17:18) moves to the next whole day.
func TestLocal_DayGM_NextDayWithSameHourOfCut(t *testing.T) {
	previous := gamedata.Zone()
	t.Cleanup(func() { region.SetZone(previous) })
	base := -60
	for _, initial := range []int64{0, 64800, 321480, 345600} {
		total := initial
		for _, hour := range []string{"2026-12-07T04:40:00Z", "2026-12-07T00:59:30Z", "2026-12-07T01:00:00Z", "2026-12-08T23:17:42Z"} {
			now, err := time.Parse(time.RFC3339, hour)
			if err != nil {
				t.Fatal(err)
			}
			region.SetZone(region.ShiftedZone(region.ClockName(base), base, total))
			before := now.In(gamedata.Zone()).Format(time.DateOnly)
			newTotal := dayShiftTotal(now, base, total)
			if newTotal%86400 != 0 || newTotal <= total-86400 {
				t.Fatalf("%d, %s: total %d is not whole days or goes backwards", initial, hour, newTotal)
			}
			total = newTotal
			region.SetZone(region.ShiftedZone(region.ClockName(base), base, total))
			day := startOfDay(now)
			if got := now.In(gamedata.Zone()).Format(time.DateOnly); got != mustDate(t, before).AddDate(0, 0, 1).Format(time.DateOnly) {
				t.Errorf("%d, %s: the server's day went from %s to %s, not to the next", initial, hour, before, got)
			}
			if !sameServerDay(day, now) || day.After(now) {
				t.Errorf("%d, %s: now is not in the new day (%s)", initial, hour, day.UTC())
			}
			if h, m, _ := day.UTC().Clock(); h != 1 || m != 0 {
				t.Errorf("%d, %s: the day starts at %02d:%02d UTC, not at 01:00", initial, hour, h, m)
			}
			if got := nextDay(now).Sub(day); got != 24*time.Hour {
				t.Errorf("%d, %s: the next day starts %s later, not 24 h", initial, hour, got)
			}
		}
	}
}

// mustDate reads a server date (YYYY-MM-DD).
func mustDate(t *testing.T, s string) time.Time {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// TestLocal_DayGM_FileOfClock: the shift is saved in server_clock.json after
// utc_offset_minutes, without touching the rest, and accumulates.
func TestLocal_DayGM_FileOfClock(t *testing.T) {
	original := "{\n  \"_comment\": \"x\",\n  \"enabled\": true,\n  \"utc_offset_minutes\": -60,\n  \"display_utc_offset_minutes\": -180\n}\n"
	if got := currentDayShift([]byte(original)); got != 0 {
		t.Fatalf("without a shift it reads %d", got)
	}
	one, err := withDayShift([]byte(original), 64800)
	if err != nil {
		t.Fatal(err)
	}
	if got := currentDayShift(one); got != 64800 {
		t.Fatalf("after the first it reads %d, not 64800", got)
	}
	two, err := withDayShift(one, 64800+86400)
	if err != nil {
		t.Fatal(err)
	}
	if got := currentDayShift(two); got != 151200 {
		t.Fatalf("after the second it reads %d, not 151200", got)
	}
	var fields map[string]any
	if err := json.Unmarshal(two, &fields); err != nil {
		t.Fatalf("the file stopped being JSON: %v\n%s", err, two)
	}
	for _, key := range []string{"_comment", "enabled", "utc_offset_minutes", "display_utc_offset_minutes"} {
		if _, ok := fields[key]; !ok {
			t.Errorf("%s was lost", key)
		}
	}
	if strings.Count(string(two), "day_shift_seconds") != 1 {
		t.Errorf("day_shift_seconds repeated:\n%s", two)
	}
}

// TestLocal_DayGM_WhatWasSavedIsOfTheDayBefore: after "$ day", what the server
// saved today is of the day before, so what counts by day starts over, and so
// does what counts by week and by month when those change. With the clock's
// file unreadable nothing moves.
func TestLocal_DayGM_WhatWasSavedIsOfTheDayBefore(t *testing.T) {
	ctx := context.Background()
	zone, base := gamedata.Zone(), -60
	previousBase, hadBase := region.BaseOffset()
	t.Cleanup(func() {
		region.SetZone(zone)
		if hadBase {
			region.SetBaseOffset(previousBase)
		} else {
			region.ClearBaseOffset()
		}
	})
	region.SetBaseOffset(base)
	region.SetZone(region.ShiftedZone(region.ClockName(base), base, 0))
	on, broken := `{"enabled": true}`, `{"enabled": true}`
	clock := `{"enabled": true, "utc_offset_minutes": -60, "display_utc_offset_minutes": -180}`
	withConfig(t, gmDayFile, &on, nil)

	game := newGame(t)
	now := time.Now()
	cid := newTestCommander(t, game.DB, now.AddDate(0, 0, -10)).ID
	today, thisWeek := startOfDay(now).Unix(), periodStart(now, week).Unix()
	if err := game.DB.SaveDailyLevelCount(ctx, db.SaveDailyLevelCountParams{CommanderID: cid, DailyID: 501, Count: 3, Period: today}); err != nil {
		t.Fatal(err)
	}
	if err := game.DB.SetLocalSetting(ctx, "test", fmt.Appendf(nil, `{"week": %d}`, thisWeek)); err != nil {
		t.Fatal(err)
	}
	period := func() int64 {
		counts, err := game.DB.ListDailyLevelCounts(ctx, cid)
		if err != nil || len(counts) != 1 || counts[0].Count != 3 {
			t.Fatalf("the raid's count is lost: %v (%v)", counts, err)
		}
		return counts[0].Period
	}
	ask := func() uint32 {
		client := fakeClient(cid)
		if handled, err := game.gmDayCommand(client, &protobuf.CS_11100{Cmd: proto.String(gmDayCmd)}); !handled || err != nil {
			t.Fatalf("$ day: handled %v, %v", handled, err)
		}
		return firstOne[*protobuf.SC_11101](t, client, 11101).GetResult()
	}

	withConfig(t, serverClockFileName, &broken, nil)
	if ask() == 0 || period() != today {
		t.Errorf("without a clock to move, the count went from %d to %d", today, period())
	}
	withConfig(t, serverClockFileName, &clock, nil)
	if result := ask(); result != 0 {
		t.Fatalf("$ day answered %d", result)
	}
	if got, start := period(), startOfDay(now); got != start.AddDate(0, 0, -1).Unix() {
		t.Errorf("the count is of %d, not of the day before %d", got, start.Unix())
	}
	var kept struct{ Week int64 }
	raw, err := game.DB.GetLocalSetting(ctx, "test")
	if err == nil {
		err = json.Unmarshal(raw, &kept)
	}
	if err != nil {
		t.Fatal(err)
	}
	// the same week, unless the new day is a Monday
	sameWeek := kept.Week == periodStart(now, week).Unix()
	if monday := now.In(gamedata.Zone()).Weekday() == time.Monday; sameWeek == monday {
		t.Errorf("the week saved is %d and this one %d", kept.Week, periodStart(now, week).Unix())
	}
	file, err := os.ReadFile(gamedata.ServerFilePath(serverClockFileName))
	if err != nil || currentDayShift(file) != 86400 {
		t.Errorf("the clock's file says %s (%v)", file, err)
	}
}

// TestLocal_UnlockedEvents_WindowBack: with event_unlock.json on, the windows
// the active rotation opens start days days before its activation and end
// the same (5273, From Zero to Hero's construction in r11). Off, they start
// on the activation day, and today when it was written by a clock that was
// ahead: the events would not have begun.
func TestLocal_UnlockedEvents_WindowBack(t *testing.T) {
	for _, tc := range []struct {
		name   string
		config string
		days   int
		ahead  int
	}{
		{"on", `{"enabled": true, "days": 60}`, 60, 0},
		{"off", `{"enabled": false, "days": 60}`, 0, 0},
		{"off, chosen by a clock ahead", `{"enabled": false, "days": 60}`, 0, 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path, err := pathServer("event_rotation.json")
			if err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var rotation map[string]any
			if err := json.Unmarshal(raw, &rotation); err != nil {
				t.Fatal(err)
			}
			rotation["active"] = "r11"
			rotation["activated_at"] = time.Now().In(gamedata.Zone()).AddDate(0, 0, tc.ahead).Format(time.DateOnly)
			delete(rotation, "resumed_at")
			fresh, err := json.Marshal(rotation)
			if err != nil {
				t.Fatal(err)
			}
			if !inProcessApart(t, map[string]*string{"event_rotation.json": text(string(fresh)), "event_unlock.json": text(tc.config)}) {
				return
			}
			config, ok := activityConfigs[5273]
			if !ok {
				t.Fatal("activity 5273 is missing")
			}
			activatedOn, err := time.ParseInLocation(time.DateOnly, todayOfTheServer(), gamedata.Zone())
			if err != nil {
				t.Fatal(err)
			}
			if want := activatedOn.AddDate(0, 0, -tc.days); !config.Time.Start.Equal(want) {
				t.Errorf("5273 starts %s, expected %s", config.Time.Start, want)
			}
			if !config.Time.End.After(time.Now().AddDate(0, 0, 300)) {
				t.Errorf("5273 ends %s: the end was not to move", config.Time.End)
			}
			if _, open := openActivity(5273, time.Now()); !open {
				t.Error("5273 is not open")
			}
		})
	}
}
