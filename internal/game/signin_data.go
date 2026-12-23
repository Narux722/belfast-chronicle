package game

import (
	"encoding/json"
	"fmt"
	"sync" // motor: login_awards.json

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger" // motor: idem
)

// motor: what the client's table doesn't list of a day's login
const loginAwardsFile = "login_awards.json"

// loginAwards are what each day gives of the login events that gave several
// things a day, by activity (server/login_awards.json, from the EN wiki):
// front_drops lists one, and the official server held the rest.
var loginAwards = sync.OnceValue(func() map[uint32][][][]uint32 {
	raw, err := gamedata.ServerFile(loginAwardsFile)
	if err != nil || raw == nil {
		return nil
	}
	var file struct {
		Activities map[uint32][][][]uint32 `json:"activities"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		logger.WithFields("Activity").Warn(loginAwardsFile + ": " + err.Error() + " (each day gives what the client's table lists)")
		return nil
	}
	return file.Activities
})

// loginDays are the prizes of each day of a 7-day login.
func loginDays(config activityConfig) [][][]uint32 {
	if days := loginAwards()[config.ID]; len(days) > 0 {
		return days
	}
	var days [][][]uint32
	for _, drop := range sevenDaySignConfigs[config.ConfigID].FrontDrops {
		days = append(days, [][]uint32{drop})
	}
	return days
}

// monthSignDrops are activity_month_sign[month].dayN: the drop of the Nth
// sign-in of each month (index 0 is January).
var monthSignDrops [12][31][]uint32

// loadSignInData reads the monthly sign-in drops and the 7-day login ones.
func loadSignInData() error {
	if err := gamedata.Load("activity_7_day_sign", &sevenDaySignConfigs)(); err != nil {
		return err
	}
	months, err := gamedata.Table[map[string]json.RawMessage]("activity_month_sign")
	if err != nil {
		return err
	}
	for month := range monthSignDrops {
		for day := range monthSignDrops[month] {
			var drops [][]uint32
			field := fmt.Sprintf("day%d", day+1)
			if json.Unmarshal(months[uint32(month+1)][field], &drops) != nil || len(drops) == 0 || len(drops[0]) < 3 {
				return gamedata.Missing("activity_month_sign", "%s in month %d", field, month+1)
			}
			monthSignDrops[month][day] = drops[0]
		}
	}
	return nil
}
