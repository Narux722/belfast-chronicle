//go:build !core

package gamedata

import (
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestLocal_Rotation_LimitedOutfits(t *testing.T) {
	dated := Window{Start: time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC)}
	outfits := map[uint32]shopOutfit{
		1: {Genre: genreSoldOutfit, Time: dated, Tag: 1},
		2: {Genre: genreSoldOutfit, Time: dated, Tag: outfitTagNew},
		3: {Genre: genreRentalOutfit, Time: dated, Ticket: 786},
		5: {Genre: genreRentalOutfit, Time: Window{Start: dated.Start.AddDate(0, 0, 27)}, Ticket: 794}, // the newest: its voucher is the one the game counts
	}
	sale := []uint32{2000}
	outfits[2000] = shopOutfit{Genre: genreSoldOutfit, Time: dated, Tag: outfitTagNew}
	for id := uint32(1000); id <= 1000+returningSale; id++ {
		outfits[id] = shopOutfit{Genre: genreSoldOutfit, Time: dated, Tag: 1}
		sale = append(sale, id)
	}
	event := func(shop ...uint32) RotationEvent {
		return RotationEvent{Tables: map[string][]uint32{"shop_template": shop}}
	}
	// 4 has no dates in the client, so it isn't among the outfits
	got := limitedOutfits(RotationConfig{}, RotationEntry{Events: []RotationEvent{event(2, 1, 3, 4, 5), event(2), event(sale...), {}}}, outfits, nil)
	if want := []uint32{1, 2, 5, 2000}; !slices.Equal(got, want) {
		t.Errorf("limited outfits %v, want %v", got, want)
	}
	// with their releases: 1 came out in the rotation's time and no event names it, 2
	// before it, and of 2000 nothing is known
	at := func(date string) time.Time { return day(t, date) }
	own, next := event(2, 2000), event()
	own.OfficialStart, next.OfficialStart = "2022-07-21", "2022-11-24"
	config := RotationConfig{Rotations: []RotationEntry{{ID: "r03", Events: []RotationEvent{own}}, {ID: "r04", Events: []RotationEvent{next}}}}
	releases := map[uint32]time.Time{1: at("2022-09-15"), 2: at("2020-08-27"), 1000: at("2022-11-24")}
	for i, want := range [][]uint32{{1, 2000}, {1000}} {
		if got := limitedOutfits(config, config.Rotations[i], outfits, releases); !slices.Equal(got, want) {
			t.Errorf("%s: limited outfits %v, want %v", config.Rotations[i].ID, got, want)
		}
	}
}

func TestLocal_Rotation_WindowOver(t *testing.T) {
	end := [2][3]int{{2027, 12, 15}, {23, 59, 59}}
	at := time.Date(2027, 12, 15, 23, 59, 59, 0, Zone())
	if windowOver(end, at.Add(-time.Second)) || !windowOver(end, at) {
		t.Error("a window is over at its end, not before")
	}
	if windowOver(rotationEnd, at) {
		t.Error("a rotation without an end is over")
	}
}

// TestLocal_Rotation_EachLimitsItsOutfits: with the data of the repo, the outfits
// each rotation has for a limited time are the ones that came out in its time: in
// r11 the two of Atelier Yumia that r04 had for its rerun's sake.
func TestLocal_Rotation_EachLimitsItsOutfits(t *testing.T) {
	t.Setenv("BELFAST_DATA", filepath.Join("..", "..", "data"))
	config, _, ok, err := ReadRotation()
	if err != nil || !ok {
		t.Skip("no rotations in this data", err)
	}
	outfits, err := shopOutfits()
	if err != nil {
		t.Fatal(err)
	}
	if got := outfits[newestRental(outfits)].Ticket; got != 794 {
		t.Errorf("the voucher of the newest outfit for rent: %d", got)
	}
	// the outfits of its time, and r16's three for rent, which cost today's voucher
	want := map[string]int{"h01": 20, "h02": 146, "h03": 134, "h04": 75, "r01": 98, "r02": 90, "r03": 54, "r04": 63, "r05": 41, "r06": 33, "r07": 58,
		"r08": 50, "r09": 27, "r10": 54, "r11": 38, "r12": 56, "r13": 64, "r14": 34,
		"r15": 50, // Black Friday brought about three hundred back: only its new ones
		"r16": 10}
	for _, rotation := range config.Rotations {
		limited := limitedOutfits(config, rotation, outfits, outfitReleases())
		if len(limited) != want[rotation.ID] {
			t.Errorf("%s: %d limited outfits, want %d", rotation.ID, len(limited), want[rotation.ID])
		}
		for row, own := range map[uint32]string{71163: "r11", 71164: "r11"} {
			if slices.Contains(limited, row) != (rotation.ID == own) {
				t.Errorf("%s: the outfit %d is of %s", rotation.ID, row, own)
			}
		}
		if rotation.ID == "r16" && !slices.Equal(limited, []uint32{71431, 71432, 71433, 71434, 71435, 71436, 71437, 90573, 90574, 90575}) {
			t.Errorf("r16: %v", limited)
		}
	}
}

// TestLocal_Rotation_RentalEntrance: the events bar shows "Rental Outfits" by one
// row of activity_banner, which gets the rotation's window.
func TestLocal_Rotation_RentalEntrance(t *testing.T) {
	t.Setenv("BELFAST_DATA", filepath.Join("..", "..", "data"))
	rules, err := rentalEntrance("r00", []byte(`"stop"`))
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 1 || !slices.Equal(rules[0].IDs, []uint32{99}) || string(rules[0].Set["time"]) != `"stop"` {
		t.Errorf("rules %+v", rules)
	}
}
