package game

// The events that take the fleets to the next sector (the story tasks that
// open chapters 2, 3 and 4: 2100 "Assemble!", 2200 "Another Assault" and 2300
// "Glimpses of Méditerranée"). A task's task_event events go on the map it
// leads to, but these three would be of no use there: what they do, through
// the event they spawn (20910, 21910, 22910), is to tell the end of the
// chapter and teleport the fleets to that very map (world_effect_data type 3:
// 209105 [[2, 2, [3, 3], 1]] to Liverpool, 2100's own map). And the fleets
// can't get there by themselves: no zone of the sector they are in leads to
// the next one (world_chapter_colormask.map_transfer), and the ports are only
// open to all after the first monthly reset. So they go on the map the fleets
// are on, where their effects, all automatic, run at once.
//
// placeStoryTravel puts them there in a stored world that has them on the
// destination: the task is on and its map was never entered.

import (
	"encoding/json"
	"maps"
	"math/rand/v2"
	"slices"
	"sync"
	"time"
)

// worldTravelRoot is the event of a task that takes the fleets to the task's
// map, if it has one.
func worldTravelRoot(config worldTaskConfig) (worldStoryRoot, bool) {
	if config.Type != worldStoryTaskType || len(config.FollowingRandom) == 0 {
		return worldStoryRoot{}, false
	}
	for _, id := range config.TaskEvent {
		chain := storyWays(id, nil)
		if slices.ContainsFunc(chain, func(event uint32) bool { return teleportsTo(event, config.FollowingRandom[0]) }) {
			return worldStoryRoot{event: id, chain: chain}, true
		}
	}
	return worldStoryRoot{}, false
}

// taskEventMap is the map a task's events go on: the one it names
// (following_random) unless its events are for the template of another one,
// the port of its zone. 2302 ("Chapter 4-3 Dakar Port") names 232, a map no
// zone leads to, and its events are for 1008001, Dakar's own, where the chapter
// is (wiki CN 大型作战定位布点式地图: "Chapter4-3 港口达喀尔").
func taskEventMap(config worldTaskConfig, randomID uint32) uint32 {
	offered := func(id uint32) bool {
		return slices.ContainsFunc(worldRandomMaps[id].Templates, func(t [4]uint32) bool { return slices.Contains(config.TaskTargetMap, t[0]) })
	}
	if len(config.FollowingMap) == 0 || len(config.TaskTargetMap) == 0 || config.TaskTargetMap[0] == 0 || offered(randomID) {
		return randomID
	}
	if base := worldColormasks[config.FollowingMap[0]].Chapter; offered(base) {
		return base
	}
	return randomID
}

// placeStoryEvents puts the events of a story task under way on their map, in
// a world where they went to the one the task names instead: nothing of their
// chain is there.
func (tx *Tx) placeStoryEvents(state *worldState, now time.Time) error {
	rng := rand.New(rand.NewPCG(uint64(now.UnixNano()), uint64(tx.commanderID)))
	for _, task := range state.Tasks {
		config := worldTasks[task.ID]
		if !task.alive() || config.Type != worldStoryTaskType || len(config.TaskEvent) == 0 || len(config.FollowingRandom) == 0 {
			continue
		}
		randomID := taskEventMap(config, config.FollowingRandom[0])
		if randomID == config.FollowingRandom[0] {
			continue
		}
		stored, err := loadWorldMap(tx.ctx, tx.Queries, tx.commanderID, randomID)
		if err != nil {
			return err
		}
		if stored != nil && slices.ContainsFunc(stored.Attachments, func(a *worldAttachment) bool {
			return a.Type == worldAttachEvent && slices.ContainsFunc(config.TaskEvent, func(id uint32) bool { return slices.Contains(storyChain(id, nil), a.ID) })
		}) {
			continue
		}
		tx.spawnTaskEvents(state, config, task.EventMapID, rng, false)
	}
	return nil
}

// storyRootsHere puts on the map the fleets have just come to the story roots
// the story waits on (placeStoryRoots): handing in a chapter's last mission
// puts one on the map they are on, and the event that ended it may be about to
// take them to another one (23531 fires 2305's trigger and then teleports them
// to Dakar, 23600 staying on 235 with the next mission, 2310).
func (op *worldOp) storyRootsHere() {
	template := worldTemplates[op.m.TemplateID]
	for _, task := range slices.Sorted(maps.Keys(worldStoryRoots())) {
		root := worldStoryRoots()[task]
		given, after := op.state.task(task), op.state.task(root.after)
		if root.after == 0 || given != nil && given.AcceptTime != 0 || after == nil || after.SubmitTime == 0 || template == nil ||
			slices.ContainsFunc(root.chain, op.m.hasEvent) {
			continue
		}
		for _, a := range spawnWorldEvent(op.m, template, root.event, op.state.Fleets, op.rng) {
			op.mark([2]uint32{a.Row, a.Column})
		}
	}
}

// travelTriggers is the other way the travel goes on. The event asks first for
// the hidden resources' controller of the zones of its sector (10110300 and the
// like): without it on the map, it spawns the one that takes the fleets; with
// it, it does nothing but arm and fire a trigger of each zone (types 25 and
// 21), which that same event waits on (26). Either way it comes: where the
// fleets are has nothing to do with whether the chapter is over.
func (op *worldOp) travelTriggers(ev *worldAttachment) {
	for _, id := range worldTravels()[ev.ID] {
		if !op.m.hasEvent(id) {
			op.spawnEvents(ev, []uint32{id}, false)
		}
	}
}

// worldTravels are the events that take the fleets to the next sector, by the
// one that brings each.
var worldTravels = sync.OnceValue(func() map[uint32][]uint32 {
	travels := map[uint32][]uint32{}
	for _, config := range worldTasks {
		way, ok := worldTravelRoot(config)
		if !ok {
			continue
		}
		for _, id := range way.chain {
			if id != way.event && teleportsTo(id, config.FollowingRandom[0]) {
				travels[way.event] = append(travels[way.event], id)
			}
		}
	}
	return travels
})

// storyWays is storyChain following also what a condition may run (type 35:
// 20901's 209004 runs 209007, which spawns 20910).
func storyWays(event uint32, seen []uint32) []uint32 {
	if slices.Contains(seen, event) {
		return seen
	}
	seen = append(seen, event)
	for _, spawned := range worldEventSpawns(worldEvents[event].Effect, worldEffects) {
		if _, ok := worldEvents[spawned]; ok {
			seen = storyWays(spawned, seen)
		}
	}
	return seen
}

// teleportsTo tells whether an event has an effect that takes the fleets to a
// map: type 3, [[map, entrance, cell, how]].
func teleportsTo(event, randomID uint32) bool {
	return slices.ContainsFunc(worldEvents[event].Effect, func(id uint32) bool {
		effect := worldEffects[id]
		var to [][]json.RawMessage
		return effect.EffectType == worldEffectTeleport && json.Unmarshal(effect.Params, &to) == nil &&
			len(to) > 0 && len(to[0]) > 0 && rawUint(to[0][0]) == randomID
	})
}

// placeStoryTravel puts the travel of the story tasks under way on the active
// map, for the ones whose map was never entered, and takes it out of that map
// if it was left there.
func (tx *Tx) placeStoryTravel(state *worldState, now time.Time, push bool) error {
	if !state.activated() {
		return nil
	}
	rng := rand.New(rand.NewPCG(uint64(now.UnixNano()), uint64(tx.commanderID)))
	for _, task := range state.Tasks {
		config := worldTasks[task.ID]
		way, ok := worldTravelRoot(config)
		if !ok || !task.alive() || state.mapTemplate(config.FollowingRandom[0]) != 0 {
			continue
		}
		stored, err := loadWorldMap(tx.ctx, tx.Queries, tx.commanderID, config.FollowingRandom[0])
		if err != nil {
			return err
		}
		if stored != nil && stored.RandomID != state.MapID {
			before := len(stored.Attachments)
			stored.Attachments = slices.DeleteFunc(stored.Attachments, func(a *worldAttachment) bool {
				return a.Type == worldAttachEvent && slices.Contains(way.chain, a.ID)
			})
			if len(stored.Attachments) != before {
				if err := tx.saveWorldMap(stored); err != nil {
					return err
				}
			}
		}
		tx.placeStoryRoot(state, state.MapID, way, rng, push)
	}
	return nil
}
