package game

// motor: "Blessings Unlocked" (task sub_type 419: From Zero to Hero's
// 19887 and its rerun's 25187, counters of the adventure terminal).
//
// What the client fixes [client: model/vo/activityitempool.lua
// GetAllGuardianIdsStatus, getGuardianGot; guardian_template]: the Manjuu
// temple's fifteen blessings belong to the lottery's pools (17, 18, 19); a
// type 1 one is unlocked once its pool was drawn guardian_gain[2] times
// (10, 30, 70, 120), a type 2 one once all the blessings it lists are. The
// EN wiki (From Zero to Hero § Manjuu Temple) gives the same counts. The
// task's progress is how many are unlocked, from the open lotteries' draws.

import (
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
)

const taskSubBlessings = 419 // the blessings unlocked

// guardian_template types
const (
	guardianTypeLottery = 1 // unlocked by its pool's draws
	guardianTypeLock    = 2 // unlocked with the ones it lists
)

type guardianConfig struct {
	Type uint32   `json:"type"`
	Pool uint32   `json:"guardian_gain_pool"`
	Gain []uint32 `json:"guardian_gain"`
}

var guardianConfigs = sync.OnceValue(func() map[uint32]guardianConfig {
	rows, err := gamedata.Table[guardianConfig]("guardian_template")
	if err != nil {
		return nil
	}
	return rows
})

// blessingsUnlocked counts the blessings unlocked with drawn, the draws by
// pool.
func blessingsUnlocked(drawn map[uint32]uint32) uint32 {
	guardians := guardianConfigs()
	var got func(id uint32, depth int) bool
	got = func(id uint32, depth int) bool {
		guardian, ok := guardians[id]
		if !ok || depth > len(guardians) {
			return false
		}
		switch guardian.Type {
		case guardianTypeLottery:
			return len(guardian.Gain) >= 2 && drawn[guardian.Pool] >= guardian.Gain[1]
		case guardianTypeLock:
			for _, other := range guardian.Gain {
				if !got(other, depth+1) {
					return false
				}
			}
			return len(guardian.Gain) > 0
		}
		return false
	}
	unlocked := uint32(0)
	for id := range guardians {
		if got(id, 0) {
			unlocked++
		}
	}
	return unlocked
}

// blessingsProgress is a sub_type 419 task's progress: the blessings the
// open lotteries' draws unlocked.
func (s *questState) blessingsProgress(config taskConfig) (uint32, bool, error) {
	if config.SubType != taskSubBlessings {
		return 0, false, nil
	}
	lists, err := activityKeyValues(s.ctx, s.queries, s.commanderID)
	if err != nil {
		return 0, true, err
	}
	drawn := map[uint32]uint32{}
	for activityID, pools := range lists {
		lottery, open := openActivity(activityID, time.Now())
		if !open || lottery.Type != activityTypeLottery {
			continue
		}
		for _, pool := range lotteryPoolIDs(lottery) {
			for _, entry := range pools[pool] {
				drawn[pool] += entry.GetValue()
			}
		}
	}
	return blessingsUnlocked(drawn), true, nil
}
