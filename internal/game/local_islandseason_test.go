//go:build !core

package game

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// TestLocal_IslandSeason_StaysOpen: the island's current season, and every
// shop, good and task that ends with it in the client's tables, is open long
// after the day the client closes it.
func TestLocal_IslandSeason_StaysOpen(t *testing.T) {
	later := time.Date(2030, 1, 1, 12, 0, 0, 0, gamedata.Zone())
	if end := islandSeasonEnd(islandSeasons[islandSetInt("season_now")]); !end.After(later) {
		t.Errorf("the current season ends on %s", end)
	}
	// the rest of the tables write their end in another shape
	for _, id := range []uint32{990027, 990028, 990029, 990030, 990031} {
		if _, open := openActivity(id, later); !open {
			t.Errorf("the season's activity %d closes before %s", id, later)
		}
	}
	for _, id := range []uint32{10008, 20008, 30008} {
		rows, err := gamedata.Table[map[string]json.RawMessage]("island_speedup_ticket")
		if err != nil {
			t.Fatal(err)
		}
		var expires [2][3]int
		if json.Unmarshal(rows[id]["expiration_time"], &expires) != nil || expires[0][0] <= 2030 {
			t.Errorf("the season's ticket %d expires on %s", id, rows[id]["expiration_time"])
		}
	}
	for table, field := range map[string]string{
		"island_season": "time", "island_shop_normal_template": "exist_time", "island_shop_goods": "time", "island_task": "unlock_time",
	} {
		rows, err := gamedata.Table[map[string]json.RawMessage](table)
		if err != nil {
			t.Fatal(err)
		}
		open := 0
		for id, row := range rows {
			var window [][][]int
			if json.Unmarshal(row[field], &window) != nil || len(window) != 2 || len(window[1]) == 0 || len(window[1][0]) != 3 {
				continue // always, stop
			}
			switch year := window[1][0][0]; {
			case year == 2027:
				t.Errorf("%s %d still ends with the season: %s", table, id, row[field])
			case year > 2030:
				open++
			}
		}
		if open == 0 {
			t.Errorf("%s: no row stays open with the season", table)
		}
	}
}
