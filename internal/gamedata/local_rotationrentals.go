//go:build !core

package gamedata

// The outfits for rent of a rotation. Each run of an event had its own, three or
// so for a couple of weeks, paid with a voucher of its own that the event gave for
// logging in. The client keeps the dates of the last run of each row, and
// rental_runs.json the ones of the runs before, so a rotation rents the ones that
// came out in its period (RotationPeriod), all of them in its window. An event may
// name rows of another time, the ones of its rerun: those are of the rotation of
// their time. A skin that was rented more than once is there once. The client's
// own current ones are closed when they aren't among them, and so is the entrance
// in a rotation without any (the first one: the outfits for rent began in
// September 2019).
//
// The game counts and spends one voucher, the current one (gameset skin_ticket
// [client: model/vo/player.lua getSkinTicket]): the rotation's outfits cost that
// one, and the tasks of its open activities that gave another give it.

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"sync"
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

// rentalRunsFile are the runs of the outfits for rent the client no longer has
// the dates of.
const rentalRunsFile = "rental_runs.json"

// rentalRun is an outfit put up for rent: its shop_template row, when, and which
// skin.
type rentalRun struct {
	row   uint32
	start time.Time
	skin  uint32
}

// earlierRentals are rental_runs.json's. Read once; a broken file is logged and
// left out.
var earlierRentals = sync.OnceValue(func() []rentalRun {
	raw, err := os.ReadFile(ServerFilePath(rentalRunsFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	var runs []rentalRun
	if err == nil {
		runs, err = readRentalRuns(raw)
	}
	if err != nil {
		logOverride("Rotation", fmt.Sprintf("%s: %v (left out)", rentalRunsFile, err), logger.LOG_LEVEL_ERROR)
	}
	return runs
})

// readRentalRuns reads the file. A row rents the skin the client's table says but
// for the ones the run names (outfits), so those have none here.
func readRentalRuns(raw []byte) ([]rentalRun, error) {
	var file struct {
		Enabled bool `json:"enabled"`
		Runs    []struct {
			Start   string            `json:"start"`
			Rows    []uint32          `json:"rows"`
			Outfits map[string]uint32 `json:"outfits"`
		} `json:"runs"`
	}
	if err := DecodeStrict(raw, &file); err != nil || !file.Enabled {
		return nil, err
	}
	var runs []rentalRun
	for _, run := range file.Runs {
		start, err := time.ParseInLocation(time.DateOnly, run.Start, Zone())
		if err != nil {
			return nil, err
		}
		for _, row := range run.Rows {
			runs = append(runs, rentalRun{row, start, run.Outfits[strconv.FormatUint(uint64(row), 10)]})
		}
	}
	return runs, nil
}

// rotationRentals are the ones rotation rents: the runs of its period, the
// client's and the earlier ones. The last event of a rotation may come out after
// the next one starts: the rows it names are its own.
func rotationRentals(config RotationConfig, rotation RotationEntry, rentals map[uint32]shopOutfit, earlier []rentalRun) []rentalRun {
	named := map[uint32]bool{} // whether by this rotation
	for _, other := range config.Rotations {
		first, last, _ := rotationReleases(other)
		for _, event := range other.Events {
			for _, id := range event.Tables["shop_template"] {
				if day := rentals[id].Time.Start; !day.IsZero() && !day.Before(first) && !day.After(last) {
					named[id] = named[id] || other.ID == rotation.ID
				}
			}
		}
	}
	start, end, dated := RotationPeriod(config, rotation)
	inPeriod := func(day time.Time) bool { return dated && !day.Before(start) && day.Before(end) }
	var runs []rentalRun
	for id, row := range rentals {
		own, taken := named[id]
		if own || !taken && inPeriod(row.Time.Start) {
			runs = append(runs, rentalRun{id, row.Time.Start, row.Skin[0]})
		}
	}
	for _, run := range earlier {
		row, known := rentals[run.row]
		if !known || !inPeriod(run.start) {
			continue
		}
		if run.skin == 0 {
			run.skin = row.Skin[0]
		}
		runs = append(runs, run)
	}
	// the last time each was rented; a row rents one skin
	slices.SortFunc(runs, func(a, b rentalRun) int {
		return cmp.Or(b.start.Compare(a.start), cmp.Compare(a.row, b.row))
	})
	var once []rentalRun
	skins, used := map[uint32]bool{}, map[uint32]bool{}
	for _, run := range runs {
		if !skins[run.skin] && !used[run.row] {
			skins[run.skin], used[run.row] = true, true
			once = append(once, run)
		}
	}
	slices.SortFunc(once, func(a, b rentalRun) int { return cmp.Compare(a.row, b.row) })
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
	var rented []uint32
	for _, run := range rotationRentals(config, rotation, rentals, earlierRentals()) {
		rented = append(rented, run.row)
		if run.skin == rentals[run.row].Skin[0] {
			continue
		}
		skin, err := json.Marshal([]uint32{run.skin})
		if err != nil {
			return nil, err
		}
		rules["shop_template"] = append(rules["shop_template"], Rule{
			Comment: "rotation " + rotation.ID + ": what a row for rent was at the time",
			IDs:     []uint32{run.row},
			Set:     map[string]json.RawMessage{"effect_args": skin},
		})
	}
	if len(rented) > 0 {
		cost, err := json.Marshal(ticket)
		if err != nil {
			return nil, err
		}
		rules["shop_template"] = append(rules["shop_template"], Rule{
			Comment: "rotation " + rotation.ID + ": its outfits for rent",
			IDs:     rented,
			// one voucher each: a row of 2019 says 120 today and said 1
			Set: map[string]json.RawMessage{"time": window, "resource_type": cost, "resource_num": json.RawMessage("1")},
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
