//go:build !core

package game

// Daily missions handed out again right away, once every one of them is
// claimed (local, the "easy" rule asked for; off since 2026-11-29: "que
// funcionen como siempre"): after the claim's reply (SC_20006 / SC_20012 /
// SC_20014), SC_20004 takes them out of TaskProxy, then SC_20003 adds them
// back at their starting progress. Pushed after the reply because
// SubmitTaskCommand moves the claimed task to finishData when the reply
// comes (OnSubmitSuccess): before it, the new task would be the one moved.
// TaskProxy:deleteTaskById also skips a task being submitted.
//
// data/<region>/server/daily_tasks.json:
//
//	{"enabled": true, "renew_when_all_claimed": true}
//
// Its daily_reset and event_dailies (the engine's, dailyreset.go and
// eventdailies.go) are always on.

import (
	"context"
	"fmt"
	"time"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

// loadDailyTasks reads server/daily_tasks.json: renew_when_all_claimed
// (off without the file, or with an error in it: logged).
func loadDailyTasks() error {
	dailyTasks.whenAllClaimed, dailyTasks.localOn = false, false
	raw, err := gamedata.ServerFile("daily_tasks.json")
	if err != nil || raw == nil {
		return err
	}
	file := struct {
		Enabled             bool  `json:"enabled"`
		RenewWhenAllClaimed *bool `json:"renew_when_all_claimed"`
		DailyReset          *bool `json:"daily_reset"`
		EventDailies        *bool `json:"event_dailies"`
	}{}
	if err := gamedata.DecodeStrict(raw, &file); err != nil {
		logger.WithFields("DailyTasks").Warn(fmt.Sprintf("daily_tasks.json: %v (off)", err))
		return nil
	}
	if !file.Enabled || (file.DailyReset != nil && !*file.DailyReset) || (file.EventDailies != nil && !*file.EventDailies) {
		logger.WithFields("DailyTasks").Warn("daily_tasks.json can't turn off the daily missions of each server day or the event dailies any more (engine, plan F2 D3): ignored")
	}
	if !file.Enabled {
		logger.WithFields("DailyTasks").Info("off")
		return nil
	}
	dailyTasks.localOn = true
	dailyTasks.whenAllClaimed = file.RenewWhenAllClaimed == nil || *file.RenewWhenAllClaimed
	logger.WithFields("DailyTasks").Info(fmt.Sprintf("on: daily missions %v handed out again when all are claimed: %v", dailyTasks.ids, dailyTasks.whenAllClaimed))
	return nil
}

// renewDailiesAfterClaim runs after a claim's reply: the daily missions
// handed out again when the claim finished the set.
func (game *Game) renewDailiesAfterClaim(client *connection.Client) error {
	if !dailyTasks.on || !dailyTasks.localOn || !dailyTasks.whenAllClaimed {
		return nil
	}
	var renewal *dailyRenewal
	err := game.DB.InTx(context.Background(), func(queries *db.Queries) (err error) {
		renewal, err = renewDailies(context.Background(), queries, client.CommanderID, true, time.Time{}, time.Now())
		return err
	})
	if err != nil || renewal == nil {
		return err
	}
	logger.WithFields("DailyTasks", logger.FieldValue("commander", client.CommanderID)).Info(fmt.Sprintf("all daily missions claimed: %d handed out again", len(renewal.removed)))
	return renewal.push(client, true)
}

// The layer comes in through the engine's extension points.
func init() {
	dailiesClaimedExt = (*Game).renewDailiesAfterClaim
}
