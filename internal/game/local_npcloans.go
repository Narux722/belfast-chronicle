//go:build !core

package game

// The event's lent ship given again as a ship (local, 2026-12-02).
// The engine lends the ship of a
// type 15 activity and takes it away when the event ends (npcloans.go); a
// ship drop of that same ship (r12's mission 23853, r08's PT page) is, in the
// engine, a second ordinary copy: the client takes either, and no source says
// which the official server does. This layer, on (ship_drop_converts_loan),
// turns the lent ship into the commander's own instead: no second copy, and
// the prize is answered as what the client has for it, DROP_TYPE_OPERATION 3
// with the ship's id (Drop's DropTrans of a virtual_type 17 item): it unlocks
// the ship, takes it off the lent ones and enters its group in the archives
// (Drop's AddItemCase). A SC_12010 only rebuilds the ship: until the next
// login the archives didn't have it and it stayed marked as lent. Read the
// first time a ship drop could convert one.
//
// data/<region>/server/npc_loans.json:
//
//	{"enabled": true, "ship_drop_converts_loan": true}

import (
	"fmt"
	"maps"
	"slices"
	"sync"

	"google.golang.org/protobuf/proto"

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

// dropOperationUnlock is the dropTypeOperation that makes a lent ship, the
// one the drop's count names, the commander's own.
const dropOperationUnlock = 3

// localNpcLoanShipDrop is how many copies a ship drop adds: none when it is
// one of a ship a running activity lends and this layer turns the loan into
// the commander's own, the entry then saying so. A prize of several copies
// stays as it is, the loan with it: one entry can't say both.
func (tx *Tx) localNpcLoanShipDrop(entry *protobuf.DROPINFO) (uint32, error) {
	count := entry.GetNumber()
	if config := npcLoansLayer(); count != 1 || config == nil || !config.ShipDropConvertsLoan {
		return count, nil
	}
	activity, shipID, err := tx.npcLoanOfShip(entry.GetId())
	if err != nil || shipID == 0 {
		return count, err
	}
	if err := tx.endNpcLoan(activity, shipID); err != nil {
		return count, err
	}
	entry.Type, entry.Id, entry.Number = proto.Uint32(dropTypeOperation), proto.Uint32(dropOperationUnlock), proto.Uint32(shipID)
	return 0, nil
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
