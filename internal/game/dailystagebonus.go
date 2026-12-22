package game

// motor: the daily challenges' limited bonus (activity type 126,
// DAILY_STAGE_BONUS): 50030, "The After-School Wait"'s page.
//
// What the client fixes [client: view/battle/dailylevelscene.lua (the
// "Limited Bonus" drop it shows on a challenge), view/activity/subpages/
// dailylevelpage.lua]: config_data lists {daily challenge
// (expedition_daily_template), drop}; with the activity running the
// challenge's card shows that drop as a bonus. The client only shows it: the
// clear's reply brings it with the other drops.
//
// A bonus a clear (the card has no count of its own and the page no limit).

import (
	"encoding/json"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
)

const activityTypeDailyStageBonus = 126 // ACTIVITY_TYPE_DAILY_STAGE_BONUS

// dailyStageBonus adds to a daily challenge's drops the bonus of the bonus
// activities running at now.
func dailyStageBonus(level uint32, drops []*protobuf.DROPINFO, now time.Time) []*protobuf.DROPINFO {
	for _, config := range openActivities(now) {
		if config.Type != activityTypeDailyStageBonus {
			continue
		}
		var entries [][]json.RawMessage
		if json.Unmarshal(config.ConfigData, &entries) != nil {
			continue
		}
		for _, entry := range entries {
			var id uint32
			var drop []uint32
			if len(entry) < 2 || json.Unmarshal(entry[0], &id) != nil || id != level || json.Unmarshal(entry[1], &drop) != nil || len(drop) != 3 {
				continue
			}
			// a Mystery part or book is drawn here (mysterydrops.go): what follows
			// leaves out what can't be kept
			for _, given := range configDrops([][]uint32{drop}) {
				drops = mergeDrop(drops, given.GetType(), given.GetId(), given.GetNumber())
			}
		}
	}
	return drops
}
