//go:build !core

package gamedata

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestLocal_Rotation_MovesTheDateOfAPage(t *testing.T) {
	rows := map[uint32]map[string]json.RawMessage{}
	for id, client := range map[uint32]string{
		30853: `[[[2022, 11, 30], [23, 59, 59]], 30854]`, // Black Friday: the day its sale ends
		1:     `[[[2022, 5, 26], [0, 0, 0]], [[2022, 6, 8], [23, 59, 59]]]`,
		2:     `["https://example.org", [[[2022, 5, 26], [0, 0, 0]], [[2022, 6, 8], [23, 59, 59]]]]`,
		3:     `{"shopItemID": 71431}`,
		4:     `""`,
		5:     `[[1, 2, 3], [4, 5, 6]]`, // lists of three that aren't a date
	} {
		rows[id] = map[string]json.RawMessage{"config_client": json.RawMessage(client)}
	}
	end := [2][3]int{{2027, 12, 17}, {23, 59, 59}}
	rules := pageDates("r01", []uint32{30853, 2, 3, 4, 5, 6}, rows, end)
	if len(rules) != 1 || len(rules[0].IDs) != 1 || rules[0].IDs[0] != 30853 {
		t.Fatalf("rules: %+v", rules)
	}
	if got, want := string(rules[0].Set["config_client"]), `[[[2027,12,17],[23,59,59]],30854]`; got != want {
		t.Errorf("config_client %s, want %s", got, want)
	}
}

func TestLocal_Rotation_SkinsItsPagesLookAt(t *testing.T) {
	row := func(page, client string) map[string]json.RawMessage {
		return map[string]json.RawMessage{"page_info": json.RawMessage(page), "config_client": json.RawMessage(client)}
	}
	rows := map[uint32]map[string]json.RawMessage{
		51211: row(`{"class_name": "BlackSunMainPage", "ui_name": "BlackSunMainPage"}`, `{"shopItemID": 71431, "PT_ACT": 51217}`),
		50013: row(`{"class_name": "ZengKeMainPage", "ui_name": "ZengKeMainPage"}`, `""`),
		30853: row(`{"class_name": "BlackFridayWithSignInPage"}`, `[[[2022, 11, 30], [23, 59, 59]], 30854]`),
		51214: row(`""`, `{"rate_tip": []}`),
		51402: row(`{"class_name": "VeritasAcademyMainPage"}`, `{"shopItemID": 71427}`), // not open
	}
	if got := pageSkins([]uint32{51211, 50013, 30853, 51214, 99}, rows); !slices.Equal(got, []uint32{71151, 71431}) {
		t.Errorf("skins %v", got)
	}
}
