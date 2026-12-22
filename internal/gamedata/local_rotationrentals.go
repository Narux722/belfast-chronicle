//go:build !core

package gamedata

// The outfits for rent of a rotation. Each run of an event had its own, three or
// so for a couple of weeks, paid with a voucher of its own that the event gave for
// logging in. The client keeps their rows with their official dates, so a rotation
// rents the ones its events name (their shop_template rows) and the ones that came
// out in its period (RotationPeriod), all of them in its window. A skin that was
// rented more than once is there once. The client's own current ones are closed
// when they aren't among them, and so is the entrance in a rotation without any
// (the one of the end of 2020: the client has no dates for the ones there were).
//
// The game counts and spends one voucher, the current one (gameset skin_ticket
// [client: model/vo/player.lua getSkinTicket]): the rotation's outfits cost that
// one, and the tasks of its open activities that gave another give it.

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/ggmolly/belfast/internal/logger"
)

// rentalOutfits are the outfits for rent.
func rentalOutfits(outfits map[uint32]shopOutfit) map[uint32]shopOutfit {
	rentals := map[uint32]shopOutfit{}
	for id, row := range outfits {
		if row.Genre == genreRentalOutfit {
			rentals[id] = row
		}
	}
	return rentals
}

// rotationRentals are the ones rotation rents: the ones its events name and the
// ones of its period that no other rotation's do.
func rotationRentals(config RotationConfig, rotation RotationEntry, rentals map[uint32]shopOutfit) []uint32 {
	named := map[uint32]bool{} // whether by this rotation
	for _, other := range config.Rotations {
		for _, event := range other.Events {
			for _, id := range event.Tables["shop_template"] {
				named[id] = named[id] || other.ID == rotation.ID
			}
		}
	}
	start, end, dated := RotationPeriod(config, rotation)
	var ids []uint32
	for id, row := range rentals {
		own, taken := named[id]
		if own || !taken && dated && !row.Time.Start.Before(start) && row.Time.Start.Before(end) {
			ids = append(ids, id)
		}
	}
	// the last time each was rented
	slices.SortFunc(ids, func(a, b uint32) int {
		return cmp.Or(rentals[b].Time.Start.Compare(rentals[a].Time.Start), cmp.Compare(a, b))
	})
	var once []uint32
	seen := map[uint32]bool{}
	for _, id := range ids {
		if skin := rentals[id].Skin[0]; !seen[skin] {
			seen[skin] = true
			once = append(once, id)
		}
	}
	slices.Sort(once)
	return once
}

// numbersIn are the whole numbers a table's value holds, however nested.
func numbersIn(raw json.RawMessage) map[uint32]bool {
	found := map[uint32]bool{}
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return found
	}
	var walk func(any)
	walk = func(value any) {
		switch v := value.(type) {
		case float64:
			if v > 0 && v == float64(uint32(v)) {
				found[uint32(v)] = true
			}
		case []any:
			for _, one := range v {
				walk(one)
			}
		case map[string]any:
			for _, one := range v {
				walk(one)
			}
		}
	}
	walk(value)
	return found
}

// ticketTaskRules make the tasks of the open activities that give a voucher of
// another run give the one the game counts.
func ticketTaskRules(rotation string, open []uint32, activities map[uint32]map[string]json.RawMessage, rentals map[uint32]shopOutfit, ticket uint32) ([]Rule, error) {
	old := map[int]bool{}
	for _, row := range rentals {
		old[int(row.Ticket)] = row.Ticket != ticket
	}
	raw, err := tableWithRuns("task_data_template")
	if err != nil {
		return nil, err
	}
	tasks, err := rows[struct {
		Awards [][]int `json:"award_display"`
	}](raw)
	if err != nil {
		return nil, err
	}
	const resource = 1 // DROP_TYPE_RESOURCE
	changed := map[uint32]bool{}
	var rules []Rule
	for _, activity := range open {
		for id := range numbersIn(activities[activity]["config_data"]) {
			if changed[id] {
				continue
			}
			for _, award := range tasks[id].Awards {
				if len(award) >= 3 && award[0] == resource && old[award[1]] {
					award[1] = int(ticket)
					changed[id] = true
				}
			}
			if changed[id] {
				awards, err := json.Marshal(tasks[id].Awards)
				if err != nil {
					return nil, err
				}
				rules = append(rules, Rule{
					Comment: "rotation " + rotation + ": the outfit rental voucher the game counts",
					IDs:     []uint32{id},
					Set:     map[string]json.RawMessage{"award_display": awards},
				})
			}
		}
	}
	slices.SortFunc(rules, func(a, b Rule) int { return cmp.Compare(a.IDs[0], b.IDs[0]) })
	return rules, nil
}

// rentalRules are the rules, by table, of the rotation's outfits for rent: the
// outfits, the tasks that give their voucher and their entrance. window is the
// rotation's.
func rentalRules(config RotationConfig, rotation RotationEntry, open []uint32, activities map[uint32]map[string]json.RawMessage, outfits map[uint32]shopOutfit, window json.RawMessage, now time.Time) (map[string][]Rule, error) {
	rentals := rentalOutfits(outfits)
	if len(rentals) == 0 {
		return nil, nil
	}
	rules := map[string][]Rule{}
	stop := json.RawMessage(`"stop"`)
	ticket := rentals[newestRental(rentals)].Ticket
	rented := rotationRentals(config, rotation, rentals)
	if len(rented) > 0 {
		cost, err := json.Marshal(ticket)
		if err != nil {
			return nil, err
		}
		rules["shop_template"] = append(rules["shop_template"], Rule{
			Comment: "rotation " + rotation.ID + ": its outfits for rent",
			IDs:     rented,
			Set:     map[string]json.RawMessage{"time": window, "resource_type": cost},
		})
	}
	var closed []uint32
	for id, row := range rentals {
		if !config.OfficialCalendar && row.Time.End.After(now) && !slices.Contains(rented, id) {
			closed = append(closed, id)
		}
	}
	if len(closed) > 0 {
		slices.Sort(closed)
		rules["shop_template"] = append(rules["shop_template"], Rule{
			Comment: "rotation " + rotation.ID + ": the official calendar's outfits for rent",
			IDs:     closed,
			Set:     map[string]json.RawMessage{"time": stop},
		})
	}
	if len(rented) > 0 || !config.OfficialCalendar {
		shown := window
		if len(rented) == 0 {
			shown = stop
		}
		entrance, err := rentalEntrance(rotation.ID, shown)
		if err != nil {
			return nil, err
		}
		rules["activity_banner"] = entrance
	}
	tasks, err := ticketTaskRules(rotation.ID, open, activities, rentals, ticket)
	if err != nil {
		return nil, err
	}
	rules["task_data_template"] = tasks
	logOverride("Rotation", fmt.Sprintf("rotation %s: %d outfits for rent, %d tasks giving the voucher %d they cost, %d official ones closed", rotation.ID, len(rented), len(tasks), ticket, len(closed)), logger.LOG_LEVEL_INFO)
	return rules, nil
}
