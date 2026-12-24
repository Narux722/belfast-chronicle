//go:build !core

package gamedata

// The currencies a rotation's missions pay that nothing it opens reads. A rotation
// joins an event with the pages and the shop of another of its runs, and the client's
// tables keep one row of each, so what a mission of then paid may not be what the
// page of now counts:
//   - the voucher of the outfits for rent: each run had its own, and the game counts
//     one, the current (gameset skin_ticket [client: model/vo/player.lua
//     getSkinTicket]). Its rows in the shop are used again, so what a row costs today
//     doesn't tell which were vouchers: their name does (player_resource skinTicket36,
//     whose item is a "Rental Outfit Voucher" as every other's);
//   - an event's points: Divergent Chessboard's missions pay the ones of its first run
//     (resource 110) and its shop and its points page count the ones of a later one
//     (950), which are the same item, "Points", with the same picture (59111);
//   - an item two currencies have: the Ema of Visitors Dyed in Red (59107) are the
//     106 its shop charges and the 3106 of another server's, and the game counts a
//     mission's as the last of them.
//
// The missions pay the one that is read, and what was paid before is given as that one
// at login (internal/game local_rotationcurrencies.go).

import (
	"cmp"
	"encoding/json"
	"slices"
	"strings"
)

const (
	dropKindResource = 1 // DROP_TYPE_RESOURCE
	dropKindItem     = 2 // DROP_TYPE_ITEM

	activityKindShop       = 14  // ACTIVITY_TYPE_SHOP
	activityKindPoints     = 74  // the points pages
	activityKindPointsMark = 174 // and the ones of a raid boss

	// the resources of every day (gold, oil, gems...) are below it, and some of them
	// share a face with an event's
	firstEventCurrency = 100
)

// currencyRow is a player_resource row.
type currencyRow struct {
	Name string `json:"name"`
	Item uint32 `json:"itemid"`
}

// missionAwards are what each task pays.
func missionAwards() (map[uint32][][]int, error) {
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
	awards := make(map[uint32][][]int, len(tasks))
	for id, task := range tasks {
		awards[id] = task.Awards
	}
	return awards, nil
}

// currenciesRead are the ones the open shops charge and the open points pages count.
func currenciesRead(open []uint32, activities map[uint32]map[string]json.RawMessage) (map[uint32]bool, error) {
	raw, err := tableWithRuns("activity_shop_template")
	if err != nil {
		return nil, err
	}
	goods, err := rows[struct {
		Kind     uint32 `json:"resource_category"`
		Currency uint32 `json:"resource_type"`
	}](raw)
	if err != nil {
		return nil, err
	}
	if raw, err = tableWithRuns("activity_event_pt"); err != nil {
		return nil, err
	}
	pages, err := rows[struct {
		Currency uint32 `json:"pt"`
	}](raw)
	if err != nil {
		return nil, err
	}
	read := map[uint32]bool{}
	for _, id := range open {
		var kind, config uint32
		_ = json.Unmarshal(activities[id]["type"], &kind)
		_ = json.Unmarshal(activities[id]["config_id"], &config)
		switch kind {
		case activityKindShop:
			for good := range numbersIn(activities[id]["config_data"]) {
				if row, ok := goods[good]; ok && row.Kind == dropKindResource {
					read[row.Currency] = true
				}
			}
		case activityKindPoints, activityKindPointsMark:
			if row, ok := pages[config]; ok && row.Currency != 0 {
				read[row.Currency] = true
			}
		}
	}
	return read, nil
}

// retiredCurrencies are the currencies nothing reads with these activities open, each
// with the one it is given as: every voucher but the current one, and the ones the open
// missions pay whose item is that of a currency that is read.
func retiredCurrencies(open []uint32, activities map[uint32]map[string]json.RawMessage, awards map[uint32][][]int, ticket uint32) (map[uint32]uint32, error) {
	raw, err := tableWithRuns("player_resource")
	if err != nil {
		return nil, err
	}
	currencies, err := rows[currencyRow](raw)
	if err != nil {
		return nil, err
	}
	read, err := currenciesRead(open, activities)
	if err != nil {
		return nil, err
	}
	retired := map[uint32]uint32{}
	for id, row := range currencies {
		if ticket != 0 && id != ticket && strings.HasPrefix(row.Name, "skinTicket") {
			retired[id] = ticket
		}
	}
	twins := map[uint32]uint32{} // by item: the one that is read
	for id := range read {
		if item := currencies[id].Item; id >= firstEventCurrency && item != 0 {
			twins[item] = max(twins[item], id)
		}
	}
	for _, activity := range open {
		for task := range numbersIn(activities[activity]["config_data"]) {
			for _, award := range awards[task] {
				if len(award) >= 3 && award[0] == dropKindItem && twins[uint32(award[1])] != 0 {
					for id, row := range currencies {
						if row.Item == uint32(award[1]) && id >= firstEventCurrency && !read[id] {
							retired[id] = twins[row.Item]
						}
					}
				}
				if len(award) < 3 || award[0] != dropKindResource || award[1] < firstEventCurrency {
					continue
				}
				paid := uint32(award[1])
				if twin := twins[currencies[paid].Item]; twin != 0 && !read[paid] {
					retired[paid] = twin
				}
			}
		}
	}
	return retired, nil
}

// currencyTaskRules make the tasks of the open activities that pay a retired currency,
// as itself or as its item, pay the one that is read.
func currencyTaskRules(rotation string, open []uint32, activities map[uint32]map[string]json.RawMessage, ticket uint32) ([]Rule, error) {
	awards, err := missionAwards()
	if err != nil {
		return nil, err
	}
	retired, err := retiredCurrencies(open, activities, awards, ticket)
	if err != nil || len(retired) == 0 {
		return nil, err
	}
	raw, err := tableWithRuns("player_resource")
	if err != nil {
		return nil, err
	}
	currencies, err := rows[currencyRow](raw)
	if err != nil {
		return nil, err
	}
	faces := map[int]uint32{} // the item of each
	for old, now := range retired {
		if item := currencies[old].Item; item != 0 {
			faces[int(item)] = now
		}
	}
	changed := map[uint32]bool{}
	var rules []Rule
	for _, activity := range open {
		for id := range numbersIn(activities[activity]["config_data"]) {
			if changed[id] {
				continue
			}
			paid := slices.Clone(awards[id])
			for i, award := range paid {
				if len(award) < 3 || award[1] < 0 {
					continue
				}
				now := uint32(0)
				switch award[0] {
				case dropKindResource:
					now = retired[uint32(award[1])]
				case dropKindItem:
					now = faces[award[1]]
				}
				if now != 0 {
					paid[i] = append([]int{dropKindResource, int(now)}, award[2:]...)
					changed[id] = true
				}
			}
			if !changed[id] {
				continue
			}
			set, err := json.Marshal(paid)
			if err != nil {
				return nil, err
			}
			rules = append(rules, Rule{
				Comment: "rotation " + rotation + ": the currency the game counts",
				IDs:     []uint32{id},
				Set:     map[string]json.RawMessage{"award_display": set},
			})
		}
	}
	slices.SortFunc(rules, func(a, b Rule) int { return cmp.Compare(a.IDs[0], b.IDs[0]) })
	return rules, nil
}

// RetiredCurrencies are the ones a rotation's missions paid and nothing it opens
// reads, each with the one it is given as.
func RetiredCurrencies(rotation RotationEntry) (map[uint32]uint32, error) {
	raw, err := tableWithRuns("activity_template")
	if err != nil {
		return nil, err
	}
	activities, err := rows[map[string]json.RawMessage](raw)
	if err != nil {
		return nil, err
	}
	outfits, err := shopOutfits()
	if err != nil {
		return nil, err
	}
	awards, err := missionAwards()
	if err != nil {
		return nil, err
	}
	var open []uint32
	for _, event := range rotation.Events {
		open = append(open, event.Activities...)
	}
	return retiredCurrencies(open, activities, awards, outfits[newestRental(outfits)].Ticket)
}
