//go:build !core

package gamedata

// The config_client table_overrides.json leaves also names the rotation's
// own pool.

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ggmolly/belfast/internal/region"
)

// TestLocal_Rotation_ConfigClientOfOverrides: overriddenField returns
// the field of the last active rule that picks the activity by id.
func TestLocal_Rotation_ConfigClientOfOverrides(t *testing.T) {
	dir := t.TempDir()
	server := filepath.Join(dir, region.Current(), "server")
	if err := os.MkdirAll(server, 0o755); err != nil {
		t.Fatal(err)
	}
	rules := `{"activity_template": [
		{"ids": [4918], "set": {"config_client": {"id": 3, "rate_tip": ["old"]}}},
		{"ids": [4918], "set": {"config_client": {"id": 4, "rate_tip": ["historico"]}}},
		{"ids": [4918], "disabled": true, "set": {"config_client": {"id": 9}}},
		{"ids": [5401], "set": {"time": "always"}}
	]}`
	if err := os.WriteFile(filepath.Join(server, overridesFile), []byte(rules), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BELFAST_DATA", dir)
	var client map[string]any
	if raw := overriddenField(4918, "config_client"); json.Unmarshal(raw, &client) != nil || client["id"] != float64(4) {
		t.Errorf("4918: %s, wanted that of id 4 (the last active rule)", raw)
	}
	if raw := overriddenField(5401, "config_client"); raw != nil {
		t.Errorf("5401 has no config_client in the rules: %s", raw)
	}
}

// TestLocal_Rotation_TicketsPayTheirBanner: with the data of the repo, the build
// tickets of each event pay for that event's construction and for no other. With
// two that paid for one pool the game spent those of one event and the server
// those of the other.
func TestLocal_Rotation_TicketsPayTheirBanner(t *testing.T) {
	t.Setenv("BELFAST_DATA", filepath.Join("..", "..", "data"))
	config, _, ok, err := ReadRotation()
	if err != nil || !ok {
		t.Skip("no rotations in this data", err)
	}
	raw, err := layeredFile("activity_template")
	if err != nil {
		t.Fatal(err)
	}
	activities, err := rows[map[string]json.RawMessage](raw)
	if err != nil {
		t.Fatal(err)
	}
	tickets := 0
	for _, rotation := range config.Rotations {
		rules, _, err := ownPools(config.Rotations, rotation, raw)
		if err != nil {
			t.Fatal(err)
		}
		// an activity's field as the rotation leaves it
		field := func(id uint32, name string) []byte {
			value := []byte(activities[id][name])
			if over := overriddenField(id, name); over != nil {
				value = over
			}
			for _, rule := range rules["activity_template"] {
				if set, ok := rule.Set[name]; ok && slices.Contains(rule.IDs, id) {
					value = set
				}
			}
			return value
		}
		payer := map[uint32]uint32{}
		for _, event := range rotation.Events {
			pools := map[uint32]bool{}
			var pages []uint32
			for _, id := range event.Activities {
				var kind, pool uint32
				json.Unmarshal(activities[id]["type"], &kind)
				switch kind {
				case activityTypeLimitedBuild:
					json.Unmarshal(field(id, "config_id"), &pool)
					pools[pool] = true
				case activityTypeBuildTickets:
					pages = append(pages, id)
				}
			}
			for _, id := range pages {
				tickets++
				var paid []uint32
				if err := json.Unmarshal(field(id, "config_data"), &paid); err != nil {
					t.Fatal(err)
				}
				for _, pool := range paid {
					if payer[pool] != 0 {
						t.Errorf("%s: %d and %d pay for the pool %d", rotation.ID, payer[pool], id, pool)
					}
					payer[pool] = id
				}
				if !slices.ContainsFunc(paid, func(pool uint32) bool { return pools[pool] }) {
					t.Errorf("%s: %d pays for %v and its event builds in %v", rotation.ID, id, paid, slices.Sorted(maps.Keys(pools)))
				}
			}
		}
	}
	if tickets < 10 {
		t.Errorf("only %d ticket pages looked at", tickets)
	}
}

// TestLocal_Rotation_BannersNameTheirPool: in every rotation, each limited
// construction with a config_client names its pool there: the game finds the
// banner's rates and art by it, and shows another banner's ships without it.
func TestLocal_Rotation_BannersNameTheirPool(t *testing.T) {
	t.Setenv("BELFAST_DATA", filepath.Join("..", "..", "data"))
	config, _, ok, err := ReadRotation()
	if err != nil || !ok {
		t.Skip("no rotations in this data", err)
	}
	raw, err := layeredFile("activity_template")
	if err != nil {
		t.Fatal(err)
	}
	activities, err := rows[map[string]json.RawMessage](raw)
	if err != nil {
		t.Fatal(err)
	}
	banners := 0
	for _, rotation := range config.Rotations {
		rules, moved, err := ownPools(config.Rotations, rotation, raw)
		if err != nil {
			t.Fatal(err)
		}
		for id, pool := range limitedPools(rotation, activities) {
			if own, ok := moved[id]; ok {
				pool = own
			}
			value := []byte(activities[id]["config_client"])
			if over := overriddenField(id, "config_client"); over != nil {
				value = over
			}
			for _, rule := range rules["activity_template"] {
				if set, ok := rule.Set["config_client"]; ok && slices.Contains(rule.IDs, id) {
					value = set
				}
			}
			var client struct {
				ID uint32 `json:"id"`
			}
			if json.Unmarshal(value, &client) != nil {
				continue // no config_client: the pool's own text is the one shown
			}
			banners++
			if client.ID != pool {
				t.Errorf("%s: banner %d names the pool %d, it builds in %d", rotation.ID, id, client.ID, pool)
			}
		}
	}
	if banners < 20 {
		t.Errorf("only %d banners looked at", banners)
	}
}
