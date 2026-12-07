package game

// The client's "Automatically Lock New Characters" setting (checked against
// the client 9.3.397).
//
// What the client fixes [cliente: const.lua LOCK_NEW_SHIP = 1000011;
// sharecfg/settings_other_template.lua row 22 ("When enabled, shipgirls who
// are newly-acquired for the first time will automatically be locked",
// default 0); view/setting/panels/settingsotherpanel.lua
// OnCommonServerItemSwitch]: the setting is the common flag LOCK_NEW_SHIP,
// set and cleared with CS_11019 / its cancel (guide.go). The client doesn't
// lock the ship itself: it shows the lock the server sends in the ship's
// SHIPINFO.
//
// A ship is "newly acquired for the first time" when its group isn't in the
// archives yet and the commander owns no ship of it (an old save can hold a
// ship whose archive entry was never written). Ships outside the archives
// (archiveGroups) never are.

import (
	"context"
	"slices"

	"github.com/ggmolly/belfast/internal/db"
)

// createShip creates the commander's new ship of templateID, locked when
// lockNewShip says so.
func (tx *Tx) createShip(templateID uint32) (db.Ship, error) {
	params := NewShip(tx.commanderID, templateID)
	locked, err := lockNewShip(tx.ctx, tx.Queries, tx.commanderID, templateID)
	if err != nil {
		return db.Ship{}, err
	}
	params.IsLocked = locked
	return tx.CreateShip(tx.ctx, params)
}

// lockNewShipFlag is LOCK_NEW_SHIP, the setting's common flag.
const lockNewShipFlag = 1000011

// lockNewShip tells whether a ship of templateID the commander is about to
// get comes locked: the setting on and the first of its group.
func lockNewShip(ctx context.Context, queries *db.Queries, commanderID, templateID uint32) (bool, error) {
	group := shipGroup(templateID)
	if !archiveGroups[group] {
		return false, nil
	}
	flags, err := queries.ListCommonFlags(ctx, commanderID)
	if err != nil || !slices.Contains(flags, lockNewShipFlag) {
		return false, err
	}
	owned, err := queries.CountOwnedShipGroup(ctx, db.CountOwnedShipGroupParams{CommanderID: commanderID, GroupID: group})
	if err != nil || owned > 0 {
		return false, err
	}
	ships, err := queries.ListShipsByCommander(ctx, commanderID)
	if err != nil {
		return false, err
	}
	for _, ship := range ships {
		if shipGroup(ship.TemplateID) == group {
			return false, nil
		}
	}
	return true, nil
}
