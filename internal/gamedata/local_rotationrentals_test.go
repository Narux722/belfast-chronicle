//go:build !core

package gamedata

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// rental is an outfit for rent from start on, for a week.
func rental(start string, ticket, skin uint32) shopOutfit {
	day, err := time.ParseInLocation(time.DateOnly, start, Zone())
	if err != nil {
		panic(err)
	}
	return shopOutfit{Genre: genreRentalOutfit, Time: Window{Start: day, End: day.AddDate(0, 0, 7)}, Ticket: ticket, Skin: []uint32{skin}}
}

func TestLocal_Rotation_OutfitsForRent(t *testing.T) {
	event := func(start string, shop ...uint32) RotationEvent {
		return RotationEvent{OfficialStart: start, Tables: map[string][]uint32{"shop_template": shop}}
	}
	config := RotationConfig{Rotations: []RotationEntry{
		{ID: "old", Events: []RotationEvent{event("2018-09-30")}},
		{ID: "a", Events: []RotationEvent{event("2024-11-21"), event("2025-02-01", 13)}}, // names one of b's time, its rerun's
		{ID: "b", Events: []RotationEvent{event("2025-04-24"), event("2026-12-03", 20)}}, // its last event, in c's period
		{ID: "c", Events: []RotationEvent{event("2026-12-01", 30, 31)}},
	}}
	rentals := map[uint32]shopOutfit{
		10: rental("2024-11-21", 443, 1), 11: rental("2025-01-16", 465, 2), 12: rental("2025-03-01", 475, 1), // the skin 1 again
		13: rental("2025-04-24", 491, 3),
		20: rental("2026-12-03", 786, 4),
		30: rental("2026-12-16", 794, 5), 31: rental("2026-12-16", 794, 6),
		40: {Genre: genreRentalOutfit, Ticket: 136, Skin: []uint32{7}}, // without dates today
	}
	day := func(start string) time.Time { return rental(start, 0, 0).Time.Start }
	earlier := []rentalRun{
		{40, day("2018-10-01"), 0},
		{13, day("2018-11-01"), 8}, // another skin then
		{11, day("2024-12-01"), 0}, // rented again later in the same rotation
		{99, day("2024-12-01"), 9}, // no such row
	}
	for id, want := range map[string][][2]uint32{
		"old": {{13, 8}, {40, 7}}, // only what the client forgot
		"a":   {{11, 2}, {12, 1}}, // the skin 1 once, the last time it was rented
		"b":   {{13, 3}, {20, 4}},
		"c":   {{30, 5}, {31, 6}},
	} {
		rotation, _ := config.Find(id)
		var got [][2]uint32
		for _, run := range rotationRentals(config, rotation, rentals, earlier) {
			got = append(got, [2]uint32{run.row, run.skin})
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s rents %v, want %v", id, got, want)
		}
	}
	if got := rentals[newestRental(rentals)].Ticket; got != 794 {
		t.Errorf("the voucher the game counts: %d", got)
	}
}

func TestLocal_Rotation_NumbersOfATable(t *testing.T) {
	for raw, want := range map[string][]uint32{
		`[29215, 29216]`:                  {29215, 29216},
		`[[1, [2]], {"a": [3, -4, 1.5]}]`: {1, 2, 3},
		`""`:                              nil,
	} {
		var got []uint32
		for number := range numbersIn(json.RawMessage(raw)) {
			got = append(got, number)
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", raw, got, want)
		}
	}
}

// TestLocal_Rotation_EachRentsOutfits: with the data of the repo, every rotation
// but the first, of before there were any, has outfits for rent, each skin once
// and for one voucher, and shows their entrance; what r20 rents are the ones of
// its event, and r07, Taihou's of "A Text From Taihou", on a row that rents
// another today. The voucher they cost
// is the one the game counts (gameset skin_ticket), which the tasks of its
// activities that gave another give.
func TestLocal_Rotation_EachRentsOutfits(t *testing.T) {
	t.Setenv("BELFAST_DATA", filepath.Join("..", "..", "data"))
	config, _, ok, err := ReadRotation()
	if err != nil || !ok {
		t.Skip("no rotations in this data", err)
	}
	outfits, err := shopOutfits()
	if err != nil {
		t.Fatal(err)
	}
	rentals := rentalOutfits(outfits)
	raw, err := tableWithRuns("activity_template")
	if err != nil {
		t.Fatal(err)
	}
	activities, err := rows[map[string]json.RawMessage](raw)
	if err != nil {
		t.Fatal(err)
	}
	ticket := rentals[newestRental(rentals)].Ticket
	var settings map[string]struct {
		Value uint32 `json:"key_value"`
	}
	if raw, err = os.ReadFile(filepath.Join(RegionDir(), "server", "overlay", "gameset.json")); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &settings); err != nil {
		t.Fatal(err)
	}
	if got := settings["skin_ticket"].Value; got != ticket {
		t.Errorf("the outfits for rent cost %d and the game counts %d", ticket, got)
	}
	given := 0
	for _, rotation := range config.Rotations {
		var rented []uint32
		skins := map[uint32]bool{}
		for _, run := range rotationRentals(config, rotation, rentals, earlierRentals()) {
			rented = append(rented, run.row)
			skins[run.skin] = true
		}
		if (len(rented) == 0) != (rotation.ID == "r01") || len(skins) != len(rented) {
			t.Errorf("%s rents %d outfits of %d skins", rotation.ID, len(rented), len(skins))
		}
		rules, err := rentalRules(config, rotation, nil, activities, outfits, json.RawMessage(`"window"`), day(t, "2026-12-22"))
		if err != nil {
			t.Fatal(err)
		}
		entrance := `"window"`
		if len(rented) == 0 {
			entrance = `"stop"`
		}
		if banner := rules["activity_banner"]; len(banner) != 1 || string(banner[0].Set["time"]) != entrance {
			t.Errorf("%s: the entrance %+v, want %s", rotation.ID, banner, entrance)
		}
		set := map[uint32]map[string]string{} // what the rules leave in each row
		for _, rule := range rules["shop_template"] {
			for _, id := range rule.IDs {
				if set[id] == nil {
					set[id] = map[string]string{}
				}
				for field, value := range rule.Set {
					set[id][field] = string(value)
				}
			}
		}
		for _, id := range rented {
			if set[id]["time"] != `"window"` || set[id]["resource_num"] != "1" || set[id]["resource_type"] != fmt.Sprint(ticket) {
				t.Errorf("%s: the row %d is left with %v", rotation.ID, id, set[id])
			}
		}
		if taihou := set[90155]["effect_args"]; (rotation.ID == "r07") != (taihou == "[307074]") {
			t.Errorf("%s: the row 90155 rents %q", rotation.ID, taihou)
		}
		if rotation.ID == "r20" && !slices.Equal(rented, []uint32{90573, 90574, 90575, 90579, 90580, 90581}) {
			t.Errorf("r20 rents %v", rented)
		}
		var open []uint32
		for _, event := range rotation.Events {
			open = append(open, event.Activities...)
		}
		tasks, err := currencyTaskRules(rotation.ID, open, activities, ticket)
		if err != nil {
			t.Fatal(err)
		}
		given += len(tasks)
		t.Logf("%s: %d outfits for rent, %d tasks with another voucher", rotation.ID, len(rented), len(tasks))
	}
	if given < 50 {
		t.Errorf("only %d tasks of the rotations gave another voucher", given)
	}
}
