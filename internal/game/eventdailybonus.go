package game

import (
	"sync"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

// The event maps' bonus of the day's first wins.
// The client shows it and the official server
// gives it:
//   - Chapter:GetRestDailyBonus: the larger bonus_time of the chapter's
//     boss expeditions (expedition_activity_template) minus today's wins on
//     the chapter (today_defeat_count), none on a War Archives chapter
//     (IsRemaster); chapter_defense also has a bonus_time, but no 9.3.397
//     row sets it [cliente: model/vo/chapter.lua];
//   - Chapter:GetDailyBonusRate: the larger bonus_rate; 0 shows the icon
//     "bonusX5" (GetDailyBonusIconName), so 5 is what the game promises;
//   - the icon goes next to the map activity's PT (MapBuilderNormal:
//     UpdateBonusPtIconPath, Activity:GetConfigClientPTActivity): the bonus
//     multiplies that PT, not the other drops (wiki EN "3x <PT> bonus", wiki
//     JP "絵馬の獲得数が3倍": medio).
//
// The wiki EN says x3 on the original runs whose rows hold 0 (Sea of Stars,
// Snowrealm, A Note Through the Firmament): the client wins, the server gives
// what the game shows (regla 3).

// eventDailyBonus is an expedition's bonus_time and bonus_rate.
type eventDailyBonus struct {
	times, rate uint32
}

var eventDailyBonuses = sync.OnceValue(func() map[uint32]eventDailyBonus {
	rows, err := gamedata.Table[struct {
		BonusTime uint32 `json:"bonus_time"`
		BonusRate uint32 `json:"bonus_rate"`
	}]("expedition_activity_template")
	bonuses := map[uint32]eventDailyBonus{}
	if err != nil {
		logger.WithFields("EventPT").Warn("daily bonus: " + err.Error())
		return bonuses
	}
	for id, row := range rows {
		if row.BonusTime > 0 {
			bonuses[id] = eventDailyBonus{times: row.BonusTime, rate: row.BonusRate}
		}
	}
	return bonuses
})

// chapterDailyBonus is how many of today's wins on the chapter still have
// the bonus after todayWins, and its rate (GetRestDailyBonus,
// GetDailyBonusRate); 0, 0 without one.
func chapterDailyBonus(template *chapterTemplate, todayWins uint32) (rest, rate uint32) {
	if template == nil || isRemasterChapter(template.id) {
		return 0, 0
	}
	times := uint32(0)
	for _, boss := range template.bosses {
		bonus := eventDailyBonuses()[boss]
		times, rate = max(times, bonus.times), max(rate, bonus.rate)
	}
	if times <= todayWins {
		return 0, 0
	}
	if rate == 0 {
		rate = 5 // the icon "bonusX5"
	}
	return times - todayWins, rate
}

