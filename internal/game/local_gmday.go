//go:build !core

package game

// "$ day" in the world chat (local, 2026-12-04: to test every
// event without waiting for the day, without anything handed out or lost on
// its own): starts the next server day now. server/gm_day.json
//
//	{"enabled": true}
//
// Everything daily on both sides counts days on the server clock: the server
// from gamedata.Zone(), the client from the monday_0oclock_timestamp sent at
// login (TimeMgr._sAnchorTime: floor((t - anchor) / 86400)). "$ day" moves
// that clock forward to the next day, in whole days, so the day keeps starting
// at the zone's midnight (22:00 in Uruguay for UTC-1; the user, 2026-12-07:
// the day should change at 10 pm; before, the clock moved by what was left of
// the day and the day's start moved with it): daily missions, Daily Raids,
// minigame plays, login days, the day's PT bonus and the rest start over, as
// at midnight. It is kept in server_clock.json
// (day_shift_seconds, read at start: entrypoint/local_clock.go), and the
// players are logged out a moment later, to log in again on the new day (the
// client only reads the anchor at login).
//
// A clock moved whole days changes the date, but the day still starts at the
// same moment: everything saved with the start of its day, or with the time
// it happened at, would still be today's (the login prizes claimed, the raids
// done, the donations). So what the server keeps goes back by as much as the
// clock goes forward (db/local_moments.go), and to both sides a day has gone
// by: what happened "on the 14th" is still dated the 14th, and today is the
// 15th. What was under way is a day further on too, as it would be (a
// commission that had hours left is done). Both changes are one: if either
// fails, neither happens.
//
// Shifting the clock moves what the tables date (windows) as the client reads
// them; the server parsed its windows at start and follows at its next
// start. With event_unlock.json the rotation's windows already start long
// before and end a year after, so a few days apart don't show.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"strconv"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
	"github.com/ggmolly/belfast/internal/region"
)

const (
	gmDayCmd = "day"
	// gmDayCmdAlias is the command's earlier name, still accepted
	gmDayCmdAlias = "dia"
	gmDayFile     = "gm_day.json"
	// the file the shift is kept in (entrypoint/local_clock.go reads it)
	serverClockFileName = "server_clock.json"
)

// gmDayEnabled reads gm_day.json ("enabled"), false when missing or broken.
func gmDayEnabled() bool {
	raw, err := os.ReadFile(gamedata.ServerFilePath(gmDayFile))
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	var file struct {
		Enabled bool `json:"enabled"`
	}
	if err == nil {
		err = json.Unmarshal(raw, &file)
	}
	if err != nil {
		logger.LogEvent("GMDay", "Config", fmt.Sprintf("%s: %v: this feature stays off", gmDayFile, err), logger.LOG_LEVEL_WARN)
		return false
	}
	return file.Enabled
}

// dayShiftTotal is the day_shift_seconds for the next server day at now: the
// day after the current one, in whole days from the base zone. A total that
// is not whole days (left by the old "$ day") goes to the next whole day.
func dayShiftTotal(now time.Time, base int, current int64) int64 {
	date := func(shift int64) time.Time {
		y, m, d := now.In(region.ShiftedZone("", base, shift)).Date()
		return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	}
	days := int64(date(current).Sub(date(0)) / (24 * time.Hour))
	return (days + 1) * 86400
}

var dayShiftPattern = regexp.MustCompile(`"day_shift_seconds"\s*:\s*-?\d+`)
var utcOffsetLine = regexp.MustCompile(`("utc_offset_minutes"\s*:\s*-?\d+\s*,)`)

// withDayShift is server_clock.json with day_shift_seconds set to total, the
// rest of the file as it was.
func withDayShift(raw []byte, total int64) ([]byte, error) {
	value := fmt.Sprintf(`"day_shift_seconds": %d`, total)
	if dayShiftPattern.Match(raw) {
		return dayShiftPattern.ReplaceAll(raw, []byte(value)), nil
	}
	if !utcOffsetLine.Match(raw) {
		return nil, errors.New("no utc_offset_minutes line to put day_shift_seconds after")
	}
	return utcOffsetLine.ReplaceAll(raw, []byte("$1\n  "+value+",")), nil
}

// currentDayShift is the day_shift_seconds in server_clock.json.
func currentDayShift(raw []byte) int64 {
	if match := dayShiftPattern.Find(raw); match != nil {
		digits := regexp.MustCompile(`-?\d+$`).Find(match)
		value, _ := strconv.ParseInt(string(digits), 10, 64)
		return value
	}
	return 0
}

func (game *Game) gmDayCommand(client *connection.Client, req *protobuf.CS_11100) (bool, error) {
	if req.GetCmd() != gmDayCmd && req.GetCmd() != gmDayCmdAlias {
		return false, nil
	}
	fields := logger.WithFields("GMDay", logger.FieldValue("commander", client.CommanderID))
	refuse := func(why string) (bool, error) {
		fields.Warn("refused: " + why)
		return true, client.Send(&protobuf.SC_11101{Result: result(errRefused), Msg: proto.String(fmt.Sprintf("CMD:%s Result:%s", gmDayCmd, why))})
	}
	if !gmDayEnabled() {
		return refuse("off (gm_day.json)")
	}
	base, ok := region.BaseOffset()
	if !ok {
		return refuse("the server runs the official clock (server_clock.json off)")
	}
	raw, err := os.ReadFile(gamedata.ServerFilePath(serverClockFileName))
	if err != nil {
		return refuse(err.Error())
	}
	now := time.Now()
	current := currentDayShift(raw)
	total := dayShiftTotal(now, base, current)
	shift := time.Duration(total-current) * time.Second
	updated, err := withDayShift(raw, total)
	if err != nil {
		return refuse(err.Error())
	}
	if err := game.moveDay(context.Background(), now, shift, raw, updated); err != nil {
		return refuse(err.Error())
	}
	zone := region.ShiftedZone(region.ClockName(base), base, total)
	region.SetZone(zone)
	day := now.In(zone).Format(time.DateOnly)
	fields.Info(fmt.Sprintf("clock moved %s forward (%s in all): the server day %s has started, and what was saved is %[1]s older; logging everyone out to log in on it", shift, time.Duration(total)*time.Second, day))
	if err := client.Send(&protobuf.SC_11101{Result: result(nil), Msg: proto.String(fmt.Sprintf("CMD:%s Result:ok day %s, log in again", gmDayCmd, day))}); err != nil {
		return true, err
	}
	// the client reads the new clock at login: out a moment later, after the
	// chat reply
	time.AfterFunc(3*time.Second, func() {
		for _, online := range game.Online() {
			if _, err := game.Kick(online.ID); err != nil {
				fields.Warn("logout after the new day: " + err.Error())
			}
		}
	})
	return true, nil
}

// moveDay takes everything the server keeps back by shift and writes the
// clock's file with it moved as much forward, both or neither.
func (game *Game) moveDay(ctx context.Context, now time.Time, shift time.Duration, before, after []byte) error {
	written := false
	err := game.DB.RewindMoments(ctx, now, shift, func() error {
		// replaced, not written over: the file is read while the server runs
		err := writeServerFile(serverClockFileName, after)
		written = err == nil
		return err
	})
	if err != nil && written { // the last step, saving the base, failed
		err = errors.Join(err, writeServerFile(serverClockFileName, before))
	}
	return err
}
