//go:build !core

package game

import (
	"strconv"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// TestLocal_RateUpText_SaysTheDraws: an open notice of a permanent pool tells
// the game the rates the server draws with, also one that only announces
// ships joining the pool. 30856 (Light, 2022-11) says Rare 51% and Common
// 30%, the Special pool's; 30857 (Special, the same days) has no Ultra Rare
// rate, which the pool has.
func TestLocal_RateUpText_SaysTheDraws(t *testing.T) {
	now := time.Now()
	for id, config := range activityConfigs {
		if config.Type == activityTypeBuildRateUp {
			closed := config
			closed.Time = gamedata.Window{Always: id == 30856 || id == 30857}
			activityConfigs[id] = closed
			defer func() { activityConfigs[id] = config }()
		}
	}
	for id, poolID := range map[uint32]uint32{30856: 2, 30857: 1} {
		if _, ok := openActivity(id, now); !ok {
			t.Fatalf("no notice %d in the tables", id)
		}
		text, ok := ClientDerived(now)["activity_template"][strconv.FormatUint(uint64(id), 10)]["config_client.rate_tip"].([]string)
		if !ok {
			t.Errorf("notice %d keeps its old rates", id)
			continue
		}
		said, _ := readRateTip(text)
		if len(said) != len(buildPools[poolID].rates) {
			t.Errorf("notice %d says %v, the pool draws %v", id, said, buildPools[poolID].rates)
		}
		for _, r := range buildPools[poolID].rates {
			if percent(said[r.rarity]) != percent(r.rate) {
				t.Errorf("notice %d says %v%% for rarity %d, the pool draws %v%%", id, said[r.rarity], r.rarity, r.rate)
			}
		}
	}
}
