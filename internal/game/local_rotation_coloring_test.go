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
// names its own, and the two of 2022 (4499 and 4574), which came without one,
// name the screen their pictures were drawn for: the same pictures as the
// first run's.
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
		if screen(rerun) != screen(first) {
			t.Errorf("%d opens %q, the book of its pictures (%d) %q", rerun, screen(rerun), first, screen(first))
		}
	}
}
