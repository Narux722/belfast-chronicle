package game

// The Targeted projects (D-###, "Targeted Cognitive Research") of the ships
// with nothing left to develop. They aren't offered while a ship of the
// series an offer may be from has some, and the ones left share their place;
// with every ship done all are offered again [W EN: Research Academy, "D-series
// researches will not appear for ships who are already at maximum
// strengthening (including Fate Simulation...), unless all ships of a series
// are maxed"; W CN, with the official notes: Research Academy, refresh rules; W
// JP: Research Academy, tips]. A ship counts as done with the blueprints in the
// bag to finish her [W CN, W JP].

import (
	"math/rand/v2"
	"slices"
	"sync"
)

// researchTargets are the Targeted projects' ships (ship_data_blueprint ids):
// the ones whose own blueprint the project shows.
var researchTargets = sync.OnceValue(func() map[uint32]uint32 {
	ships := map[uint32]uint32{}
	for group, item := range researchBlueprintItems {
		ships[item] = group
	}
	targets := map[uint32]uint32{}
	for id, config := range researchProjects {
		for _, drop := range config.DropClient {
			if len(drop) >= 2 && drop[0] == dropTypeItem && ships[drop[1]] != 0 {
				targets[id] = ships[drop[1]]
			}
		}
	}
	return targets
})

// developedShips are the research ships with nothing left to develop, or with
// the blueprints in the bag for it.
func (tx *Tx) developedShips() (map[uint32]bool, error) {
	items, err := tx.ListItems(tx.ctx, tx.commanderID)
	if err != nil {
		return nil, err
	}
	bag := map[uint32]uint32{}
	for _, item := range items {
		bag[item.ItemID] = item.Count
	}
	rows, err := tx.ListBlueprints(tx.ctx, tx.commanderID)
	if err != nil {
		return nil, err
	}
	built := map[uint32]uint32{}
	for _, row := range rows {
		built[row.BlueprintID] = row.ShipID
	}
	done := map[uint32]bool{}
	for id, config := range blueprintConfigs {
		var progress blueprintProgress
		if ship := built[id]; ship != 0 {
			if progress, err = shipBlueprintProgress(tx.ctx, tx.Queries, config, ship); err != nil {
				return nil, err
			}
		}
		done[id] = progress.addExp(config, bag[config.StrengthenItem]*config.itemExp()).maxed(config)
	}
	return done, nil
}

// offerTargets puts a Targeted project of a ship still to develop in the place
// of each one of a developed ship, in a list of projects already in the order
// they will be offered; as it is when no ship of the list is left to develop.
func offerTargets(projects []uint32, developed map[uint32]bool) []uint32 {
	targets := researchTargets()
	var open []uint32
	for _, id := range projects {
		if ship := targets[id]; ship != 0 && !developed[ship] {
			open = append(open, id)
		}
	}
	if len(open) == 0 {
		return projects
	}
	offered := make([]uint32, 0, len(projects))
	for _, id := range projects {
		if ship := targets[id]; ship != 0 && developed[ship] {
			id = open[rand.IntN(len(open))]
		}
		if !slices.Contains(offered, id) {
			offered = append(offered, id)
		}
	}
	return offered
}
