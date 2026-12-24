//go:build !core

package game

import (
	"encoding/json"
	"testing"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// TestLocal_Rotation_ColoringNamesItsScreen: the client picks the screen of a
// coloring book by the activity's config_client.ui; without it, it opens the
// book of 2026 with another event's pictures. Every book a rotation opens
// names its own. The two of 2022 (4499 and 4574), which came without one, are
// of the pictures of the first runs (30415 and 30133), each in its own window:
// the client keeps the one of the last run, whose letters and dates aren't the
// first one's.
func TestLocal_Rotation_ColoringNamesItsScreen(t *testing.T) {
	type book struct {
		ID       uint32          `json:"id"`
		Type     uint32          `json:"type"`
		Client   json.RawMessage `json:"config_client"`
		Pictures json.RawMessage `json:"config_data"`
	}
	rows, err := gamedata.Table[book]("activity_template")
	if err != nil {
		t.Fatal(err)
	}
	screen := func(id uint32) string {
		var client struct {
			UI string `json:"ui"`
		}
		_ = json.Unmarshal(rows[id].Client, &client) // a row without one has ""
		return client.UI
	}
	books := 0
	for _, id := range []uint32{4499, 4574, 4661, 4890, 5189, 5780, 50414} {
		if rows[id].Type != activityTypeColoring {
			t.Fatalf("%d is no coloring book: type %d", id, rows[id].Type)
		}
		books++
		if screen(id) == "" {
			t.Errorf("%d names no screen", id)
		}
	}
	if books == 0 {
		t.Fatal("no coloring book looked at")
	}
	pictures := func(id uint32) (cells [][][3]uint32) {
		var pairs [][]uint32
		if err := json.Unmarshal(rows[id].Pictures, &pairs); err != nil {
			t.Fatalf("%d: %v", id, err)
		}
		for _, pair := range pairs {
			if group := coloringGroups[pair[0]]; !group.customised() {
				cells = append(cells, group.Cells)
			}
		}
		return cells
	}
	for rerun, first := range map[uint32]uint32{4499: 30415, 4574: 30133} {
		a, b := pictures(rerun), pictures(first)
		x, _ := json.Marshal(a)
		y, _ := json.Marshal(b)
		if len(a) == 0 || string(x) != string(y) {
			t.Errorf("%d: not the pictures of %d", rerun, first)
		}
		if screen(rerun) == "" || screen(first) == "" || screen(rerun) == screen(first) {
			t.Errorf("%d opens %q and its first run, %d, opens %q", rerun, screen(rerun), first, screen(first))
		}
	}
}

// TestLocal_Rotation_ColoringPicturesPay: every picture of the coloring books a rotation
// opens gives something when it is finished. The tables pair each with an award only the
// official server knew, and those of r02, r06, r07, r08 and r09 had none here: Dreams of
// Love and Peace didn't give Little Illustrious.
func TestLocal_Rotation_ColoringPicturesPay(t *testing.T) {
	books, rotations := 0, openedByRotations(t)
	for id, rotation := range rotations {
		config := activityConfigs[id]
		if config.Type != activityTypeColoring {
			continue
		}
		books++
		var pairs [][]uint32
		if err := json.Unmarshal(config.ConfigData, &pairs); err != nil {
			t.Fatalf("%d: %v", id, err)
		}
		for n, pair := range pairs {
			if len(pair) < 2 || pair[1] == 0 { // the blank page of the old books has no award
				continue
			}
			if len(coloringAwards[pair[1]].draw()) == 0 {
				t.Errorf("%d (%s): picture %d (%d) gives nothing", id, rotation, n+1, pair[1])
			}
		}
	}
	if books < 8 {
		t.Errorf("only %d coloring books in the rotations", books)
	}
	// a voucher to rent an outfit is the one in use
	settings, err := gamedata.Gameset()
	if err != nil {
		t.Fatal(err)
	}
	if drops := coloringAwards[99932].draw(); len(drops) != 1 || drops[0].GetType() != dropTypeResource || drops[0].GetId() != settings["skin_ticket"] {
		t.Errorf("the first picture of Fanclub Sleepover: %v", drops)
	}
}
