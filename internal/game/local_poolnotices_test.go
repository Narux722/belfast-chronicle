//go:build !core

package game

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// TestLocal_PoolNotices: the line each rotation writes on Special, Light and Heavy
// ("Tosa, Amagi, and more added to standard build pool!") names ships the pool draws:
// today's, or the ones the rotation puts back in it (its ship_data_group rules).
func TestLocal_PoolNotices(t *testing.T) {
	config, _, ok, err := gamedata.ReadRotation()
	if err != nil || !ok {
		t.Skip("no rotations in this data", err)
	}
	pools := map[string]uint32{"buildship_special_tip": 1, "buildship_light_tip": 2, "buildship_heavy_tip": 3}
	groups, err := gamedata.Table[struct {
		GroupType uint32 `json:"group_type"`
	}]("ship_data_group")
	if err != nil {
		t.Fatal(err)
	}
	plain := strings.NewReplacer(" are added", "", " is added", "", " added", "", ", and ", ", ", " and ", ", ")
	names := shipNames()
	notices := 0
	for _, rotation := range config.Rotations {
		for _, rule := range rotation.Rules["gametip"] {
			if len(rule.Keys) != 1 || pools[rule.Keys[0]] == 0 {
				continue
			}
			var text string
			if err := json.Unmarshal(rule.Set["tip"], &text); err != nil {
				t.Fatal(rotation.ID, err)
			}
			notices++
			ships, _, joined := strings.Cut(text, " to ")
			if !joined {
				continue // the kinds of ship of the pool, in the first years
			}
			drawn := map[string]bool{}
			for _, rarity := range buildPools[pools[rule.Keys[0]]].candidates {
				for _, ship := range rarity {
					drawn[buildShipName(names[ship], nil)] = true
				}
			}
			for _, back := range rotation.Rules["ship_data_group"] {
				for _, id := range back.IDs {
					template := groups[id].GroupType*10 + 1
					if _, timed := buildTimes[template]; timed && obtainedFromPool(back.Set["description"], buildPoolNames[pools[rule.Keys[0]]]) {
						drawn[buildShipName(names[template], nil)] = true
					}
				}
			}
			for _, name := range strings.Split(plain.Replace(ships), ", ") {
				if name != "others" && name != "more" && !drawn[buildShipName(name, nil)] {
					t.Errorf("%s: %s says %s, and the pool doesn't draw her", rotation.ID, rule.Keys[0], name)
				}
			}
		}
	}
	if notices == 0 {
		t.Error("no rotation has its notices")
	}
}
