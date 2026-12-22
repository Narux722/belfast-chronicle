package game

// The night of chapters 14 and 16 and the sea fog of 14-4 (weather_grids).

import (
	"context"
	"maps"
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// weatherOf is the weather of each cell of the map: its flags with a
// weather_data_template row.
func weatherOf(list []*protobuf.CELLFLAG) map[[2]uint32][]uint32 {
	weather := map[[2]uint32][]uint32{}
	for _, flags := range list {
		var found []uint32
		for _, flag := range flags.GetFlagList() {
			if slices.Contains(weatherFlags, flag) {
				found = append(found, flag)
			}
		}
		if len(found) > 0 {
			weather[[2]uint32{flags.GetPos().GetRow(), flags.GetPos().GetColumn()}] = found
		}
	}
	return weather
}

// TestOracle_Map_WeatherFlags: the weather flags are the client's
// weather_data_template rows.
func TestOracle_Map_WeatherFlags(t *testing.T) {
	var ids []uint32
	for _, id := range numericKeys(tableClient(t, "weather_data_template")) {
		ids = append(ids, uint32(id))
	}
	slices.Sort(ids)
	if !slices.Equal(ids, weatherFlags) {
		t.Errorf("weather %v, the client's %v", weatherFlags, ids)
	}
}

// TestEngine_Map_Night: chapter 14 and 16-1 and 16-2 are at night on every
// cell, in both modes; no other stage of the campaign has weather.
func TestEngine_Map_Night(t *testing.T) {
	official(t)
	night := []uint32{1401, 1402, 1403, 1404, 1601, 1602, 11401, 11402, 11403, 11404}
	for _, id := range slices.Sorted(maps.Keys(chapterTemplates)) {
		if want := slices.Contains(night, id); (len(chapterTemplates[id].weather) > 0) != want {
			t.Errorf("%d has weather: %v", id, !want)
		}
	}
	for _, id := range night {
		for _, loop := range []bool{false, true} {
			session := stageLaidOut(t, id, loop)
			weather := weatherOf(session.info.GetCellFlagList())
			for _, grid := range session.template.grids {
				if !slices.Contains(weather[[2]uint32{grid.row, grid.column}], 101) {
					t.Fatalf("%d loop %v: (%d, %d) isn't at night: %v", id, loop, grid.row, grid.column, weather[[2]uint32{grid.row, grid.column}])
				}
			}
			if len(session.takeNewWeather()) != 0 {
				t.Errorf("%d: the map that opens has weather still to tell", id)
			}
		}
	}
}

// TestEngine_Map_SeaFog: 14-4's sea fog lies over the night on its cells and
// moves with each of its waves; SC_13105 tells the cells it leaves and the
// ones it comes to, with the flags they keep.
func TestEngine_Map_SeaFog(t *testing.T) {
	official(t)
	session := stageLaidOut(t, 1404, false)
	fog := func() [][2]uint32 {
		var cells [][2]uint32
		for at, flags := range weatherOf(session.info.GetCellFlagList()) {
			if !slices.Contains(flags, 101) {
				t.Errorf("%v without the night: %v", at, flags)
			}
			if slices.Contains(flags, 102) {
				cells = append(cells, at)
			}
		}
		slices.SortFunc(cells, func(a, b [2]uint32) int { return slices.Compare(a[:], b[:]) })
		return cells
	}
	// weather_grids' cells of each wave, on the cells the map has
	want := [][][2]uint32{
		{{2, 3}, {2, 4}, {3, 4}, {4, 4}, {7, 2}, {7, 3}, {8, 2}, {8, 3}},
		{{6, 2}, {7, 2}, {7, 3}, {7, 8}, {7, 9}, {8, 3}, {8, 7}, {8, 8}, {8, 9}, {9, 9}},
		{{1, 1}, {2, 1}, {2, 2}, {3, 1}, {4, 6}, {4, 7}, {5, 6}, {5, 7}, {6, 6}, {6, 7}, {8, 9}, {8, 10}, {9, 10}},
	}
	at := fog()
	if !slices.Equal(at, want[0]) {
		t.Fatalf("the fog at the start: %v", at)
	}
	for wave := 1; wave <= 5; wave++ {
		before := at
		standing := escortCells(session)
		beatCell(t, session, session.info.MainGroupList[0], standing[0][0], standing[0][1])
		at = fog()
		if len(at) == 0 || slices.Equal(at, before) {
			t.Errorf("after battle %d the fog didn't move: %v", wave, at)
		}
		if wave < len(want) && !slices.Equal(at, want[wave]) {
			t.Errorf("after battle %d the fog is on %v (%v)", wave, at, want[wave])
		}
		told := weatherOf(session.takeNewWeather())
		for _, cell := range slices.Concat(before, at) {
			if flags := told[cell]; !slices.Contains(flags, 101) || slices.Contains(flags, 102) != slices.Contains(at, cell) {
				t.Errorf("after battle %d the client hears %v of %v", wave, flags, cell)
			}
		}
	}
	// the boss's cells keep their own flag
	for _, flags := range session.info.GetCellFlagList() {
		if session.cell(flags.GetPos().GetRow(), flags.GetPos().GetColumn()) == nil {
			t.Errorf("a flag on %v, which the map doesn't have", flags.GetPos())
		}
	}
	standing := escortCells(session)
	beatCell(t, session, session.info.MainGroupList[0], standing[0][0], standing[0][1])
	if told := session.takeNewWeather(); len(told) != 0 {
		t.Errorf("after the last wave the weather changed: %v", told)
	}
}

// TestEngine_Map_WeatherSent: the sortie's reply and SC_13105 carry the
// weather, and it is kept with the sortie.
func TestEngine_Map_WeatherSent(t *testing.T) {
	official(t)
	ctx := context.Background()
	template := chapterTemplates[1404]
	ambush, airAttack := template.isAmbush, template.isAirAttack
	template.isAmbush, template.isAirAttack = false, false
	t.Cleanup(func() { template.isAmbush, template.isAirAttack = ambush, airAttack })
	game, cmd, fleet := sortieOfTest(t, 1404, []uint32{101171, 101031}, 0)
	session, err := loadChapter(ctx, game.DB.Queries, cmd)
	if err != nil {
		t.Fatal(err)
	}
	if got := weatherOf(session.info.GetCellFlagList()); len(got) != len(template.grids) {
		t.Fatalf("the sortie has the weather of %d cells of %d", len(got), len(template.grids))
	}
	enemies, _ := session.reach(session.info.MainGroupList[0])
	reply := winAt(t, game, cmd, fleet, enemies[0])
	if len(reply.GetCellFlagList()) == 0 {
		t.Error("SC_13105 doesn't tell the fog moved")
	}
	loaded, err := loadChapter(ctx, game.DB.Queries, cmd)
	if err != nil {
		t.Fatal(err)
	}
	now := weatherOf(loaded.info.GetCellFlagList())
	for _, flags := range reply.GetCellFlagList() {
		at := [2]uint32{flags.GetPos().GetRow(), flags.GetPos().GetColumn()}
		if !slices.Equal(now[at], weatherOf([]*protobuf.CELLFLAG{proto.CloneOf(flags)})[at]) {
			t.Errorf("%v: the client hears %v and the sortie keeps %v", at, flags.GetFlagList(), now[at])
		}
	}
}
