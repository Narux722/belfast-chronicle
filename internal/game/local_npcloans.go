//go:build !core

package game

// The event's lent ship given again as a ship (local, 2026-12-02).
// The engine lends the ship of a
// type 15 activity and takes it away when the event ends (npcloans.go); a
// ship drop of that same ship (r12's mission 23853, r08's PT page) is, in the
// engine, a second ordinary copy: the client takes either, and no source says
// which the official server does. This layer, on (ship_drop_converts_loan),
// turns the lent ship into the commander's own instead: no second copy, and
// SC_12010 tells the client the ship is no longer lent (BayProxy rebuilds it
// without activity_npc). Read the first time a ship drop could convert one.
//
// data/<region>/server/npc_loans.json:
//
//	{"enabled": true, "ship_drop_converts_loan": true}

import (
	"fmt"
	"maps"
	"slices"
	"sync"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

type npcLoansConfig struct {
	Enabled              bool `json:"enabled"`
	ShipDropConvertsLoan bool `json:"ship_drop_converts_loan"`
}

// npcLoansLayer is npc_loans.json, nil when off (no file, enabled false or an
// error in it: logged).
var npcLoansLayer = sync.OnceValue(func() *npcLoansConfig {
	raw, err := gamedata.ServerFile("npc_loans.json")
	if err != nil || raw == nil {
		return nil
	}
	var config npcLoansConfig
	if err := gamedata.DecodeStrict(raw, &config); err != nil {
		logger.WithFields("NpcLoans").Warn(fmt.Sprintf("npc_loans.json: %v (a ship drop gives a second copy)", err))
		return nil
	}
	logger.WithFields("NpcLoans").Info(fmt.Sprintf("lent ships: %v (a drop of the same ship makes the lent one the commander's own: %v)", config.Enabled, config.ShipDropConvertsLoan))
	if !config.Enabled {
		return nil
	}
	return &config
})

// localNpcLoanShipDrop is how many of count copies of a ship to give: one
// fewer when a running activity lends that ship and this layer turns the
// loan into the commander's own.
func (tx *Tx) localNpcLoanShipDrop(templateID, count uint32) (uint32, error) {
	if config := npcLoansLayer(); count == 0 || config == nil || !config.ShipDropConvertsLoan {
		return count, nil
	}
	activity, shipID, err := tx.npcLoanOfShip(templateID)
	if err != nil || shipID == 0 {
		return count, err
	}
	if err := tx.endNpcLoan(activity, shipID); err != nil {
		return count, err
	}
	ship, err := tx.GetShip(tx.ctx, db.GetShipParams{ID: shipID, CommanderID: tx.commanderID})
	if err != nil {
		return count, err
	}
	list, err := shipList(tx.ctx, tx.Queries, tx.commanderID, []db.Ship{ship})
	if err != nil {
		return count, err
	}
	tx.pushAfterReply(&protobuf.SC_12010{ShipList: list.GetShiplist()})
	return count - 1, nil
}

// npcLoanOfShip is the activity and ship lending the commander a ship of
// that template now, 0s when none; of two, the first activity's by id.
func (tx *Tx) npcLoanOfShip(templateID uint32) (uint32, uint32, error) {
	lists, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
	if err != nil {
		return 0, 0, err
	}
	for _, activity := range slices.Sorted(maps.Keys(lists)) {
		keyed := lists[activity]
		if activityConfigs[activity].ConfigID != templateID {
			continue
		}
		for _, entry := range keyed[npcLoanList] {
			if entry.GetValue() == 1 {
				return activity, entry.GetKey(), nil
			}
		}
	}
	return 0, 0, nil
}

// The layer comes in through the engine's extension points.
func init() {
	lentShipDropExt = (*Tx).localNpcLoanShipDrop
}
