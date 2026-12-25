//go:build !core

package game

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
)

func TestLocal_NoticeShips_Named(t *testing.T) {
	for notice, want := range map[string][]string{
		"Noshiro, Kazagumo, Shirayuki and Kasumi added to standard build pool!":                    {"Noshiro", "Kazagumo", "Shirayuki", "Kasumi"},
		"Le Terrible, Jeanne d'Arc, Tartu and others added to the standard build pool!":            {"Le Terrible", "Jeanne d'Arc", "Tartu"},
		"Rate UP for Kazagumo, Suruga and more! / Allen M. Sumner added to standard build pool!  ": {"Allen M. Sumner"},
		"Rate UP for Baltimore!": nil,
	} {
		if got := shipsAdded(notice); !slices.Equal(got, want) {
			t.Errorf("%q names %q, want %q", notice, got, want)
		}
	}
}

// TestLocal_NoticeShips_InPool: with the rotation of the notices of November
// 2022 active, the Light and the Special pool have every ship they name.
func TestLocal_NoticeShips_InPool(t *testing.T) {
	if !withRotationActive(t, rotationWith(t, 30856)) {
		return
	}
	names := shipNames()
	activities, err := gamedata.Table[buildActivityConfig]("activity_template")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	checked := 0
	for _, activity := range []uint32{30851, 30852, 30855, 30856} {
		if _, open := openActivity(activity, now); !open {
			continue
		}
		var client buildActivityClient
		if err := json.Unmarshal(activities[activity].ConfigClient, &client); err != nil {
			t.Fatal(err)
		}
		// its own pool, or the permanent one when that already has them all
		drawn := buildPools[client.ID]
		for _, banner := range buildBanners[client.ID] {
			if banner.activity == activity {
				drawn = banner.pool
			}
		}
		have := map[string]bool{}
		for _, ships := range drawn.candidates {
			for _, ship := range ships {
				have[buildShipName(names[ship], nil)] = true
			}
		}
		for _, ships := range drawn.featured {
			for _, ship := range ships {
				have[buildShipName(names[ship.template], nil)] = true
			}
		}
		for _, name := range shipsAdded(client.Tip) {
			checked++
			if !have[buildShipName(name, nil)] {
				t.Errorf("pool %d announces %s and can't draw her", client.ID, name)
			}
		}
	}
	if checked < 6 {
		t.Errorf("only %d ships checked", checked)
	}
}
