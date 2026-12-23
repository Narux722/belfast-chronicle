package game

// The rewards a season of the Cruise Missions leaves unclaimed. Since the
// update of 2026-07-30 they aren't lost with it: they come as a compensation
// (the button by the commander's name on the home screen), to claim within
// 30 days [official notes CN 2026-07-30, "unclaimed rewards are given through
// Compensation"; wiki EN, Cruise Missions, "with a 30 day claim period"].
// gameset world_cruise_comp_time is that 30: no script of the client reads it,
// it is the server's. Neither says so of the Black Friday pass, which is left
// as it was.
//
// A season is over when its activity's time is. The levels sent are marked
// claimed in the pass's state, so they are sent once, whatever the state goes
// through later. The bonus track's go only with the track bought.
//
// The text is ours: the notes don't quote the official one.

import (
	"context"
	"slices"
	"time"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// endedCruises are the seasons over at now whose compensations haven't
// expired, and how long those last.
func endedCruises(now time.Time) ([]activityConfig, time.Duration, error) {
	gameset, err := gamedata.Gameset()
	if err != nil {
		return nil, 0, err
	}
	wait := time.Duration(gameset["world_cruise_comp_time"]) * day
	var over []activityConfig
	for _, config := range activityConfigs {
		if config.Type == activityTypeCruise && !config.Time.End.IsZero() && !now.Before(config.Time.End) && now.Before(config.Time.End.Add(wait)) {
			over = append(over, config)
		}
	}
	slices.SortFunc(over, func(a, b activityConfig) int { return a.Time.End.Compare(b.Time.End) })
	return over, wait, nil
}

// compensateCruises sends the rewards left unclaimed in the seasons over at
// now, one compensation each, and returns how many it sent.
func (tx *Tx) compensateCruises(now time.Time) (int, error) {
	over, wait, err := endedCruises(now)
	if err != nil {
		return 0, err
	}
	sent := 0
	for _, config := range over {
		pass, _, ok := passOf(config)
		if !ok || len(pass.Target) == 0 {
			continue
		}
		state, err := passState(tx.ctx, tx.Queries, tx.commanderID, config, pass)
		if err != nil {
			return sent, err
		}
		if state.Data1 < pass.Target[0] {
			continue
		}
		drops, err := tx.takePass(config, passCmdClaimAll, 0)
		if err != nil {
			return sent, err
		}
		if len(drops) == 0 {
			continue
		}
		if _, err := SendCompensation(tx.ctx, tx.Queries, tx.commanderID, Mail{
			Title:       "Cruise Missions",
			Content:     "The season is over. These are the rewards of the levels you reached and did not claim.",
			Attachments: drops,
		}, config.Time.End, config.Time.End.Add(wait)); err != nil {
			return sent, err
		}
		sent++
	}
	return sent, nil
}

// cruiseLogin sends them at login, before the compensations are told.
func (game *Game) cruiseLogin(ctx context.Context, commanderID uint32, now time.Time) error {
	if over, _, err := endedCruises(now); err != nil || len(over) == 0 {
		return err
	}
	return game.DB.InTx(ctx, func(queries *db.Queries) error {
		_, err := newTx(ctx, queries, commanderID).compensateCruises(now)
		return err
	})
}

// cruiseNewDay sends the ones of a season that ended with the day to a
// commander playing, and tells the client of them.
func (game *Game) cruiseNewDay(ctx context.Context, client *connection.Client, day time.Time) error {
	if over, _, err := endedCruises(day); err != nil || len(over) == 0 {
		return err
	}
	var state *protobuf.SC_30101
	err := game.DB.InTx(ctx, func(queries *db.Queries) error {
		sent, err := newTx(ctx, queries, client.CommanderID).compensateCruises(day)
		if err != nil || sent == 0 {
			return err
		}
		state, err = compensationState(ctx, queries, client.CommanderID, day)
		return err
	})
	if err != nil || state == nil {
		return err
	}
	return client.Push(state)
}
