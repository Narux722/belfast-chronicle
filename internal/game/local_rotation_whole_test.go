//go:build !core

package game

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// TestLocal_Rotation_EventsAreWhole: in every rotation, what an open activity asks of
// another is open too. Its settings name the shop, the missions, the points or the
// banner it goes with, and a rotation that has one without the other shows a page with
// nothing behind it: a coloring book without its paints, tickets without their banner,
// points without their shop. TestLocal_Rotation_VirtualPrizesCount is the other way
// round: that what an activity pays is of use.
func TestLocal_Rotation_EventsAreWhole(t *testing.T) {
	templates, err := gamedata.Table[struct {
		Client json.RawMessage `json:"config_client"`
	}]("activity_template")
	if err != nil {
		t.Fatal(err)
	}
	paints, err := gamedata.Table[struct {
		Kind uint32 `json:"virtual_type"`
		Link uint32 `json:"link_id"`
	}]("item_virtual_data_statistics")
	if err != nil {
		t.Fatal(err)
	}
	// the settings that name an activity without being needed
	free := map[[2]uint32]string{
		{51703, 51704}: "the second half of the outfit magazine of To You, My Hero: the official one is not open yet",
		{50434, 5535}:  "the inn keeps the settings of the town of 2024, and its screen reads the inn's own story [client: model/vo/activityvos/townactivity.lua]",
	}
	const buildPrizes = 10 // ACTIVITY_TYPE_GRAFTING: config_id is the banner whose builds it counts
	named := func(key string) bool {
		key = strings.ToLower(key)
		return strings.Contains(key, "act") && (strings.HasSuffix(key, "id") || strings.HasSuffix(key, "act") || strings.HasSuffix(key, "act_ur")) || key == "build_linkid" || key == "activitytime"
	}
	var walk func(value any, asked bool, found func(uint32))
	walk = func(value any, asked bool, found func(uint32)) {
		switch v := value.(type) {
		case map[string]any:
			for key, one := range v {
				walk(one, named(key) || key == "activity_ids" || asked && key != "", found)
			}
		case []any:
			for _, one := range v {
				walk(one, asked, found)
			}
		case float64:
			if asked && v == float64(uint32(v)) {
				found(uint32(v))
			}
		}
	}
	for _, rotation := range rotationIDs(t) {
		t.Run(rotation, func(t *testing.T) {
			openRotation(t, rotation)
			opened := map[uint32]bool{}
			given := map[uint32]bool{} // the items the open missions give
			for _, config := range openActivities(time.Now()) {
				opened[config.ID] = true
				for _, id := range gamedata.IDs(config.ConfigData) {
					for _, award := range taskConfigs[id].awards {
						if len(award) >= 3 && (award[0] == dropTypeVItem || award[0] == dropTypeItem) {
							given[award[1]] = true
						}
					}
				}
			}
			for id := range opened {
				config := activityConfigs[id]
				if config.Type == buildPrizes && !opened[config.ConfigID] {
					t.Errorf("%d gives the prizes of the builds of %d, which is closed", id, config.ConfigID)
				}
				if config.Type == activityTypeColoring {
					has := false
					for item, row := range paints {
						has = has || row.Link == id && row.Kind == 4 && given[item]
					}
					if !has {
						t.Errorf("%d is a coloring book and nothing open gives its paints", id)
					}
				}
				var client any
				if json.Unmarshal(templates[id].Client, &client) != nil {
					continue
				}
				walk(client, false, func(other uint32) {
					row, exists := activityConfigs[other]
					if !exists || other < 900 || opened[other] || row.Time.Always || free[[2]uint32{id, other}] != "" {
						return
					}
					t.Errorf("%d names %d (type %d), which is closed: %s", id, other, row.Type, templates[id].Client)
				})
			}
			ids := make([]string, 0, len(opened))
			for id := range opened {
				ids = append(ids, strconv.FormatUint(uint64(id), 10))
			}
			slices.Sort(ids)
			t.Logf("%d activities", len(ids))
		})
	}
}
