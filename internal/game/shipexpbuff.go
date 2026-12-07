package game

// Event ships' EXP bonus (local, 2026-11-30): an open activity of type 58
// (ACTIVITY_TYPE_SHIP_BUFF) gives the ship groups of its
// activity_expup_ship row (config_id) more battle EXP: expup [[group,
// per ten thousand]] (2000: +20%). The game marks them "EXP +20%" in the
// dock, the fleet, before and after the battle
// (ActivityProxy:getBuffShipList), but nothing on the server read the table.
// activity_expup_ship is a client table belfast didn't have: converted to
// data/EN/ShareCfg/activity_expup_ship.json.

import (
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

const activityTypeShipBuff = 58

var shipExpBuffRows = sync.OnceValue(func() map[uint32]struct {
	ExpUp [][]uint32 `json:"expup"`
} {
	rows, err := gamedata.Table[struct {
		ExpUp [][]uint32 `json:"expup"`
	}]("activity_expup_ship")
	if err != nil {
		logger.WithFields("ShipExpBuff").Warn("activity_expup_ship: " + err.Error() + " (no event EXP bonus)")
	}
	return rows
})

// shipExpBuff is the EXP bonus of a ship group now, per ten thousand.
func shipExpBuff(group uint32, now time.Time) uint32 {
	best := uint32(0)
	for _, config := range openActivities(now) {
		if config.Type != activityTypeShipBuff {
			continue
		}
		for _, entry := range shipExpBuffRows()[config.ConfigID].ExpUp {
			if len(entry) >= 2 && entry[0] == group {
				best = max(best, entry[1])
			}
		}
	}
	return best
}

// shipExpBuffNow is shipExpBuff at the present time.
func shipExpBuffNow(group uint32) uint32 { return shipExpBuff(group, time.Now()) }
