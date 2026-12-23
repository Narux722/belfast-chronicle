//go:build !core

package game

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// activityTypeGiftPage names, by day, the packs a page of an event sells
// (config_client gifts: the paid and the free ones; gifts_2, the special ones).
const activityTypeGiftPage = 108

// TestLocal_Rotation_GiftPagesSellTheirPacks: in the rotation of each page of packs,
// every pack the page names has its row and is sold, the ones the client no longer has
// too, which the game receives whole.
func TestLocal_Rotation_GiftPagesSellTheirPacks(t *testing.T) {
	raw, err := gamedata.ServerFile("event_rotation.json")
	if err != nil || raw == nil {
		t.Skip("no event_rotation.json")
	}
	templates, err := gamedata.Table[struct {
		Client json.RawMessage `json:"config_client"`
	}]("activity_template")
	if err != nil {
		t.Fatal(err)
	}
	deleted, err := deletedPayPacks()
	if err != nil {
		t.Fatal(err)
	}
	config, _, _, err := gamedata.ReadRotation()
	if err != nil {
		t.Fatal(err)
	}
	pages := 0
	for _, rotation := range config.Rotations {
		var named []uint32
		for _, event := range rotation.Events {
			for _, id := range event.Activities {
				var client struct {
					Gifts  [][]uint32 `json:"gifts"`
					Gifts2 []uint32   `json:"gifts_2"`
				}
				if activityConfigs[id].Type != activityTypeGiftPage || json.Unmarshal(templates[id].Client, &client) != nil {
					continue
				}
				pages++
				for _, list := range append(client.Gifts, client.Gifts2) {
					named = append(named, list...)
				}
			}
		}
		if len(named) == 0 {
			continue
		}
		t.Run(rotation.ID, func(t *testing.T) {
			var file map[string]any
			if err := json.Unmarshal(raw, &file); err != nil {
				t.Fatal(err)
			}
			file["active"] = rotation.ID
			with, err := json.Marshal(file)
			if err != nil {
				t.Fatal(err)
			}
			text := string(with)
			withConfig(t, "event_rotation.json", &text, nil)
			state, err := buildShopScheme(shopSchemeConfig{Enabled: true, RotationOnly: true, Permanent: true, NoCountdown: true, MoneyFree: true, PaidToAkashi: true}, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			rows := map[uint32]map[string]any{}
			state.clientRows(func(table string, id uint32, field string, value any) {
				if table != payDataTable {
					return
				}
				if rows[id] == nil {
					rows[id] = map[string]any{}
				}
				rows[id][field] = value
			})
			for _, id := range named {
				if !slices.Contains(state.gift, id) && !slices.Contains(state.pay, id) {
					t.Errorf("the page names pack %d, which isn't sold", id)
				}
				if row := deleted[id]; row != nil {
					for field := range row {
						if _, ok := rows[id][field]; !ok {
							t.Errorf("pack %d reaches the game without its %s", id, field)
						}
					}
					if rows[id]["time"] != "always" {
						t.Errorf("pack %d: the game sees its time as %v", id, rows[id]["time"])
					}
				}
			}
		})
	}
	if pages == 0 {
		t.Error("no rotation has a page of packs")
	}
}

// TestLocal_PayTable_DeletedPacksReachTheGame: a pack the client no longer has goes to
// the game as a new row of its table, not as fields of a row it doesn't have.
func TestLocal_PayTable_DeletedPacksReachTheGame(t *testing.T) {
	deleted, err := deletedPayPacks()
	if err != nil || len(deleted) == 0 {
		t.Fatalf("no deleted packs (%v)", err)
	}
	raw, err := payTable()
	if err != nil {
		t.Fatal(err)
	}
	var rows map[uint32]struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	client, err := gamedata.ServerFile("pay_data_display.json")
	if err != nil {
		t.Fatal(err)
	}
	for id := range deleted {
		if rows[id].Name == "" {
			t.Errorf("pack %d is not in the table", id)
		}
		var own map[uint32]json.RawMessage
		if json.Unmarshal(client, &own) == nil && own[id] != nil {
			t.Errorf("pack %d is in the client's table: it isn't deleted", id)
		}
	}
	state := shopScheme()
	if state == nil {
		t.Skip("the shop scheme is off")
	}
	file, err := ClientTablesFile(time.Now(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	added := ""
	for _, line := range strings.Split(string(file), "\n") {
		if strings.HasPrefix(line, "N\t"+payDataTable+"\t") {
			added = line
		}
	}
	var ids []uint32
	if added != "" {
		if err := json.Unmarshal([]byte(strings.SplitN(added, "\t", 3)[2]), &ids); err != nil {
			t.Fatal(err)
		}
	}
	for id := range deleted {
		if sold := slices.Contains(state.pay, id); sold != slices.Contains(ids, id) {
			t.Errorf("pack %d: sold %v, and the new rows of the game's table are %v", id, sold, ids)
		}
	}
}
