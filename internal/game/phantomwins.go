package game

// The research ships' skin projection of type 3 (technology_shadow_unlock
// type 3, "Sortie and obtain 200 victories with the selected shipgirl"):
// GetPhantomQuestProgressCommand asks for ship_count_list, each research
// ship's victories, which only the server counts; FinishPhantomQuestCommand
// sends the quest when the client sees it reached. The engine counted none
// (0/200 for good). Counted here: a won battle with the ship in it (the
// campaign's and Operation Siren's, the battles the META missions' "win
// with the ship" events name), from the counter's start; earlier wins
// aren't known. What the official server counts is not in any source
// (sin fuente).

import (
	"context"
	"slices"

	"github.com/ggmolly/belfast/internal/db"
)

// phantomWinsKey is where the victories are kept: a pseudo activity of
// commander_activity_key_values, ship id to victories.
const (
	phantomWinsActivity = 0
	phantomWinsList     = 12212
)

// countPhantomWins adds a victory to each research ship of the won battles
// in events.
func countPhantomWins(ctx context.Context, queries *db.Queries, commanderID uint32, events []TaskEvent) error {
	var won []uint32
	for _, event := range events {
		if event.SubType != metaSubWinWithShip && event.SubType != metaSubSirenWin {
			continue
		}
		for _, id := range event.Fleet {
			if !slices.Contains(won, id) {
				won = append(won, id)
			}
		}
	}
	if len(won) == 0 {
		return nil
	}
	ships, err := shipsByID(ctx, queries, commanderID, won)
	if err != nil {
		return err
	}
	for _, id := range won {
		if ship, ok := ships[id]; !ok || !ownableShips[ship.TemplateID].blueprint {
			continue
		}
		if err := queries.AddActivityKeyValue(ctx, db.AddActivityKeyValueParams{CommanderID: commanderID, ActivityID: phantomWinsActivity, ListKey: phantomWinsList, ItemKey: id, Value: 1}); err != nil {
			return err
		}
	}
	return nil
}

// phantomWins are the research ships' counted victories.
func phantomWins(ctx context.Context, queries *db.Queries, commanderID uint32) (map[uint32]uint32, error) {
	return queries.ActivityKeyList(ctx, commanderID, phantomWinsActivity, phantomWinsList)
}
