//go:build !core

package gamedata

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// rateUp builds a rate-up notice row (type 26) for the tests.
func rateUp(t *testing.T, start string, client string) (activityRow, map[string]json.RawMessage) {
	t.Helper()
	row := activityRow{Type: activityTypePoolRateUp}
	if start != "" {
		day, err := time.Parse(time.DateOnly, start)
		if err != nil {
			t.Fatal(err)
		}
		row.Time.Start = day
	}
	return row, map[string]json.RawMessage{"config_client": json.RawMessage(client)}
}

// TestLocal_Rotation_ARateUpByPool: of several rate-ups of the same
// permanent pool the newest stays open, with its background, the ships of
// all in its rate_tip (a repeated ship, with the newest's line) and the
// texts of all; the others stay closed. A pool with only one does not change.
func TestLocal_Rotation_ARateUpByPool(t *testing.T) {
	t.Setenv("BELFAST_DATA", t.TempDir()) // without table rules
	official := map[uint32]activityRow{}
	fields := map[uint32]map[string]json.RawMessage{}
	put := func(id uint32, start, client string) {
		official[id], fields[id] = rateUp(t, start, client)
	}
	put(30850, "2022-10-13", `{"id": 1, "bg": "loadingbg/bg_build_1_act", "buildship_tip": "Rate UP for Kazagumo and more!",
		"rate_tip": ["<color=#ffde38>Super Rare</color>：7%", "<color=#d797ff>Elite</color>：12%", "Common：55%",
		"<color=#ffde38>Ryuuhou</color>：2.0%(<color=#92fc63>up!</color>)", " ",
		"<color=#ffde38>Kazagumo</color>：2.0%(<color=#92fc63>up!</color>)",
		"<color=#d797ff>Shirayuki</color>：2.5%(<color=#92fc63>up!</color>)"]}`)
	put(30857, "2022-11-17", `{"id": 1, "bg": "loadingbg/bg_build_rot_30857", "buildship_tip": "Rate UP for Taihou μ and more!",
		"rate_tip": ["<color=#ffde38>Super Rare</color>: 7%", "<color=#d797ff>Elite</color>: 12%", "Common: 30%",
		"<color=#ffde38>Taihou μ </color>: 2.0%(<color=#92FC63>up</color>)",
		"<color=#ffde38>Kazagumo</color>: 1.0%"]}`)
	put(30852, "2022-10-13", `{"id": 2, "buildship_tip": "Allen M. Sumner added", "rate_tip": ["<color=#ffde38>Super Rare</color>：7%"]}`)
	put(30999, "2022-12-01", `{"id": 1, "buildship_tip": "the rotation does not open it", "rate_tip": []}`)
	official[100] = activityRow{Type: activityTypeLimitedBuild}
	fields[100] = map[string]json.RawMessage{"config_client": json.RawMessage(`{"id": 1}`)}
	rotation := RotationEntry{ID: "r07", Events: []RotationEvent{
		{Name: "a", Activities: []uint32{30850, 30852, 100}},
		{Name: "b", Activities: []uint32{30857, 30999, 30850}},
	}}
	opens := func(id uint32) bool { return id != 30999 }

	closed, rules := mergedRateUps(rotation, official, fields, opens)
	if len(closed) != 1 || closed[30850] != 30857 {
		t.Fatalf("closed: %v, wanted 30850 -> 30857", closed)
	}
	if len(rules) != 1 || !slices.Equal(rules[0].IDs, []uint32{30857}) {
		t.Fatalf("rules: %+v, wanted one on 30857", rules)
	}
	var client struct {
		ID   uint32   `json:"id"`
		BG   string   `json:"bg"`
		Text string   `json:"buildship_tip"`
		Tip  []string `json:"rate_tip"`
	}
	if err := json.Unmarshal(rules[0].Set["config_client"], &client); err != nil {
		t.Fatal(err)
	}
	if client.ID != 1 || client.BG != "loadingbg/bg_build_rot_30857" {
		t.Errorf("pool %d and background %q: wanted the newest's", client.ID, client.BG)
	}
	if client.Text != "Rate UP for Taihou μ and more! / Rate UP for Kazagumo and more!" {
		t.Errorf("text: %q", client.Text)
	}
	want := []string{
		"<color=#ffde38>Super Rare</color>: 7%", "<color=#d797ff>Elite</color>: 12%", "Common: 30%",
		"<color=#ffde38>Taihou μ </color>: 2.0%(<color=#92FC63>up</color>)",
		"<color=#ffde38>Kazagumo</color>: 1.0%",
		"<color=#ffde38>Ryuuhou</color>：2.0%(<color=#92fc63>up!</color>)",
		"<color=#d797ff>Shirayuki</color>：2.5%(<color=#92fc63>up!</color>)",
	}
	if !slices.Equal(client.Tip, want) {
		t.Errorf("rate_tip:\n  %q\nwanted\n  %q", client.Tip, want)
	}
}

// TestLocal_Rotation_RateUpsShareTheirRarity: the ships of the notices put
// together that add up to more than their rarity's rate share it, and the
// rate_tip says so; a rarity they fit in keeps its lines as they were. The first
// notice left 2.5% to the other Super Rares and the second nothing: they keep
// 1.25%, and the seven share the 5.75% left.
func TestLocal_Rotation_RateUpsShareTheirRarity(t *testing.T) {
	t.Setenv("BELFAST_DATA", t.TempDir())
	official := map[uint32]activityRow{}
	fields := map[uint32]map[string]json.RawMessage{}
	official[30852], fields[30852] = rateUp(t, "2022-10-13", `{"id": 2, "buildship_tip": "a",
		"rate_tip": ["<color=#ffde38>Super Rare</color>：7%", "<color=#d797ff>Elite</color>：12%", "Common：30%",
		"<color=#ffde38>Howe</color>：2.0%(<color=#92fc63>up!</color>)", " ", "<color=#ffde38>Perseus</color>：2.0%",
		"<color=#ffde38>Hermione</color>：0.5%", "<color=#d797ff>Icarus</color>：2.5%"]}`)
	official[30853], fields[30853] = rateUp(t, "2022-11-17", `{"id": 2, "buildship_tip": "b",
		"rate_tip": ["<color=#ffde38>Super Rare</color>: 7%", "<color=#d797ff>Elite</color>: 12%", "Common: 30%",
		"<color=#ffde38>Reno</color>: 2.0%<color=#92FC63>(up!)</color>", "<color=#ffde38>Marblehead</color>: 2.0%",
		"<color=#ffde38>Ting An</color>: 2.0%", "<color=#ffde38>San Juan</color>: 2.0%"]}`)
	rotation := RotationEntry{ID: "r07", Events: []RotationEvent{{Activities: []uint32{30852, 30853}}}}

	_, rules := mergedRateUps(rotation, official, fields, func(uint32) bool { return true })
	var client struct {
		Tip []string `json:"rate_tip"`
	}
	if err := json.Unmarshal(rules[0].Set["config_client"], &client); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"<color=#ffde38>Super Rare</color>: 7%", "<color=#d797ff>Elite</color>: 12%", "Common: 30%",
		"<color=#ffde38>Reno</color>: 0.92%<color=#92FC63>(up!)</color>", "<color=#ffde38>Marblehead</color>: 0.92%",
		"<color=#ffde38>Ting An</color>: 0.92%", "<color=#ffde38>San Juan</color>: 0.92%",
		"<color=#ffde38>Howe</color>：0.92%(<color=#92fc63>up!</color>)", "<color=#ffde38>Perseus</color>：0.92%",
		"<color=#ffde38>Hermione</color>：0.23%", "<color=#d797ff>Icarus</color>：2.5%",
	}
	if !slices.Equal(client.Tip, want) {
		t.Errorf("rate_tip:\n  %q\nwanted\n  %q", client.Tip, want)
	}
}

// TestLocal_Rotation_RateUpsOfSameDay: of two that start together the one
// with the higher id stays, and if it lacks the rates by rarity they come
// from the other.
func TestLocal_Rotation_RateUpsOfSameDay(t *testing.T) {
	t.Setenv("BELFAST_DATA", t.TempDir())
	official := map[uint32]activityRow{}
	fields := map[uint32]map[string]json.RawMessage{}
	official[30870], fields[30870] = rateUp(t, "2023-04-20", `{"id": 3, "buildship_tip": "Rate UP for Le Terrible!",
		"rate_tip": ["<color=#ffde38>Super Rare</color>: 7%", "Common: 30%", "<color=#ffde38>Le Terrible</color>: 2.0%"]}`)
	official[30871], fields[30871] = rateUp(t, "2023-04-20", `{"id": 3, "buildship_tip": "Reno added"}`)
	rotation := RotationEntry{ID: "r08", Events: []RotationEvent{{Activities: []uint32{30870, 30871}}}}

	closed, rules := mergedRateUps(rotation, official, fields, func(uint32) bool { return true })
	if len(closed) != 1 || closed[30870] != 30871 || len(rules) != 1 {
		t.Fatalf("closed %v and %d rules: wanted 30870 -> 30871 and one rule", closed, len(rules))
	}
	var client struct {
		Text string   `json:"buildship_tip"`
		Tip  []string `json:"rate_tip"`
	}
	json.Unmarshal(rules[0].Set["config_client"], &client)
	want := []string{"<color=#ffde38>Super Rare</color>: 7%", "Common: 30%", "<color=#ffde38>Le Terrible</color>: 2.0%"}
	if !slices.Equal(client.Tip, want) || client.Text != "Reno added / Rate UP for Le Terrible!" {
		t.Errorf("rate_tip %q and text %q", client.Tip, client.Text)
	}
}

// TestLocal_Rotation_RateUpBackgrounds: a notice keeps a shared background
// only if the client still has its own there; an older one gets its pool's.
func TestLocal_Rotation_RateUpBackgrounds(t *testing.T) {
	t.Setenv("BELFAST_DATA", t.TempDir())
	official := map[uint32]activityRow{}
	fields := map[uint32]map[string]json.RawMessage{}
	put := func(id uint32, mark, client string) {
		official[id], fields[id] = rateUp(t, "", client)
		fields[id]["mark"] = json.RawMessage(mark)
	}
	put(30860, "20230316", `{"id": 1, "bg": "loadingbg/bg_build_1_act", "buildship_tip": "Rate UP for Ingraham!"}`)
	put(5546, "20240829", `{"id": 1, "bg": "loadingbg/bg_build_1_act", "buildship_tip": "Rate UP for Zuihou!"}`)
	put(4679, "20230118", `{"id": 2, "bg": "loadingbg/bg_build_rot_4679", "buildship_tip": "Rate UP for Theseus!"}`)
	all := func(uint32) bool { return true }
	background := func(id uint32) string {
		_, rules := mergedRateUps(RotationEntry{ID: "r", Events: []RotationEvent{{Activities: []uint32{id}}}}, official, fields, all)
		if len(rules) == 0 {
			return ""
		}
		var client struct {
			BG string `json:"bg"`
		}
		if err := json.Unmarshal(rules[0].Set["config_client"], &client); err != nil {
			t.Fatal(err)
		}
		return client.BG
	}
	if got := background(30860); got != "loadingbg/bg_build_1" {
		t.Errorf("an older notice: %q, wanted its pool's background", got)
	}
	if got := background(5546); got != "" {
		t.Errorf("the notice the client has: changed to %q", got)
	}
	if got := background(4679); got != "" {
		t.Errorf("a notice with its own background: changed to %q", got)
	}
}

// TestLocal_Rotation_EveryRateUpFitsItsRarity: in every rotation, the ships a
// notice put together announces add up to no more than their rarity's rate,
// which is what the pool draws, and leave the other ships of the rarity their
// part unless every one of its notices left them none.
func TestLocal_Rotation_EveryRateUpFitsItsRarity(t *testing.T) {
	t.Setenv("BELFAST_DATA", filepath.Join("..", "..", "data"))
	config, _, ok, err := ReadRotation()
	if err != nil || !ok {
		t.Skip("no event_rotation.json")
	}
	joined := 0
	for _, rotation := range config.Rotations {
		raw, err := tableWithRuns("activity_template")
		if err != nil {
			t.Fatal(err)
		}
		official, err := decodeWindows(raw)
		if err != nil {
			t.Fatal(err)
		}
		fields, err := rows[map[string]json.RawMessage](raw)
		if err != nil {
			t.Fatal(err)
		}
		closed, rules := mergedRateUps(rotation, official, fields, func(uint32) bool { return true })
		joined += len(closed)
		for _, rule := range rules {
			var client struct {
				Tip []string `json:"rate_tip"`
			}
			if err := json.Unmarshal(rule.Set["config_client"], &client); err != nil {
				t.Fatal(err)
			}
			rates, sums := rateUpRates(client.Tip)
			var pool struct {
				ID uint32 `json:"id"`
			}
			if err := json.Unmarshal(rule.Set["config_client"], &pool); err != nil {
				t.Fatal(err)
			}
			for color, sum := range sums {
				if sum > rates[color]+0.05 { // what rounding to two decimals adds
					t.Errorf("%s, %v: ships of #%s add up to %.2f%%, their rarity is %.2f%%", rotation.ID, rule.IDs, color, sum, rates[color])
				}
				if rates[color]-sum >= rates[color]/20-0.005 { // the same rounding
					continue
				}
				if left := rests(rotation, official, fields, pool.ID)[color]; left > rates[color]/20 {
					t.Errorf("%s, %v: %.2f%% is left to the other ships of #%s, its notices left them %.2f%%", rotation.ID, rule.IDs, rates[color]-sum, color, left)
				}
			}
		}
	}
	if joined == 0 {
		t.Error("no rotation joins two notices: nothing was checked")
	}
}

// rests is what the notices of a pool left on average to the ships they don't feature.
func rests(rotation RotationEntry, official map[uint32]activityRow, fields map[uint32]map[string]json.RawMessage, pool uint32) map[string]float64 {
	var notices []rateUpNotice
	for _, event := range rotation.Events {
		for _, id := range event.Activities {
			var client struct {
				ID  uint32   `json:"id"`
				Tip []string `json:"rate_tip"`
			}
			raw := overriddenField(id, "config_client")
			if raw == nil {
				raw = fields[id]["config_client"]
			}
			if official[id].Type == activityTypePoolRateUp && json.Unmarshal(raw, &client) == nil && client.ID == pool {
				notices = append(notices, rateUpNotice{id: id, tip: client.Tip})
			}
		}
	}
	return rateUpRest(notices)
}
