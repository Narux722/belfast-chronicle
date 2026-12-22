//go:build !core

package gamedata

import (
	"encoding/json"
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
		{ID: "a", Events: []RotationEvent{event("2024-11-21"), event("2025-02-01")}},
		{ID: "b", Events: []RotationEvent{event("2025-04-24", 20)}}, // names one of c's period
		{ID: "c", Events: []RotationEvent{event("2026-12-01", 30, 31)}},
	}}
	rentals := map[uint32]shopOutfit{
		10: rental("2024-11-21", 443, 1), 11: rental("2025-01-16", 465, 2), 12: rental("2025-03-01", 475, 1), // the skin 1 again
		13: rental("2025-04-24", 491, 3),
		20: rental("2026-12-03", 786, 4),
		30: rental("2026-12-16", 794, 5), 31: rental("2026-12-16", 794, 6),
	}
	for id, want := range map[string][]uint32{
		"old": nil,      // none came out in its period
		"a":   {11, 12}, // the skin 1 once, the last time it was rented
		"b":   {13, 20},
		"c":   {30, 31},
	} {
		rotation, _ := config.Find(id)
		if got := rotationRentals(config, rotation, rentals); !slices.Equal(got, want) {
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
// but the one of the end of 2020 has outfits for rent, each skin once, and shows
// their entrance; what r14 rents are the ones of its event. The voucher they cost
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
		rented := rotationRentals(config, rotation, rentals)
		skins := map[uint32]bool{}
		for _, id := range rented {
			skins[rentals[id].Skin[0]] = true
		}
		if len(rented) == 0 && rotation.ID != "h03" || len(skins) != len(rented) {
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
		if rotation.ID == "r14" && !slices.Equal(rented, []uint32{90573, 90574, 90575}) {
			t.Errorf("r14 rents %v", rented)
		}
		var open []uint32
		for _, event := range rotation.Events {
			open = append(open, event.Activities...)
		}
		tasks, err := ticketTaskRules(rotation.ID, open, activities, rentals, ticket)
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
