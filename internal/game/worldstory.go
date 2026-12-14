package game

import (
	"maps"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// motor: Operation Siren's story roots (its tables read end to
// end). Some story tasks
// are handed out by no map: the chapter-end ones ("Chapter 1-SP Establish
// Control!" 2010, 2110, 2210, 2310) and the fleet expansion 2150 come from
// effect type 5 (EffectEventAcceptTask) of events of their own "maps" (208,
// 209, 210, 219, 229, 236), which world_chapter_random doesn't have: 20900
// (story W209000 "You must secure 8 zones in this sector before another
// search can be started.", task 2010, W209001, tasks 3101-3103, the map
// marks), 21900, 22900 and 23600 the same for chapters 2 to 4, and 21000,
// which spawns 21010 and then 21020 in Liverpool (progress 30, task 2150).
// No effect spawns them and no task_event names them, so the generator
// never put them anywhere and the story stopped once "Chapter 1-6 Outpost"
// (2004) was submitted: a scripted run ends there with nothing left to do.
// The events and what they
// do are the client's tables (C); when the official server places them
// isn't known, so the rule reads the tasks' own
// links:
//
//   - a root whose task follows the end of a chapter (2010 after 2004, 2110
//     after 2105, 2210 after 2205, 2310 after 2305: the closest story task
//     below it that nothing chains on, next_task empty) goes on the active
//     map once that task is submitted;
//   - a root whose task a live story task waits for (complete_condition 4:
//     2100 "Assemble!" waits for 2150) goes on that task's map
//     (following_random, Liverpool for 2100).
//
// A root is put again only when neither it nor any event it spawns is on
// that map and its task was never accepted. 20800 (WORLD109D, a story the
// 9.3.397 client doesn't have, task 2100 and the teleport to Liverpool) is
// a root too, but 2100 is 2010's next_task: it never waits on it.

// worldStoryRoot is a root event, the story task it hands out and what it
// waits for.
type worldStoryRoot struct {
	event uint32
	// chain is the root and the events its effects spawn, recursively: one
	// of them on the map means the root is already playing
	chain []uint32
	// after is the story task whose submission puts the root on the
	// active map, 0 for a root some live task waits for
	after uint32
}

// worldStoryRoots are the story roots by the story task they hand out,
// worked out the first time they're asked for (the data loaders run at
// the same time: the world events and tasks are both there by then).
var worldStoryRoots = sync.OnceValue(loadWorldStoryRoots)

// worldStoryTaskType is world_task_data type 0, the story tasks.
const worldStoryTaskType = 0

// loadWorldStoryRoots finds the story roots in the world tables: the
// events of a story "map" (map id * 100 + n, 200 to 999) world_chapter_random
// doesn't have, that no effect spawns and no task_event names, whose effects
// (or the events they spawn) accept a story task.
func loadWorldStoryRoots() map[uint32]worldStoryRoot {
	roots := map[uint32]worldStoryRoot{}
	chained := map[uint32]bool{}
	for _, config := range worldTasks {
		for _, id := range config.NextTask {
			chained[id] = true
		}
	}
	waited := map[uint32]bool{}
	for _, config := range worldTasks {
		if config.Type == worldStoryTaskType && config.CompleteCondition == worldTaskAccepted {
			for _, id := range config.CompleteParameter {
				waited[id] = true
			}
		}
	}
	for _, id := range slices.Sorted(maps.Keys(worldEvents)) {
		family := id / 100
		if family < 200 || family >= 1000 || worldSpawnedEvents[id] || worldTaskEvents[id] {
			continue
		}
		if _, ok := worldRandomMaps[family]; ok {
			continue
		}
		chain := storyChain(id, nil)
		for _, task := range storyTasksGiven(chain) {
			if _, ok := roots[task]; ok || chained[task] {
				continue
			}
			root := worldStoryRoot{event: id, chain: chain}
			if !waited[task] {
				if root.after = storyPredecessor(task); root.after == 0 {
					continue
				}
			}
			roots[task] = root
		}
	}
	return roots
}

// storyChain is event and the events its effects spawn (types 9 and 10),
// recursively.
func storyChain(event uint32, seen []uint32) []uint32 {
	if slices.Contains(seen, event) {
		return seen
	}
	seen = append(seen, event)
	for _, id := range worldEvents[event].Effect {
		effect := worldEffects[id]
		if effect.EffectType != worldEffectSpawnEvents && effect.EffectType != worldEffectSpawnRelative {
			continue
		}
		for _, spawned := range paramUints(effectParams(effect)) {
			if _, ok := worldEvents[spawned]; ok {
				seen = storyChain(spawned, seen)
			}
		}
	}
	return seen
}

// storyTasksGiven are the story tasks the effects of chain's events accept.
func storyTasksGiven(chain []uint32) []uint32 {
	var tasks []uint32
	for _, event := range chain {
		for _, id := range worldEvents[event].Effect {
			effect := worldEffects[id]
			if effect.EffectType != worldEffectAcceptTask {
				continue
			}
			params := paramUints(effectParams(effect))
			if len(params) == 0 || slices.Contains(tasks, params[0]) {
				continue
			}
			if config, ok := worldTasks[params[0]]; ok && config.Type == worldStoryTaskType {
				tasks = append(tasks, params[0])
			}
		}
	}
	return tasks
}

// storyPredecessor is the story task a root's task follows: the closest
// one below it that nothing chains on (next_task empty), 0 for none.
func storyPredecessor(task uint32) uint32 {
	best := uint32(0)
	for id, config := range worldTasks {
		if config.Type == worldStoryTaskType && id < task && id > best && len(config.NextTask) == 0 {
			best = id
		}
	}
	return best
}

// placeStoryRoots puts the story roots the story waits on (see above): the
// ones whose predecessor is submitted on the active map, the ones a live
// story task waits for on that task's map. Like spawnTaskEvents it runs
// once the request's other changes are saved, the active map's new cells
// pushed (push) in an SC_33105.
func (tx *Tx) placeStoryRoots(state *worldState, now time.Time, push bool) {
	roots := worldStoryRoots()
	if !state.activated() || len(roots) == 0 {
		return
	}
	rng := rand.New(rand.NewPCG(uint64(now.UnixNano()), uint64(tx.commanderID)))
	for _, task := range slices.Sorted(maps.Keys(roots)) {
		root := roots[task]
		if given := state.task(task); given != nil && given.AcceptTime != 0 {
			continue
		}
		randomID := uint32(0)
		if root.after != 0 {
			if done := state.task(root.after); done != nil && done.SubmitTime != 0 {
				randomID = state.MapID
			}
		} else {
			randomID = storyWaitingMap(state, task)
		}
		if randomID != 0 {
			tx.placeStoryRoot(state, randomID, root, rng, push)
		}
	}
}

// storyWaitingMap is the map of the live story task waiting for task
// (following_random, else the active map), 0 when none waits.
func storyWaitingMap(state *worldState, task uint32) uint32 {
	for _, live := range state.Tasks {
		config := worldTasks[live.ID]
		if !live.alive() || config.Type != worldStoryTaskType || config.CompleteCondition != worldTaskAccepted || !slices.Contains(config.CompleteParameter, task) {
			continue
		}
		if len(config.FollowingRandom) > 0 && config.FollowingRandom[0] != 0 {
			return config.FollowingRandom[0]
		}
		return state.MapID
	}
	return 0
}

// placeStoryRoot puts root on map randomID unless one of its chain's events
// is there already.
func (tx *Tx) placeStoryRoot(state *worldState, randomID uint32, root worldStoryRoot, rng *rand.Rand, push bool) {
	if _, ok := worldRandomMaps[randomID]; !ok {
		return
	}
	tx.afterEvents(func() error {
		m, err := tx.worldMap(state, randomID)
		if err != nil || m == nil {
			return err
		}
		template := worldTemplates[m.TemplateID]
		if template == nil || slices.ContainsFunc(m.Attachments, func(a *worldAttachment) bool {
			return a.Type == worldAttachEvent && slices.Contains(root.chain, a.ID)
		}) {
			return nil
		}
		var fleets []*worldFleet
		if m.RandomID == state.MapID {
			fleets = state.Fleets
		}
		added := spawnWorldEvent(m, template, root.event, fleets, rng)
		if len(added) == 0 {
			// a map without the root's cell (0, 0): any of its cells, the
			// root being an invisible controller (obstacle 2)
			if len(template.Grids) == 0 {
				return nil
			}
			cell := template.Grids[0]
			if attachment := newWorldEvent(root.event, cell.Row, cell.Column); m.addAttachment(attachment) {
				added = append(added, attachment)
			}
		}
		if len(added) == 0 {
			return nil
		}
		if err := tx.saveWorldMap(m); err != nil {
			return err
		}
		if push && m.RandomID == state.MapID {
			cells := &protobuf.SC_33105{}
			for _, a := range added {
				cells.PosList = append(cells.PosList, m.posInfo(a.Row, a.Column, state.Fleets))
			}
			tx.push(cells)
		}
		return nil
	})
}

// motor: the stages of a story map (its tables read end to end).
// A story map (200 to 999) has an
// entry event per stage, all of their effects automatic: 20600 (WORLD108A
// and the "Pawns" 20610-20612) and 20601 (WORLD108B and 20620) on map 206,
// four on map 207. The "Pawns" of a stage fire a trigger (effect type 21)
// no table consumes (206000; 207000, 207001, 207002), one per stage but the
// last. The generator put every entry event on the map from the start and
// the client, which runs any event whose next effect is automatic
// (WorldMap:CheckInteractive), played them one after the other as soon as
// the fleet arrived: on the tutorial map 202 event 20201 (the teleport to
// NY City) ran right after 20200 and the second half of the tutorial (the
// scanner guide) was skipped; that is what the rebuilt map 202 hid.
// The reading of the tables (inferred, the client doesn't consume those
// triggers): a stage's entry event waits for the triggers its previous
// stage's events fire, and comes once the last event that fires them has
// done so.

// worldStoryStages are the entry events of the story maps' stages after
// the first, with the triggers that open them.
var worldStoryStages = sync.OnceValue(loadWorldStoryStages)

func loadWorldStoryStages() map[uint32][]uint32 {
	consumed := map[uint32]bool{}
	for _, effect := range worldEffects {
		switch effect.EffectType {
		case worldEffectTriggerReset, worldEffectTriggerWait, worldEffectTriggerCondition:
			for _, id := range paramUints(effectParams(effect)) {
				consumed[id] = true
			}
		}
	}
	for _, config := range worldTasks {
		if config.CompleteCondition == worldTaskTrigger {
			for _, id := range config.CompleteParameter {
				consumed[id] = true
			}
		}
	}
	stages := map[uint32][]uint32{}
	for _, randomID := range slices.Sorted(maps.Keys(worldRandomMaps)) {
		family := worldEventFamily(randomID)
		templates := worldRandomMaps[randomID].Templates
		if len(family) == 0 || len(templates) == 0 || worldTemplates[templates[0][0]] == nil {
			continue
		}
		template := worldTemplates[templates[0][0]]
		var entries []uint32
		for _, id := range family {
			if worldSpawnedEvents[id] || !storyAutomatic(id) || !slices.ContainsFunc(worldEvents[id].Grid, func(entry []int32) bool {
				return len(gridCells(template, entry)) > 0
			}) {
				continue
			}
			entries = append(entries, id)
		}
		if len(entries) < 2 {
			continue
		}
		// the triggers each stage's own events fire (map 207: 20700's
		// "Pawns" fire 207000, 20701's 207001...)
		gates := make([][]uint32, len(entries))
		for k := 1; k < len(entries); k++ {
			for _, ev := range storyChain(entries[k-1], nil) {
				for _, trigger := range eventTriggers(ev) {
					if !consumed[trigger] && !slices.Contains(gates[k], trigger) {
						gates[k] = append(gates[k], trigger)
					}
				}
			}
		}
		if slices.ContainsFunc(gates[1:], func(g []uint32) bool { return len(g) == 0 }) {
			// else the family's lowest triggers in order, one per stage (map
			// 202: 20201 waits for 202000, which the scanner nodes 20250-20252
			// fire, spawned by another root; on 225 and 235 the last boss also
			// fires a higher one, 225020 and 235002, that opens nothing, as
			// 207020 on 207)
			var triggers []uint32
			for _, ev := range family {
				for _, trigger := range eventTriggers(ev) {
					if !consumed[trigger] && !slices.Contains(triggers, trigger) {
						triggers = append(triggers, trigger)
					}
				}
			}
			slices.Sort(triggers)
			if len(triggers) < len(entries)-1 {
				continue
			}
			for k := 1; k < len(entries); k++ {
				gates[k] = []uint32{triggers[k-1]}
			}
		}
		for k := 1; k < len(entries); k++ {
			stages[entries[k]] = gates[k]
		}
	}
	return stages
}

// worldStoryGeneration is the Generation of the story maps made with their
// stages held back (holdStoryStage): only on those does a stage come later
// (releaseStoryStages). The ones made before have every stage on them
// already, some of them played; outdated() only remakes maps below
// worldMapGeneration, so this changes nothing else.
const worldStoryGeneration = worldMapGeneration + 1

// holdStoryStage tells whether the generator holds event id back, a later
// stage of m's story map, and marks m as made with its stages held back.
func holdStoryStage(m *worldMap, id uint32) bool {
	if _, gated := worldStoryStages()[id]; !gated {
		return false
	}
	m.Generation = max(m.Generation, worldStoryGeneration)
	return true
}

// leadsBack tells whether an event of a story map hands out a story task from
// before the map's own: 26720, on (5, 5) of "Chapter 5-6-2 Deep Circulation"
// (267, task 2607), tells again the end of 5-6-0, accepts 5-6-1's task (2606)
// and takes the fleets back to its map. It isn't there in a recording of the
// official game: a leftover of the table.
func leadsBack(randomID, id uint32) bool {
	first := uint32(0)
	for task, config := range worldTasks {
		if config.Type == worldStoryTaskType && slices.Contains(config.FollowingRandom, randomID) && (first == 0 || task < first) {
			first = task
		}
	}
	return slices.ContainsFunc(eventEffects(id, worldEffectAcceptTask), func(effect worldEffect) bool {
		params := effectParams(effect)
		if len(params) == 0 {
			return false
		}
		config, ok := worldTasks[rawUint(params[0])]
		return ok && config.Type == worldStoryTaskType && rawUint(params[0]) < first
	})
}

// storyAutomatic tells whether all of an event's effects run by themselves.
func storyAutomatic(id uint32) bool {
	effects := worldEvents[id].Effect
	return len(effects) > 0 && !slices.ContainsFunc(effects, func(e uint32) bool { return worldEffects[e].AutoActivate == 0 })
}

// worldEffectTriggerCondition is effect type 31, which waits on triggers
// too (operaciones-20: what it does isn't known; its triggers aren't a
// stage's).
const worldEffectTriggerCondition = 31

// eventTriggers are the triggers (effect type 21) an event's effects fire.
func eventTriggers(id uint32) []uint32 {
	return effectTriggers(worldEvents[id].Effect)
}

// effectTriggers are the triggers (effect type 21) effects fire.
func effectTriggers(effects []uint32) []uint32 {
	var triggers []uint32
	for _, e := range effects {
		if effect := worldEffects[e]; effect.EffectType == worldEffectTrigger {
			triggers = append(triggers, paramUints(effectParams(effect))...)
		}
	}
	return triggers
}

// pendingTriggers are the triggers an event on the map will still fire:
// its remaining effects' and those of the events its remaining effects
// will spawn (types 9 and 10), theirs included. On map 202 the resource
// node 20252, there from the start, fires 202000 like the scanner nodes
// 20250 and 20251, which come only once the "Pawn" 20230 is beaten (its
// 202301 spawns 20231, whose 202304 spawns them): 20230 holds the stage
// until then, or the fleet went on to NY City without the scanner part.
func pendingTriggers(a *worldAttachment) []uint32 {
	triggers := effectTriggers(a.Effects)
	for _, id := range a.Effects {
		effect := worldEffects[id]
		if effect.EffectType != worldEffectSpawnEvents && effect.EffectType != worldEffectSpawnRelative {
			continue
		}
		for _, spawned := range paramUints(effectParams(effect)) {
			for _, ev := range storyChain(spawned, nil) {
				triggers = append(triggers, eventTriggers(ev)...)
			}
		}
	}
	return triggers
}

// releaseStoryStages puts on the map the stage entry events whose triggers
// this operation fired for the last time: no event left on the map would
// fire any of them again, itself or through the events it will spawn.
func (op *worldOp) releaseStoryStages() {
	if len(op.happened.Triggers) == 0 || op.m.Generation < worldStoryGeneration {
		return
	}
	op.releaseEnforcer() // the Enforcer practices' second stage (worldenforcer.go)
	stages := worldStoryStages()
	template := worldTemplates[op.m.TemplateID]
	if template == nil {
		return
	}
	for _, id := range worldEventFamily(op.m.RandomID) {
		gates, ok := stages[id]
		if !ok || !slices.ContainsFunc(gates, func(t uint32) bool { return slices.Contains(op.happened.Triggers, t) }) {
			continue
		}
		if slices.ContainsFunc(op.m.Attachments, func(a *worldAttachment) bool {
			if a.Type != worldAttachEvent {
				return false
			}
			return a.ID == id || slices.ContainsFunc(pendingTriggers(a), func(t uint32) bool { return slices.Contains(gates, t) })
		}) {
			continue
		}
		for _, a := range spawnWorldEvent(op.m, template, id, op.state.Fleets, op.rng) {
			op.mark([2]uint32{a.Row, a.Column})
		}
	}
}

// motor: the monthly reset keeps the story. It used to keep the port and
// collection
// tasks and the Arbiter's only, so a story task under way on the 1st was
// lost: chapter 5's maps (261-267) and the Enforcer practices (44000-44002)
// appear only while their task is alive (World:EntranceToReplacementMapList,
// task_chapter) and the next task comes from an effect on them, so the
// story stopped for good. The wikis say the reset drops the unfinished
// daily missions (EN Operation Siren § Reset; CN ◆大型作战重置提醒◆: the port
// dailies), nothing about the story, and the client keeps the progress
// across it (World:Dispose(true)). The submitted ones stay too: the story
// roots read them (placeStoryRoots). reset_task (2310 [100, 100], 4200 [200,
// 300]) is read by no Lua and its meaning isn't known: not applied.

// keepStoryTask tells whether the reset keeps task: a story one.
func keepStoryTask(task worldTask) bool {
	config, ok := worldTasks[task.ID]
	return ok && config.Type == worldStoryTaskType
}

// motor: where the fleets come in on a story map. A teleport without a cell
// ([-1, -1]: 201202 to the
// tutorial map 202) leaves the start to the server, and the client has no
// start cell for a template. The generator's rule (the free cell farthest
// from anything) put the fleets at (0, 10) on map 202, outside the pocket
// the tutorial plays in: its entry 20200 at (7, 2) spawns 20220 at (4, 1),
// which takes down the walls 20210 between the pocket and the "Pawn"
// 20230; the rest of the map opens once that "Pawn" is beaten (20231 takes
// down 20240). From (0, 10) nothing of it can be reached, so the tutorial
// couldn't be played: the scanner guide hung, then 20201 sent the
// fleet on to NY City at once. On the story maps whose first stage's
// entry sits on a cell of its own and lets fleets through (obstacle 2: 201,
// 202, 800, 820, 823, 866), the fleets come in on the free cells nearest
// it: inferred from the walls of the maps (no source says where).

// storyArrival is the cell the fleets come in by on story map m, false for
// none: the first stage's entry event's own cell.
func storyArrival(m *worldMap) ([2]uint32, bool) {
	template := worldTemplates[m.TemplateID]
	if template == nil {
		return [2]uint32{}, false
	}
	stages := worldStoryStages()
	for _, id := range worldEventFamily(m.RandomID) {
		if _, later := stages[id]; later || worldSpawnedEvents[id] || !storyAutomatic(id) {
			continue
		}
		ev := worldEvents[id]
		if ev.Obstacle != 2 || len(ev.Grid) != 1 {
			return [2]uint32{}, false
		}
		cells := gridCells(template, ev.Grid[0])
		if len(cells) != 1 || cells[0] == [2]uint32{0, 0} {
			return [2]uint32{}, false
		}
		return cells[0], true
	}
	return [2]uint32{}, false
}
