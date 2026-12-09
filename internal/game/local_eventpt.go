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
	"fmt"
	"slices"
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
