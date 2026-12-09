package game

import (
	"context"

	"github.com/ggmolly/belfast/internal/db"
)

// raiseArchiveEntries raises the commander's archive entries to the values
// of the ships given, as raiseShipGroup does for one ship, from one read of
// the entries: only the ones a ship raises are written. An UPDATE for every
// ship owned, at each login, changed nothing for nearly all of them.
func raiseArchiveEntries(ctx context.Context, queries *db.Queries, commanderID uint32, ships []db.Ship) error {
	groups, err := queries.ListShipGroups(ctx, commanderID)
	if err != nil {
		return err
	}
	entries := make(map[uint32]db.CommanderShipGroup, len(groups))
	for _, group := range groups {
		entries[group.GroupID] = group
	}
	for _, ship := range ships {
		best, ok := shipGroupBest(ship)
		if !ok {
			continue
		}
		// without an entry there is nothing to raise, as for the UPDATE
		entry, kept := entries[best.GroupID]
		if !kept || (entry.Star >= best.Star && entry.IntimacyMax >= best.IntimacyMax && entry.LvMax >= best.LvMax && entry.MarryFlag >= best.MarryFlag) {
			continue
		}
		if _, err := queries.RaiseShipGroup(ctx, best); err != nil {
			return err
		}
		// what the UPDATE left, for the next ship of the group
		entry.Star, entry.IntimacyMax = max(entry.Star, best.Star), max(entry.IntimacyMax, best.IntimacyMax)
		entry.LvMax, entry.MarryFlag = max(entry.LvMax, best.LvMax), max(entry.MarryFlag, best.MarryFlag)
		entries[best.GroupID] = entry
	}
	return nil
}
