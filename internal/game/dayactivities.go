package game

// motor: the activities that open with a new day, told to a client that is playing.
//
// Every activity_template window starts at 00:00, and what the client does at its
// DayCall counts on having the ones that open then: TaskProxy accepts the tasks of the
// activities in ActivityProxy again (GAME.ACCEPT_ACTIVITY_TASK) and MiniGameProxy asks
// for the hubs' data (REQUEST_HUB_DATA) [client: model/proxy/taskproxy.lua,
// minigameproxy.lua, timeCall]. ActivityProxy only gets them by SC_11201, which adds the
// activity it doesn't have (ACTIVITY_ADDED). The ones that end need nothing: the client
// goes by their stop_time.

import (
	"context"
	"time"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/logger"
)

// openedActivities are the activities that open at day.
func openedActivities(day time.Time) []activityConfig {
	before := map[uint32]bool{}
	for _, config := range openActivities(day.Add(-time.Second)) {
		before[config.ID] = true
	}
	var opened []activityConfig
	for _, config := range openActivities(day.Add(time.Second)) {
		if !before[config.ID] {
			opened = append(opened, config)
		}
	}
	return opened
}

// activitiesNewDay tells the client the activities that open at day, as the login would
// (activityList), and says which ones it has now. One that can't be told waits for the
// next login, with its tasks.
func (game *Game) activitiesNewDay(ctx context.Context, client *connection.Client, day time.Time) (map[uint32]bool, error) {
	told := map[uint32]bool{}
	opened := openedActivities(day)
	if len(opened) == 0 {
		return told, nil
	}
	opened, err := mapEventsExt(ctx, game.DB.Queries, opened) // an extension point (motor_ext.go)
	if err != nil {
		return told, err
	}
	for _, config := range opened {
		state, err := activityState(ctx, game.DB.Queries, client.CommanderID, config)
		if pass, _, isPass := passOf(config); err == nil && isPass { // one never stored starts from its claimed tasks' pt
			if state, err = passState(ctx, game.DB.Queries, client.CommanderID, config, pass); err == nil {
				state = activityStateExt(config, state)
			}
		}
		if err == nil {
			err = game.pushActivity(ctx, client, config, state, day.Add(time.Second))
		}
		if err != nil {
			logger.WithFields("NewDay", logger.FieldValue("commander", client.CommanderID), logger.FieldValue("act_id", config.ID)).
				Warn("an activity that opened is not told until the next login: " + err.Error())
			continue
		}
		told[config.ID] = true
	}
	return told, nil
}
