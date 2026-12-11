//go:build !core

package game

// Event PT on the event maps (local: the engine pays the official
// per-enemy drops of expedition_activity_template pt_drop_display): the PT
// per map of a formula without a source
// and the official drops scaled.
//
// data/<region>/server/event_pt.json:
//
//	{"enabled": true, "base": 20, "boss_multiplier": 3, "multiplier": 3, "table_multiplier": 2}

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

type eventPTConfig struct {
	on               bool
	base, multiplier float64
	bossMultiplier   float64
	// tableMultiplier scales the official per-enemy drops
	// (expedition_activity_template pt_drop_display, eventPTTableDrops)
	tableMultiplier float64
	// framesReached: the avatar frames' points (PT_OTHER, 87) taken as
	// reached (easy mode, as before)
	framesReached bool
}

// eventPTSettings is event_pt.json, read the first time a battle needs it.
var eventPTSettings = sync.OnceValue(func() eventPTConfig {
	raw, err := gamedata.ServerFile("event_pt.json")
	if err != nil || raw == nil {
		return eventPTConfig{}
	}
	file := struct {
		Enabled        bool    `json:"enabled"`
		Base           float64 `json:"base"`
		BossMultiplier float64 `json:"boss_multiplier"`
		Multiplier     float64 `json:"multiplier"`
		// local: the official per-enemy drops' scale (0 off)
		TableMultiplier *float64 `json:"table_multiplier"`
		FramesReached   bool     `json:"avatar_frames_reached"`
	}{}
	if err := gamedata.DecodeStrict(raw, &file); err != nil {
		logger.WithFields("EventPT").Warn(fmt.Sprintf("event_pt.json: %v (off)", err))
		return eventPTConfig{}
	}
	if !file.Enabled {
		return eventPTConfig{}
	}
	config := eventPTConfig{on: true, base: max(file.Base, 0), multiplier: max(file.Multiplier, 0), bossMultiplier: max(file.BossMultiplier, 1), framesReached: file.FramesReached}
	if config.multiplier == 0 {
		config.multiplier = 1
	}
	config.tableMultiplier = 1
	if file.TableMultiplier != nil {
		config.tableMultiplier = max(*file.TableMultiplier, 0)
	}
	logger.WithFields("EventPT").Info(fmt.Sprintf("on: event maps give %g PT x tier x%g (boss x%g), and the official per-enemy drops x%g", config.base, config.multiplier, config.bossMultiplier, config.tableMultiplier))
	return config
})

// localEventPT is a won battle's event PT with the layer on
// (eventPTBattleDrops' hook): the formula's PT (base x the chapter's place x
// multiplier, the boss x boss_multiplier; no source),
// and the official per-enemy drops x table_multiplier, the
// larger of the two when both give the same thing. Off, the engine's drops.
func localEventPT(template *chapterTemplate, expedition uint32, boss bool, now time.Time, official []*protobuf.DROPINFO) []*protobuf.DROPINFO {
	settings := eventPTSettings()
	if !settings.on {
		return official
	}
	var drops []*protobuf.DROPINFO
	if resource, tier := chapterPT(template, now); resource != 0 && settings.base > 0 {
		amount := settings.base * float64(tier) * settings.multiplier
		if boss {
			amount *= settings.bossMultiplier
		}
		if amount >= 1 {
			drops = append(drops, dropInfo(dropTypeResource, resource, uint32(amount)))
		}
	}
	for _, extra := range eventPTTableDrops(expedition, settings.tableMultiplier, now) {
		i := slices.IndexFunc(drops, func(drop *protobuf.DROPINFO) bool {
			return drop.GetType() == extra.GetType() && drop.GetId() == extra.GetId()
		})
		if i < 0 {
			drops = append(drops, extra)
		} else if extra.GetNumber() > drops[i].GetNumber() {
			drops[i] = extra
		}
	}
	return drops
}

// Which PT a chapter gives, read as the client does
// (Activity:GetConfigClientPTDrop, LevelScene:IsActShopActive): the map's
// expedition_data_by_map on_activity, its config_client PT_ACT (a PT
// activity: its activity_event_pt pt), PTID or ptId (a resource). An event
// whose map activity names none (r04's Heart-Linking Harmony, 5301) takes
// the PT of an open PT page (74/174, a resource PT) of the same event: the
// nearest activity id within eventPTNearby. The formula's tier is the
// chapter's place among the chapters giving that PT, A1 first, EX last.

// eventPTNearby is how far an event's PT page's id may be from its map
// activity's to be taken as its (the ids of one event are consecutive)
const eventPTNearby = 30

// eventPTOfActivity is the PT resource a map activity's battles give (its
// PT_ACT's PT, its PTID or its ptId), 0 for none. Read from the activity's
// config_client as Activity:GetConfigClientPTDrop does.
func eventPTOfActivity(activity uint32) (resource uint32) {
	var client map[string]json.RawMessage
	if json.Unmarshal(activityClients()[activity], &client) != nil {
		return 0
	}
	read := func(key string) uint32 {
		var v uint32
		if raw, ok := client[key]; ok {
			_ = json.Unmarshal(raw, &v)
		}
		return v
	}
	if act := read("PT_ACT"); act != 0 {
		if pt, ok := activityConfigs[act]; ok {
			if tables := eventPages(); tables != nil {
				if row, ok := tables.pts[pt.ConfigID]; ok && !ptIsItem(row) {
					return row.Pt
				}
			}
		}
		return 0
	}
	if id := read("PTID"); id != 0 {
		return id
	}
	return read("ptId")
}

// eventPTNearbyPage is the resource PT of the open PT page linked to an
// event's map activity (its linkActID), else the nearest one (the events
// whose maps name no PT).
func eventPTNearbyPage(activity uint32, now time.Time) uint32 {
	tables := eventPages()
	if tables == nil {
		return 0
	}
	best, bestDistance := uint32(0), uint32(eventPTNearby+1)
	for _, config := range openActivities(now) {
		if config.Type != activityTypePTBuff && config.Type != activityTypePTBuffMark2 {
			continue
		}
		row, ok := tables.pts[config.ConfigID]
		if !ok || row.Type != 1 || row.Pt == 0 {
			continue
		}
		// a page naming the map activity (config_client linkActID) is its
		var client struct {
			LinkActID uint32 `json:"linkActID"`
		}
		if json.Unmarshal(activityClients()[config.ID], &client) == nil && client.LinkActID == activity {
			return row.Pt
		}
		distance := max(config.ID, activity) - min(config.ID, activity)
		if distance < bestDistance {
			best, bestDistance = row.Pt, distance
		}
	}
	return best
}

// chapterPT is the PT resource a chapter's battles give now and its tier,
// 0 when none (not an event map, or its event closed).
func chapterPT(template *chapterTemplate, now time.Time) (uint32, uint32) {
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
	resource := eventPTOfActivity(activity)
	if resource == 0 {
		resource = eventPTNearbyPage(activity, now)
	}
	if resource == 0 {
		return 0, 0
	}
	return resource, chapterPTTier(template.id, resource, now)
}

// chapterPTTier is a chapter's place (1-based) among the chapters of open
// events giving the same PT, by id.
func chapterPTTier(chapterID, resource uint32, now time.Time) uint32 {
	var ids []uint32
	for id, template := range chapterTemplates {
		activity, ok := eventMapActivities()[template.mapID]
		if !ok {
			continue
		}
		if _, open := openActivity(activity, now); !open {
			continue
		}
		pt := eventPTOfActivity(activity)
		if pt == 0 {
			pt = eventPTNearbyPage(activity, now)
		}
		if pt == resource {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	if i := slices.Index(ids, chapterID); i >= 0 {
		return uint32(i + 1)
	}
	return 1
}

// localFramePoints are the points of a frame (PT_OTHER, 87) the game sees and
// the claim asks for: the target with avatar_frames_reached, the engine's
// otherwise.
func localFramePoints(points, target uint32) uint32 {
	if eventPTSettings().framesReached {
		return max(points, target)
	}
	return points
}

// The layer comes in through the engine's extension points.
func init() {
	framePointsExt = localFramePoints
	battleEventPTExt = localEventPT
}
