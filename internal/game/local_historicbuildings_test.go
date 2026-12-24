//go:build !core

package game

import (
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
)

// TestLocal_Rotation_BuildingsGiveTheirBuffs: the buildings to upgrade of the plazas of
// r03, r05 and r06 give the buff of their level: the rows name the activity of another run,
// which is closed there, or no level, and then neither side gave anything.
func TestLocal_Rotation_BuildingsGiveTheirBuffs(t *testing.T) {
	for rotation, pages := range map[string][]uint32{"r03": {30412, 30707}, "r05": {992, 4113}, "r06": {4202}} {
		t.Run(rotation, func(t *testing.T) {
			if !withRotationActive(t, rotation) {
				return
			}
			now := time.Now()
			running := func(id uint32) bool {
				_, open := openActivity(id, now)
				return open
			}
			all := benefitBuffs()
			owner := map[uint32]uint32{}
			for _, page := range pages {
				config, open := openActivity(page, now)
				if !open || config.Type != activityTypeBuildingBuff {
					t.Errorf("no buildings in %d", page)
					continue
				}
				buffs := activityBuffIDs(config, nil, now)
				if len(buffs) == 0 {
					t.Errorf("%d has no buffs", page)
				}
				for _, id := range buffs {
					// the game counts a buff once, however many activities give it
					if other := owner[id]; other != 0 {
						t.Errorf("%d and %d give the same buff, %d", other, page, id)
					}
					owner[id] = page
					if !benefitConditionHolds(all[id].condition, config, db.Commander{Level: 100}, running, nil) {
						t.Errorf("%d: the buff %d doesn't hold: %s", page, id, all[id].condition)
					}
				}
			}
		})
	}
}
