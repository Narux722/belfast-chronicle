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
	got := limitedOutfits(RotationEntry{Events: []RotationEvent{event(2, 1, 3, 4, 5), event(2), event(sale...), {}}}, outfits)
	if want := []uint32{1, 2, 5, 2000}; !slices.Equal(got, want) {
		t.Errorf("limited outfits %v, want %v", got, want)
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
// each rotation has for a limited time are its events' own.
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
	want := map[string]int{"h03": 10, "h04": 13, "r01": 2, "r02": 7, "r04": 7, "r06": 1, "r08": 6, "r09": 6, "r10": 8, "r12": 23,
		"r13": 44, // Black Friday brought about three hundred back: only its three new ones
		"r14": 10}
	for _, rotation := range config.Rotations {
		limited := limitedOutfits(rotation, outfits)
		if len(limited) != want[rotation.ID] {
			t.Errorf("%s: %d limited outfits, want %d", rotation.ID, len(limited), want[rotation.ID])
		}
		if rotation.ID == "r14" && !slices.Equal(limited, []uint32{71431, 71432, 71433, 71434, 71435, 71436, 71437, 90573, 90574, 90575}) {
			t.Errorf("r14: %v", limited)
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
