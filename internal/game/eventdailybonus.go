package game

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// The event maps' bonus of the day's first wins.
// The client shows it and the official server
// gives it:
//   - Chapter:GetRestDailyBonus: the larger bonus_time of the chapter's
//     boss expeditions (expedition_activity_template) minus today's wins on
//     the chapter (today_defeat_count), none on a War Archives chapter
//     (IsRemaster); chapter_defense also has a bonus_time, but no 9.3.397
//     row sets it [client: model/vo/chapter.lua];
//   - Chapter:GetDailyBonusRate: the larger bonus_rate; 0 shows the icon
//     "bonusX5" (GetDailyBonusIconName), so 5 is what the game promises;
//   - the icon goes next to the map activity's PT (MapBuilderNormal:
//     UpdateBonusPtIconPath, Activity:GetConfigClientPTActivity): the bonus
//     multiplies that PT, not the other drops (wiki EN "3x <PT> bonus", wiki
//     JP "絵馬の獲得数が3倍": medium).
//
// The wiki EN says x3 on the original runs whose rows hold 0 (Sea of Stars,
// Snowrealm, A Note Through the Firmament): the client wins, the server gives
// what the game shows (rule 3).

// activityTypeEventMaps is ACTIVITY_TYPE_ZPROJECT, an event's maps.
const activityTypeEventMaps = 12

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

// eventMapPTDrop is the PT the map's bonus icon shows: the map activity's
// (expedition_data_by_map on_activity) config_client PT_ACT and that
// activity's PT drop (PtBuffActivity:GetPTDrop: activity_event_pt pt, a
// resource for its types 1 and 2, a virtual item for 8 and 9;
// PtRankActivity:GetPTDrop: config_data[1] or a resource, id config_id), else
// PTID or ptId as a resource (Activity:GetConfigClientPTDrop).
func eventMapPTDrop(template *chapterTemplate, now time.Time) (kind, id uint32) {
	if template == nil {
		return 0, 0
	}
	activity, ok := eventMapActivities()[template.mapID]
	if !ok {
		return 0, 0
	}
	if _, open := openActivity(activity, now); !open {
		return 0, 0
	}
	var client map[string]json.RawMessage
	if json.Unmarshal(activityClients()[activity], &client) != nil {
		return 0, 0
	}
	read := func(key string) uint32 {
		var v uint32
		if raw, ok := client[key]; ok {
			_ = json.Unmarshal(raw, &v)
		}
		return v
	}
	if act := read("PT_ACT"); act != 0 {
		config, ok := activityConfigs[act]
		if !ok {
			return 0, 0
		}
		if config.Type == activityTypePtRank {
			kind := uint32(dropTypeResource)
			var data []uint32
			if json.Unmarshal(config.ConfigData, &data) == nil && len(data) > 0 {
				kind = data[0]
			}
			return kind, config.ConfigID
		}
		tables := eventPages()
		if tables == nil {
			return 0, 0
		}
		row, ok := tables.pts[config.ConfigID]
		if !ok {
			return 0, 0
		}
		switch row.Type {
		case 1, 2:
			return dropTypeResource, row.Pt
		case 8, 9:
			return dropTypeVItem, row.Pt
		}
		return 0, 0
	}
	if id := read("PTID"); id != 0 {
		return dropTypeResource, id
	}
	if id := read("ptId"); id != 0 {
		return dropTypeResource, id
	}
	return 0, 0
}

// bossPTDrop is the PT the map's boss pays, for the maps of the older events, whose
// activity doesn't name one the client's tables still have: the game shows their
// bonus all the same. Of a boss that pays more than one it is the one its row
// (pt_drop_display) gives for an activity of maps: the other is another activity's,
// like the milestones' of Confluence of Nothingness.
func bossPTDrop(template *chapterTemplate, now time.Time) (kind, id uint32) {
	for _, boss := range template.bosses {
		for _, entry := range eventPTTables()[boss] {
			if _, open := openActivity(entry[0], now); !open {
				continue
			}
			maps := activityConfigs[entry[0]].Type == activityTypeEventMaps
			if id != 0 && !maps {
				continue
			}
			if kind, id = dropTypeResource, entry[1]; len(entry) == 4 {
				kind, id = entry[1], entry[2]
			}
			if maps {
				return kind, id
			}
		}
	}
	return kind, id
}

// eventDailyBonusDrops multiplies the map's PT in a won boss battle's drops
// by the day's bonus while the chapter has one left.
func (game *Game) eventDailyBonusDrops(ctx context.Context, commanderID uint32, template *chapterTemplate, boss bool, now time.Time, drops []*protobuf.DROPINFO) ([]*protobuf.DROPINFO, error) {
	if !boss || template == nil || len(drops) == 0 {
		return drops, nil
	}
	progress, err := chapterProgress(ctx, game.DB.Queries, commanderID, template.id)
	if err != nil {
		return nil, err
	}
	rest, rate := chapterDailyBonus(template, progress.TodayDefeatCount)
	if rest == 0 {
		return drops, nil
	}
	return applyDailyBonus(drops, template, rate, now), nil
}

// applyDailyBonus multiplies the drop of the map's PT by rate.
func applyDailyBonus(drops []*protobuf.DROPINFO, template *chapterTemplate, rate uint32, now time.Time) []*protobuf.DROPINFO {
	kind, id := eventMapPTDrop(template, now)
	if id == 0 {
		if kind, id = bossPTDrop(template, now); id == 0 {
			return drops
		}
	}
	out := make([]*protobuf.DROPINFO, len(drops))
	for i, drop := range drops {
		out[i] = drop
		if drop.GetType() == kind && drop.GetId() == id {
			out[i] = dropInfo(kind, id, drop.GetNumber()*rate)
		}
	}
	return out
}
