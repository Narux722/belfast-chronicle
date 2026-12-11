package game

// The War Archives tickets of a coalition (a boss rush event replayed from
// the archives: Frostfall, Welcome to Little Academy). The client takes
// them itself when a series starts (BossRushTracingCommand: the result 0 of
// CS_11202 cmd 1 updates ChapterProxy.remasterTickets) and refuses without
// enough; the server took none.
// [client 9.3.397: controller/command/activity/bossrushtracingcommand.lua,
// view/helper/bossrushchapterremasterhelper.lua]

import (
	"errors"
	"sync"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

// coalitionTickets are the archives' coalitions by activity: the series of
// the first re_map_template row of that activity (GetRemasterByActivityId
// walks the rows in order) and the tickets each costs.
var coalitionTickets = sync.OnceValue(func() map[uint32]struct{ series, tickets []uint32 } {
	out := map[uint32]struct{ series, tickets []uint32 }{}
	rows, err := gamedata.Table[struct {
		ID         uint32   `json:"id"`
		ActivityID uint32   `json:"activity_id"`
		ConfigData []uint32 `json:"config_data"`
		Tickets    []uint32 `json:"tickets"`
	}]("re_map_template")
	if err != nil {
		logger.WithFields("Archives").Warn("re_map_template: " + err.Error() + " (coalitions cost no tickets)")
		return out
	}
	first := map[uint32]uint32{}
	for _, row := range rows {
		if row.ActivityID == 0 {
			continue
		}
		if seen, ok := first[row.ActivityID]; ok && seen < row.ID {
			continue
		}
		first[row.ActivityID] = row.ID
		out[row.ActivityID] = struct{ series, tickets []uint32 }{row.ConfigData, row.Tickets}
	}
	return out
})

// coalitionTicketCost is GetPermanentActivityTicketCost: what a series of a
// coalition costs in tickets (re_map_template.tickets at the series' place
// in config_data), for an activity of activity_task_permanent; 0 otherwise.
func coalitionTicketCost(activityID, series uint32) uint32 {
	if _, permanent := permanentActivities[activityID]; !permanent {
		return 0
	}
	row, ok := coalitionTickets()[activityID]
	if !ok {
		return 0
	}
	for i, id := range row.series {
		if id == series && i < len(row.tickets) {
			return row.tickets[i]
		}
	}
	return 0
}

// errCoalitionTickets: fewer tickets than the series costs.
var errCoalitionTickets error = refusal{"not enough War Archives tickets", resultFailed}

// spendCoalitionTickets takes cost archive tickets, ErrNotEnough when there
// are fewer.
func (tx *Tx) spendCoalitionTickets(cost uint32) error {
	if cost == 0 {
		return nil
	}
	state, err := remasterState(tx.ctx, tx.Queries, tx.commanderID)
	if err != nil {
		return err
	}
	if state.Tickets < cost {
		return ErrNotEnough
	}
	state.Tickets -= cost
	return tx.SaveRemasterState(tx.ctx, db.SaveRemasterStateParams(state))
}

// chargeCoalition takes the tickets of a series of activityID, refusing the
// series without enough.
func (tx *Tx) chargeCoalition(activityID, series uint32) error {
	if err := tx.spendCoalitionTickets(coalitionTicketCost(activityID, series)); errors.Is(err, ErrNotEnough) {
		return errCoalitionTickets
	} else if err != nil {
		return err
	}
	return nil
}
