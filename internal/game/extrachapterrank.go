package game

// The record of an event's EX stage and its ranking (activity type 36,
// EXTRA_CHAPTER_RANK). [client 9.4.85: model/const/activitylevelconst.lua
// (getExtraChapterSocre); view/battle/battleresult/util/
// newbattleresultbackscenehandler.lua (ShowExtraChapterActSocre);
// controller/command/stage/finishstagecommand.lua (GeneralPackage)]
//
// On leaving the result of a won EX stage the client works out the score from
// the battle's seconds and the fleet's combat power, keeps the best in the
// activity's data1 and tells it ("record updated"). It sends both numbers with
// the battle's end: total_time, and extra_param, the sum of the ships'
// getShipCombatPower. So the server keeps the same record and says nothing:
// told first, the client would find it already there and call it "not updated".
//
// Its ranking (PowerRank.TYPE_EXTRA_CHAPTER) lists who has a record.

import (
	"encoding/json"
	"math"
	"time"

	"github.com/ggmolly/belfast/internal/db"
)

const (
	activityTypeExtraChapterRank = 36 // ActivityConst.ACTIVITY_TYPE_EXTRA_CHAPTER_RANK
	rankExtraChapter             = 6  // PowerRank.TYPE_EXTRA_CHAPTER
)

// extraChapterScore is getExtraChapterSocre with the activity's config_data
// [stage, a, b, c, d, e]: (a / (seconds + b)^c - power^d) x e, 1 at least.
func extraChapterScore(data []float64, seconds, power uint32) uint32 {
	score := (data[1]/math.Pow(float64(seconds)+data[2], data[3]) - math.Pow(float64(power), data[4])) * data[5]
	return uint32(math.Max(score, 1))
}

// raiseExtraChapterRecord keeps a won EX battle against stage as the record of
// the rankings open for it, if it beats theirs.
func (tx *Tx) raiseExtraChapterRecord(stage, seconds, power uint32, now time.Time) error {
	for _, config := range openActivities(now) {
		var data []float64
		if config.Type != activityTypeExtraChapterRank || json.Unmarshal(config.ConfigData, &data) != nil || len(data) < 6 || uint32(data[0]) != stage {
			continue
		}
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		score := extraChapterScore(data, seconds, power)
		if score <= state.Data1 {
			continue
		}
		state.Data1 = score
		if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
			return err
		}
	}
	return nil
}
