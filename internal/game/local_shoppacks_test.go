//go:build !core

package game

import (
	"encoding/json"
	"maps"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// dropTables are the tables the client reads a drop from, by its type
// (Drop.lua ConfigCase), of the ones the packs hold.
var dropTables = map[uint32][]string{
	dropTypeResource:  {"player_resource"},
	dropTypeItem:      {"item_data_statistics", "item_virtual_data_statistics"},
	dropTypeVItem:     {"item_virtual_data_statistics", "item_data_statistics"},
	dropTypeEquip:     {"equip_data_statistics"},
	dropTypeShip:      {"ship_data_statistics"},
	dropTypeFurniture: {"furniture_data_template"},
	dropTypeSkin:      {"ship_skin_template"},
	dropTypeEquipSkin: {"equip_skin_template"},
	dropTypeIconFrame: {"item_data_frame"},
	dropTypeChatFrame: {"item_data_chat"},
	dropTypeEmoji:     {"emoji_template"},
	dropTypeCover:     {"livingarea_cover"},
	dropTypeCombatUI:  {"item_data_battleui"},
}

// shopOfEachRotation builds the shop of every rotation of the file, each made
// the active one in turn.
func shopOfEachRotation(t *testing.T, check func(rotation gamedata.RotationEntry, state *shopSchemeState)) {
	t.Helper()
	path := gamedata.RotationPath()
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.WriteFile(path, original, 0o644); err != nil {
			t.Error(err)
		}
	})
	var file map[string]json.RawMessage
	if err := json.Unmarshal(original, &file); err != nil {
		t.Fatal(err)
	}
	rotations, _, _, err := gamedata.ReadRotation()
	if err != nil || len(rotations.Rotations) == 0 {
		t.Fatalf("%d rotations: %v", len(rotations.Rotations), err)
	}
	config := shopSchemeConfig{Enabled: true, RotationOnly: true, Permanent: true, MoneyFree: true, PaidToAkashi: true}
	for _, rotation := range rotations.Rotations {
		file["active"] = json.RawMessage(`"` + rotation.ID + `"`)
		raw, err := json.Marshal(file)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, 0o644); err != nil {
			t.Fatal(err)
		}
		state, err := buildShopScheme(config, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if state.period[0].IsZero() || len(state.pay) == 0 || len(state.gift) == 0 {
			t.Fatalf("%s: %d packs with real money and %d with gems, of the period from %v", rotation.ID, len(state.pay), len(state.gift), state.period[0])
		}
		check(rotation, state)
	}
}

// TestLocal_ShopScheme_PacksInTime: the packs with real money a rotation
// sells came out in its time, but the ones always on sale and its passes'.
func TestLocal_ShopScheme_PacksInTime(t *testing.T) {
	sold := map[uint32]string{}
	shopOfEachRotation(t, func(rotation gamedata.RotationEntry, state *shopSchemeState) {
		passes := rotationPassPacks(rotation, passPacks())
		for _, id := range state.pay {
			row := state.rows[id]
			start, dated := tableWindowStart(row.Time)
			if !dated || slices.Contains(passes, id) {
				continue
			}
			if start.Before(state.period[0]) || !start.Before(state.period[1]) {
				t.Errorf("%s sells pack %d (%s), of %s", rotation.ID, id, row.Name, start.Format(time.DateOnly))
			}
			if other := sold[id]; other != "" {
				t.Errorf("pack %d (%s) is sold in %s and %s", id, row.Name, other, rotation.ID)
			}
			sold[id] = rotation.ID
		}
	})
	// of 2025, the dates of the shop rows of r02's events, which ran again then
	for _, id := range []uint32{90, 2041, 2048} {
		if sold[id] != "r08" {
			t.Errorf("pack %d is sold in %q", id, sold[id])
		}
	}
}

// TestLocal_ShopScheme_PacksShown: every pack a rotation sells, in each of
// them, names only things the client has: the purchase notice (drop_item),
// the card (display) and what is inside.
func TestLocal_ShopScheme_PacksShown(t *testing.T) {
	ids := map[string]map[uint32]struct{}{}
	known := func(drop []uint32) bool {
		tables, ok := dropTables[drop[0]]
		if !ok {
			t.Errorf("a pack holds %v, of a type the test does not know", drop)
			return true
		}
		return slices.ContainsFunc(tables, func(name string) bool {
			if ids[name] == nil {
				rows, err := gamedata.Table[struct{}](name)
				if err != nil {
					t.Fatal(err)
				}
				ids[name] = rows
			}
			_, found := ids[name][drop[1]]
			return found
		})
	}
	shop, err := gamedata.Table[struct {
		Type       uint32          `json:"type"`
		EffectArgs json.RawMessage `json:"effect_args"`
	}]("shop_template")
	if err != nil {
		t.Fatal(err)
	}
	changed := map[uint32]bool{}
	shopOfEachRotation(t, func(rotation gamedata.RotationEntry, state *shopSchemeState) {
		notice := map[uint32][][]uint32{}
		state.clientRows(func(table string, id uint32, field string, value any) {
			if table == "pay_data_display" && field == "drop_item" {
				switch value := value.(type) {
				case [][]uint32:
					notice[id], changed[id] = value, true
				case json.RawMessage: // a pack the client no longer has, whole as it was
					var drops [][]uint32
					if err := json.Unmarshal(value, &drops); err != nil {
						t.Errorf("pack %d holds %s", id, value)
					}
					notice[id] = drops
				}
			}
		})
		for _, id := range state.pay {
			row := state.rows[id]
			lists := map[string][][]uint32{}
			for name, column := range map[string]json.RawMessage{"drop_item": row.DropItem, "display": row.Display, "extra_service_item": row.Items} {
				var drops [][]uint32
				if json.Unmarshal(column, &drops) == nil { // "" in a row without any
					lists[name] = drops
				}
			}
			if drops, ok := notice[id]; ok {
				lists["drop_item"] = drops
			}
			if row.Service == payServiceItem && len(lists["drop_item"]) == 0 {
				t.Errorf("%s: pack %d (%s) has nothing for the purchase notice", rotation.ID, id, row.Name)
			}
			for name, drops := range lists {
				for _, drop := range drops {
					if drop[0] == dropTypeCG && row.Service == payServiceSkin {
						continue // no notice, and its own card
					}
					if !known(drop) {
						t.Errorf("%s: pack %d (%s), %s: %v isn't in the tables", rotation.ID, id, row.Name, name, drop)
					}
				}
			}
		}
		for _, id := range state.gift {
			for _, item := range gamedata.IDs(shop[id].EffectArgs) {
				if !known([]uint32{shop[id].Type, item}) {
					t.Errorf("%s: gem pack %d gives %d of type %d, which isn't in the tables", rotation.ID, id, item, shop[id].Type)
				}
			}
		}
	})
	// one from before the notice, one whose box the client lacks, one as it was
	if !changed[137] || !changed[139] || changed[47] {
		t.Errorf("the notices changed are %v", slices.Sorted(maps.Keys(changed)))
	}
}
