package game

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// the story missions given only by root events (events of "maps"
// world_chapter_random does not have, that no effect places and no mission
// names) are the five the engine places, each with the mission before it.
// And no other story mission depends on a root event the engine ignores:
// either a next_task chains it or a known root gives it.
func TestOracle_Siren_RootsOfStory(t *testing.T) {
	expected := map[uint32][2]uint32{ // mission: {root, the mission before it (0: another one waits for it)}
		2010: {20900, 2004},
		2110: {21900, 2105},
		2210: {22900, 2205},
		2310: {23600, 2305},
		2150: {21000, 0},
	}
	if got := slices.Sorted(maps.Keys(worldStoryRoots())); !slices.Equal(got, slices.Sorted(maps.Keys(expected))) {
		t.Fatalf("missions with a root: %v, expected %v", got, slices.Sorted(maps.Keys(expected)))
	}
	for task, e := range expected {
		root := worldStoryRoots()[task]
		if root.event != e[0] || root.after != e[1] {
			t.Errorf("mission %d: root %d after %d, expected %d after %d", task, root.event, root.after, e[0], e[1])
		}
	}
	if chain := worldStoryRoots()[2150].chain; !slices.Contains(chain, 21010) || !slices.Contains(chain, 21020) {
		t.Errorf("21000's chain must include 21010 and 21020: %v", chain)
	}

	// the story missions each orphan event of a "map" that does not exist gives
	chained := map[uint32]bool{}
	for _, config := range worldTasks {
		for _, id := range config.NextTask {
			chained[id] = true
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
		for _, task := range storyTasksGiven(storyChain(id, nil)) {
			if _, ok := worldStoryRoots()[task]; !ok && !chained[task] {
				t.Errorf("story mission %d is given only by orphan event %d, which the engine does not place", task, id)
			}
		}
	}
}

// worldOfTest saves a world activated on the active map mapID, with the
// given missions.
func worldOfTest(t *testing.T, game *Game, commanderID, mapID uint32, tasks ...worldTask) {
	t.Helper()
	_, _, err := game.commit(context.Background(), commanderID, func(tx *Tx) error {
		state, err := tx.worldState(time.Now())
		if err != nil {
			return err
		}
		state.MapID = mapID
		state.EnterMapID = mapID
		state.ActivateTime = uint32(time.Now().Unix())
		state.Count.Activations = 1
		state.Count.Progress = 25
		state.Tasks = tasks
		return tx.saveWorldState(state)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// eventsIn are the events of a commander's saved map.
func eventsIn(t *testing.T, game *Game, commanderID, randomID uint32) []uint32 {
	t.Helper()
	m, err := loadWorldMap(context.Background(), game.DB.Queries, commanderID, randomID)
	if err != nil {
		t.Fatal(err)
	}
	if m == nil {
		return nil
	}
	var ids []uint32
	for _, a := range m.Attachments {
		if a.Type == worldAttachEvent {
			ids = append(ids, a.ID)
		}
	}
	return ids
}

// delivering "Chapter 1-6 Outpost" (2004) places 20900 on the active map and
// tells the game (SC_33105); its automatic effects give 2010 (1-SP). Before,
// the story ended there. With 2004 not delivered, or 2010 already given, it
// is not placed.
func TestEngine_Siren_StoryFollowsAfterChapter(t *testing.T) {
	const zone = 32 // the end of 1-6 leaves the fleet in zone 32
	if _, ok := worldRandomMaps[zone]; !ok {
		t.Fatal("no map 32 in world_chapter_random")
	}
	now := time.Now()

	t.Run("on delivering 2004", func(t *testing.T) {
		game := newGame(t)
		c := newTestCommander(t, game.DB, now)
		worldOfTest(t, game, c.ID, zone, worldTask{ID: 2004, AcceptTime: 1, Progress: 1})
		client := fakeClient(c.ID)
		if err := game.handleWorldSubmitTask(client, &protobuf.CS_33207{TaskId: proto.Uint32(2004)}); err != nil {
			t.Fatal(err)
		}
		if r := firstOne[*protobuf.SC_33208](t, client, 33208); r.GetResult() != 0 {
			t.Fatalf("delivering 2004: result %d", r.GetResult())
		}
		if got := eventsIn(t, game, c.ID, zone); !slices.Contains(got, 20900) {
			t.Fatalf("map 32 has no 20900 after delivering 2004: %v", got)
		}
		push := firstOne[*protobuf.SC_33105](t, client, 33105)
		if push == nil || len(push.GetPosList()) == 0 {
			t.Fatal("no SC_33105 with 20900's cell")
		}
		// the world state again (CS_33000): it does not duplicate it
		if err := game.handleWorldState(fakeClient(c.ID), &protobuf.CS_33000{}); err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, id := range eventsIn(t, game, c.ID, zone) {
			if id == 20900 {
				n++
			}
		}
		if n != 1 {
			t.Errorf("20900 is %d times on map 32", n)
		}
		// the game runs the cell's automatic effects one by one (OpReqEvent) until
		// 20900 finishes: the two stories, 2010, 3101-3103 and the map's marks (on
		// a freshly made map, first those of the zone's controller, which is on the
		// same cell)
		cell := push.GetPosList()[0]
		for i := 0; i < 80 && slices.Contains(eventsIn(t, game, c.ID, zone), 20900); i++ {
			op := fakeClient(c.ID)
			if err := game.handleWorldMapOp(op, &protobuf.CS_33103{
				Act:     proto.Uint32(worldReqEvent),
				GroupId: proto.Uint32(0),
				PosList: []*protobuf.CHAPTERCELLPOS_P33{{Row: proto.Uint32(cell.GetPos().GetRow()), Column: proto.Uint32(cell.GetPos().GetColumn())}},
			}); err != nil {
				t.Fatal(err)
			}
			if r := firstOne[*protobuf.SC_33104](t, op, 33104); r.GetResult() != 0 {
				t.Fatalf("operation %d on 20900's cell: result %d", i+1, r.GetResult())
			}
		}
		_, _, err := game.commit(context.Background(), c.ID, func(tx *Tx) error {
			state, err := tx.worldState(time.Now())
			if err != nil {
				return err
			}
			if task := state.task(2010); task == nil || !task.alive() {
				t.Errorf("2010 (1-SP) was not left in progress: %+v", task)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if got := eventsIn(t, game, c.ID, zone); slices.Contains(got, 20900) {
			t.Errorf("20900 is still on the map with all its effects run: %v", got)
		}
	})

	t.Run("with 2004 in progress", func(t *testing.T) {
		game := newGame(t)
		c := newTestCommander(t, game.DB, now)
		worldOfTest(t, game, c.ID, zone, worldTask{ID: 2004, AcceptTime: 1})
		if err := game.handleWorldState(fakeClient(c.ID), &protobuf.CS_33000{}); err != nil {
			t.Fatal(err)
		}
		if got := eventsIn(t, game, c.ID, zone); slices.Contains(got, 20900) {
			t.Errorf("20900 placed with 2004 not delivered: %v", got)
		}
	})

	t.Run("with 2010 already given", func(t *testing.T) {
		game := newGame(t)
		c := newTestCommander(t, game.DB, now)
		worldOfTest(t, game, c.ID, zone, worldTask{ID: 2004, AcceptTime: 1, SubmitTime: 2, Progress: 1}, worldTask{ID: 2010, AcceptTime: 3})
		if err := game.handleWorldState(fakeClient(c.ID), &protobuf.CS_33000{}); err != nil {
			t.Fatal(err)
		}
		if got := eventsIn(t, game, c.ID, zone); slices.Contains(got, 20900) {
			t.Errorf("20900 placed with 2010 already given: %v", got)
		}
	})

	t.Run("a world stuck from before", func(t *testing.T) {
		game := newGame(t)
		c := newTestCommander(t, game.DB, now)
		worldOfTest(t, game, c.ID, zone, worldTask{ID: 2004, AcceptTime: 1, SubmitTime: 2, Progress: 1})
		if err := game.handleWorldState(fakeClient(c.ID), &protobuf.CS_33000{}); err != nil {
			t.Fatal(err)
		}
		if got := eventsIn(t, game, c.ID, zone); !slices.Contains(got, 20900) {
			t.Errorf("the world stuck after 2004 does not get 20900 on login: %v", got)
		}
	})
}

// with "Chapter 2-1 Assemble!" (2100) in progress, which waits for 2150, the
// engine places 21000 in Liverpool (its following_random 2); while its chain
// (21010, 21020) is still on the map it does not place it again.
func TestEngine_Siren_ExpansionOfFleetsInLiverpool(t *testing.T) {
	const liverpool = 2
	now := time.Now()
	game := newGame(t)
	c := newTestCommander(t, game.DB, now)
	worldOfTest(t, game, c.ID, liverpool,
		worldTask{ID: 2010, AcceptTime: 1, SubmitTime: 2, Progress: 1},
		worldTask{ID: 2100, AcceptTime: 3})
	if err := game.handleWorldState(fakeClient(c.ID), &protobuf.CS_33000{}); err != nil {
		t.Fatal(err)
	}
	if got := eventsIn(t, game, c.ID, liverpool); !slices.Contains(got, 21000) {
		t.Fatalf("Liverpool without 21000 with 2100 in progress: %v", got)
	}
	// 21000 already ran and left 21010: it is not placed again
	_, _, err := game.commit(context.Background(), c.ID, func(tx *Tx) error {
		state, err := tx.worldState(now)
		if err != nil {
			return err
		}
		m, err := tx.worldMap(state, liverpool)
		if err != nil {
			return err
		}
		m.Attachments = slices.DeleteFunc(m.Attachments, func(a *worldAttachment) bool { return a.Type == worldAttachEvent && a.ID == 21000 })
		m.addAttachment(newWorldEvent(21010, 7, 5))
		return tx.saveWorldMap(m)
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := game.handleWorldState(fakeClient(c.ID), &protobuf.CS_33000{}); err != nil {
		t.Fatal(err)
	}
	if got := eventsIn(t, game, c.ID, liverpool); slices.Contains(got, 21000) {
		t.Errorf("21000 placed again with 21010 on the map: %v", got)
	}
}

// the stages of the story maps come from the tables: the entry event of
// each stage after the first, with the triggers the previous one fires and
// nobody consumes.
func TestOracle_Siren_StagesOfStory(t *testing.T) {
	expected := map[uint32][]uint32{
		20201: {202000}, // the tutorial: the scanner before NY City
		20601: {206000}, // 1-5
		20701: {207000}, // 1-6, three more stages
		20702: {207001},
		20703: {207002},
		21101: {211000}, // 2-2
		21501: {215000}, // 2-6: the pawns, then the boss (215020) opens the epilogue
		21502: {215020},
		22501: {225000}, // 3-6: the final boss's 225020 opens nothing
		23501: {235000}, // 4-6
		26402: {264000}, // 5-5
	}
	stages := worldStoryStages()
	for id, gates := range expected {
		if got := stages[id]; !slices.Equal(got, gates) {
			t.Errorf("stage %d: triggers %v, expected %v", id, got, gates)
		}
	}
	for _, first := range []uint32{20200, 20600, 20700, 21100} {
		if _, ok := stages[first]; ok {
			t.Errorf("the first stage %d waits for nothing", first)
		}
	}
	// the research centers without triggers have no stages
	for _, id := range []uint32{82611, 82612, 86600, 86615} {
		if _, ok := stages[id]; ok {
			t.Errorf("%d is not a stage", id)
		}
	}
	// the 23 stages of the 18 maps with triggers
	if len(stages) != 23 {
		t.Errorf("%d stages in the story maps, expected 23", len(stages))
	}
}

// map 206 (1-5) starts with its first stage (20600) and without the second
// (20601); the second arrives in the operation in which the last pawn of the
// first fires 206000, in that answer's pos_list, and not before.
func TestEngine_Siren_StagesOpenWithPawns(t *testing.T) {
	const chapterMap = 206
	now := time.Now()
	game := newGame(t)
	c := newTestCommander(t, game.DB, now)
	worldOfTest(t, game, c.ID, chapterMap)
	_, _, err := game.commit(context.Background(), c.ID, func(tx *Tx) error {
		state, err := tx.worldState(now)
		if err != nil {
			return err
		}
		m, err := tx.worldMap(state, chapterMap)
		if err != nil {
			return err
		}
		ids := eventsOf(m)
		if !slices.Contains(ids, 20600) || slices.Contains(ids, 20601) {
			t.Fatalf("the new map 206: %v (expected 20600 without 20601)", ids)
		}
		op := &worldOp{tx: tx, now: now, state: state, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
		// entry 20600 already ran (the game runs it by itself on entering) and
		// placed its pawns; one is left with its trigger pending: it does not open
		m.Attachments = slices.DeleteFunc(m.Attachments, func(a *worldAttachment) bool { return a.Type == worldAttachEvent && a.ID == 20600 })
		m.addAttachment(newWorldEvent(20610, 8, 3))
		op.happened.Triggers = []uint32{206000}
		op.releaseStoryStages()
		if slices.Contains(eventsOf(m), 20601) {
			t.Fatal("20601 opened with a pawn that still fires 206000")
		}
		// the last pawn already fired: it opens, and its cell goes in the answer
		m.Attachments = slices.DeleteFunc(m.Attachments, func(a *worldAttachment) bool { return a.ID == 20610 })
		op.releaseStoryStages()
		if !slices.Contains(eventsOf(m), 20601) {
			t.Fatal("20601 did not open with the last 206000")
		}
		if len(op.cells) == 0 {
			t.Error("20601's cell was not marked for the pos_list")
		}
		// a map made before the stages (all placed, some already played): nothing
		// opens again
		old := *m
		old.Generation = worldMapGeneration
		old.Attachments = slices.DeleteFunc(slices.Clone(m.Attachments), func(a *worldAttachment) bool { return a.ID == 20601 })
		oldOp := &worldOp{tx: tx, now: now, state: state, m: &old, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
		oldOp.happened.Triggers = []uint32{206000}
		oldOp.releaseStoryStages()
		if slices.Contains(eventsOf(&old), 20601) {
			t.Error("20601 opened again on a map made before the stages")
		}
		// again: it does not duplicate it
		op.releaseStoryStages()
		n := 0
		for _, id := range eventsOf(m) {
			if id == 20601 {
				n++
			}
		}
		if n != 1 {
			t.Errorf("20601 is there %d times", n)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// in the tutorial (map 202) node 20252, which is there from the start,
// fires 202000 like scanner nodes 20250 and 20251, which only arrive on
// defeating pawn 20230. The NY City stage (20201) waits for those: with
// 20230 on the map it does not open even if 20252 already fired (the bot
// showed it: the fleet went to NY City without passing through the
// scanner).
func TestEngine_Siren_TutorialWaitOnScanner(t *testing.T) {
	const chapterMap = 202
	now := time.Now()
	game := newGame(t)
	c := newTestCommander(t, game.DB, now)
	worldOfTest(t, game, c.ID, chapterMap)
	_, _, err := game.commit(context.Background(), c.ID, func(tx *Tx) error {
		state, err := tx.worldState(now)
		if err != nil {
			return err
		}
		m, err := tx.worldMap(state, chapterMap)
		if err != nil {
			return err
		}
		ids := eventsOf(m)
		if !slices.Contains(ids, 20230) || !slices.Contains(ids, 20252) || slices.Contains(ids, 20201) {
			t.Fatalf("the new map 202: %v (expected 20230 and 20252, without 20201)", ids)
		}
		remove := func(id uint32) {
			m.Attachments = slices.DeleteFunc(m.Attachments, func(a *worldAttachment) bool { return a.Type == worldAttachEvent && a.ID == id })
		}
		op := &worldOp{tx: tx, now: now, state: state, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
		op.happened.Triggers = []uint32{202000}
		remove(20252) // the resource node already fired
		op.releaseStoryStages()
		if slices.Contains(eventsOf(m), 20201) {
			t.Fatal("20201 opened with pawn 20230 not defeated (the scanner has not arrived yet)")
		}
		remove(20230) // defeated: the scanner nodes arrived and fired
		op.releaseStoryStages()
		if !slices.Contains(eventsOf(m), 20201) {
			t.Fatal("20201 did not open with the whole scanner done")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// in the tutorial (map 202) the fleets arrive next to its entry 20200
// (7, 2), inside the lower-left pocket where 20220 (4, 1) is; before they
// arrived at (0, 10), on the other side of the walls, and the tutorial
// could not be played.
func TestEngine_Siren_TutorialEntersInItsPocket(t *testing.T) {
	random := worldRandomMaps[202]
	m := generateWorldMap(202, random.Templates[0][0], 1)
	cells := worldStartCells(m, 2)
	if len(cells) != 2 {
		t.Fatalf("arrival cells: %v", cells)
	}
	for _, cell := range cells {
		if cell[0] < 3 || cell[1] > 2 {
			t.Errorf("a fleet arrives at %v, outside the entry's pocket (rows 3-7, columns 0-2)", cell)
		}
	}
	// a story map with the entry at (0, 0) keeps the old rule
	if _, ok := storyArrival(generateWorldMap(206, worldRandomMaps[206].Templates[0][0], 1)); ok {
		t.Error("map 206 (entry at (0, 0)) has no arrival cell of its own")
	}
}

func eventsOf(m *worldMap) []uint32 {
	var ids []uint32
	for _, a := range m.Attachments {
		if a.Type == worldAttachEvent {
			ids = append(ids, a.ID)
		}
	}
	return ids
}

// the monthly reset keeps the story missions, in progress (2603, chapter 5)
// and delivered (2004); it still keeps the research ones (3101) and drops
// the daily ones (210000).
func TestEngine_Siren_ResetKeepsStory(t *testing.T) {
	state := &worldState{MapID: 32, Tasks: []worldTask{
		{ID: 2004, AcceptTime: 1, SubmitTime: 2, Progress: 1},
		{ID: 2603, AcceptTime: 3},
		{ID: 3101, AcceptTime: 4},
		{ID: 210000, AcceptTime: 5},
	}}
	state.Count.Progress = 150
	next := state.reset(time.Now())
	var ids []uint32
	for _, task := range next.Tasks {
		ids = append(ids, task.ID)
	}
	for _, want := range []uint32{2004, 2603, 3101} {
		if !slices.Contains(ids, want) {
			t.Errorf("the reset dropped mission %d: left %v", want, ids)
		}
	}
	if slices.Contains(ids, 210000) {
		t.Errorf("the reset kept daily 210000: %v", ids)
	}
	if task := next.task(2603); task == nil || !task.alive() {
		t.Errorf("2603 is no longer in progress: %+v", task)
	}
}

// the events a replacement (39, 51) or a choice (38) brings are not placed
// at the start: Memphis's "after" sign (26013) is not on the freshly made
// map 260, and 39 [5100, 5102]'s destination 5102 does not count as a start
// event.
func TestEngine_Siren_ReplacementsNoGoOfLogin(t *testing.T) {
	for _, id := range []uint32{26013, 5102} {
		if !worldSpawnedEvents[id] {
			t.Errorf("%d is not among the events placed later", id)
		}
	}
	random, ok := worldRandomMaps[260]
	if !ok || len(random.Templates) == 0 {
		t.Fatal("no map 260")
	}
	m := generateWorldMap(260, random.Templates[0][0], 1)
	if ids := eventsOf(m); slices.Contains(ids, 26013) {
		t.Errorf("26013 placed at the start of map 260: %v", ids)
	}
}

// an official port offers no missions (task_list empty since 2022-01:
// world_port_data's pools were the 37 dailies and were emptied). Each
// research mission (server_type 2) is given by some event with its type 5
// effect, so none is left without a path: those of each chapter, the
// closing events (20900 gives 3101).
func TestEngine_Siren_PortsWithoutMissions(t *testing.T) {
	state := &worldState{MapID: 1}
	state.Count.Progress = 300
	for _, port := range []uint32{1, 2, 3, 4} {
		if got := state.portTasks(port); len(got) != 0 {
			t.Errorf("port %d offers %v", port, got)
		}
	}
	given := map[uint32]bool{}
	for _, ev := range worldEvents {
		for _, id := range ev.Effect {
			if effect := worldEffects[id]; effect.EffectType == worldEffectAcceptTask {
				if p := paramUints(effectParams(effect)); len(p) > 0 {
					given[p[0]] = true
				}
			}
		}
	}
	for id, config := range worldTasks {
		if config.ServerType == worldTaskServerPort && !given[id] {
			t.Errorf("research mission %d is given by no event", id)
		}
	}
	if !slices.Contains(storyChain(20900, nil), 20900) || !given[3101] {
		t.Error("3101 must come from chapter 1's closing (20900)")
	}
}

// TestEngine_Minigames_WithoutGearThatClientNoHas: a minigame's final
// reward does not give gear 2 of the marker [3, 2, 1] (no row in
// equip_data_template: the game's depot stopped loading).
func TestEngine_Minigames_WithoutGearThatClientNoHas(t *testing.T) {
	if _, ok := equipTemplates[2]; ok {
		t.Skip("gear 2 has a template in this data")
	}
	hub, ok := miniGameHub[54]
	if !ok || hub.Reward == 0 {
		t.Fatal("no hub 54 (activity 5202) with a reward")
	}
	for _, drop := range clientHoldableDrops(hub.ultimate) {
		if drop[0] == dropTypeEquip && drop[1] == 2 {
			t.Fatalf("hub 54's final reward still gives gear 2: %v", hub.ultimate)
		}
	}
	if got := clientHoldableDrops([][]uint32{{dropTypeEquip, 2, 1}, {1, 1, 100}}); len(got) != 1 || got[0][0] != 1 {
		t.Errorf("filter: %v", got)
	}
}

// the Enforcer practices start with the events of their family that no
// effect brings, one per entry of their grid (the walls, on all their
// cells), as the client's table says; before they had random enemies and
// boxes. X250 is not there at the start.
func TestOracle_Siren_PracticeEnforcer(t *testing.T) {
	expected := map[uint32][]uint32{
		44000: {7022000, 7022001, 7022002, 7022100, 7022110, 7022200, 7022210, 7022300, 7022305, 7022310, 7022315, 7022320, 7022325, 7022330, 7022335, 7022340, 7022500},
		44001: {7023000, 7023001, 7023002, 7023003, 7023004, 7023100, 7023101, 7023102, 7023110, 7023200, 7023210, 7023220, 7023300, 7023500},
		44002: {7024000, 7024001, 7024002, 7024003, 7024100, 7024101, 7024102, 7024110, 7024200, 7024210, 7024220, 7024300, 7024500},
	}
	for chapterMap, ids := range expected {
		random, ok := worldRandomMaps[chapterMap]
		if !ok || len(random.Templates) == 0 {
			t.Fatalf("map %d without a template", chapterMap)
		}
		m := generateWorldMap(chapterMap, random.Templates[0][0], 1)
		countRows := map[uint32]int{}
		for _, a := range m.Attachments {
			if a.Type == worldAttachEvent {
				countRows[a.ID]++
			}
		}
		got := slices.Sorted(maps.Keys(countRows))
		if !slices.Equal(got, ids) {
			t.Errorf("map %d: events %v, expected %v", chapterMap, got, ids)
		}
		if m.Generation < worldStoryGeneration {
			t.Errorf("map %d: generation %d, expected the one with X250 held back", chapterMap, m.Generation)
		}
	}
	m := generateWorldMap(44000, worldRandomMaps[44000].Templates[0][0], 1)
	countRows := map[uint32]int{}
	for _, a := range m.Attachments {
		countRows[a.ID]++
	}
	if countRows[7022100] != 2 || countRows[7022340] != 4 || countRows[7022002] != 4 {
		t.Errorf("44000: fleets %d (2), enclosure %d (4), wall 7022002 %d (4)", countRows[7022100], countRows[7022340], countRows[7022002])
	}
}

// X250 arrives at (0,0) when the last device falls, only once: with a
// device standing it does not arrive, and after X250 lifts the enclosure it
// does not come back.
func TestEngine_Siren_PracticeSecondEnforcerStage(t *testing.T) {
	random := worldRandomMaps[44000]
	fresh := func() *worldMap { return generateWorldMap(44000, random.Templates[0][0], 1) }
	run := func(m *worldMap) {
		op := &worldOp{state: &worldState{}, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
		op.happened.Triggers = []uint32{7000300}
		op.releaseStoryStages()
	}
	remove := func(m *worldMap, ids ...uint32) {
		m.Attachments = slices.DeleteFunc(m.Attachments, func(a *worldAttachment) bool { return slices.Contains(ids, a.ID) })
	}
	has := func(m *worldMap) bool {
		return slices.ContainsFunc(m.Attachments, func(a *worldAttachment) bool { return a.ID == 7022250 && a.Row == 0 && a.Column == 0 })
	}
	m := fresh()
	remove(m, 7022200)
	run(m)
	if has(m) {
		t.Error("X250 arrived with device 7022210 standing")
	}
	remove(m, 7022210)
	run(m)
	if !has(m) {
		t.Fatal("X250 did not arrive at (0,0) with both devices down")
	}
	remove(m, 7022250, 7022340)
	run(m)
	if has(m) {
		t.Error("X250 came back after lifting the enclosure")
	}
}

// NY City's signs (20271 to 20273, a wall with only marker 410121) leave
// their cell to an event of their family that arrives there (supplies 20274
// to 20276); a sign alone stays. A saved map with both is fixed on loading.
func TestEngine_Siren_SignsLowSupplies(t *testing.T) {
	for _, id := range []uint32{20271, 20272, 20273} {
		if !worldSign(id) {
			t.Errorf("%d is not a sign according to the table", id)
		}
	}
	for _, id := range []uint32{20274, 20275, 20276} {
		if worldSign(id) {
			t.Errorf("%d (supplies) is taken as a sign", id)
		}
	}
	m := &worldMap{RandomID: 1}
	m.addAttachment(newWorldEvent(20271, 3, 6))
	m.addAttachment(newWorldEvent(20274, 3, 6))
	m.addAttachment(newWorldEvent(20272, 2, 8))
	if !dropCoveredSigns(m) {
		t.Fatal("it did not remove the covered sign")
	}
	var ids []uint32
	for _, a := range m.Attachments {
		ids = append(ids, a.ID)
	}
	slices.Sort(ids)
	if !slices.Equal(ids, []uint32{20272, 20274}) {
		t.Errorf("left %v, expected the lone sign 20272 and supplies 20274", ids)
	}
	if dropCoveredSigns(m) {
		t.Error("a second pass changed something")
	}
}

// the weather and fog devices are replacements in the client's table
// (5137: 39 [5100, 5102]; 5215: 51 [[5200, 5203], [5207, 5203]]), and the
// engine applies them even if their event is not a stronghold's or the
// Arbiter's: the source with infection 1 leaves the map.
func TestOracle_Siren_ReplacementsOfWeather(t *testing.T) {
	if e := worldEffects[5137]; e.EffectType != worldEffectReplace || fmt.Sprint(paramUints(effectParams(e))) != "[5100 5102]" {
		t.Fatalf("5137: type %d %s, expected 39 [5100 5102]", e.EffectType, e.Params)
	}
	if e := worldEffects[5215]; e.EffectType != worldEffectReplaceMany {
		t.Fatalf("5215: type %d, expected 51", e.EffectType)
	}
	for _, tc := range []struct {
		effect uint32
		source uint32
		stays  uint32
	}{{5137, 5100, 5102}, {5215, 5200, 5203}, {5215, 5207, 5203}} {
		m := &worldMap{RandomID: 22}
		m.addAttachment(newWorldEvent(tc.source, 1, 1))
		op := &worldOp{state: &worldState{}, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
		device := newWorldEvent(5101, 2, 2)
		if err := op.runEffect(device, tc.effect, 0); err != nil {
			t.Fatal(err)
		}
		if got := eventsOf(m); !slices.Equal(got, []uint32{tc.stays}) {
			t.Errorf("effect %d on %d: left %v, expected %d", tc.effect, tc.source, got, tc.stays)
		}
	}
}

// a saved map with the weather source and its device already destroyed
// (maps 22 and 33 were left like that) is fixed on loading; without the
// device destroyed it is not touched.
func TestEngine_Siren_WeatherRepairedOnLoad(t *testing.T) {
	m := &worldMap{RandomID: 22}
	m.addAttachment(newWorldEvent(5100, 4, 4))
	m.addAttachment(newWorldEvent(5103, 6, 6))
	if !repairWeatherSources(m) || !slices.Equal(slices.Sorted(slices.Values(eventsOf(m))), []uint32{5102, 5103}) {
		t.Errorf("with 5103: left %v, expected 5102 and 5103", eventsOf(m))
	}
	n := &worldMap{RandomID: 33}
	n.addAttachment(newWorldEvent(5100, 4, 4))
	n.addAttachment(newWorldEvent(5101, 6, 6))
	if repairWeatherSources(n) {
		t.Errorf("without a used device the map changed: %v", eventsOf(n))
	}
}

// each effect 47 of the table is one cell and names the event that runs it
// (610 in 510), and running it leaves the island as scenery (attachment type
// 10) on its cell, which the game draws; before the island went away and
// only its invisible plugs were left.
func TestOracle_Siren_IslandsAsScenery(t *testing.T) {
	owners := map[uint32]uint32{}
	for id, ev := range worldEvents {
		for _, e := range ev.Effect {
			owners[e] = id
		}
	}
	n := 0
	for id, e := range worldEffects {
		if e.EffectType != worldEffectScenery {
			continue
		}
		n++
		if want := fmt.Sprintf("[[[0],[0],%d]]", owners[id]); strings.ReplaceAll(string(e.Params), " ", "") != want {
			t.Errorf("effect %d: %s, expected %s", id, e.Params, want)
		}
	}
	if n == 0 {
		t.Fatal("no effects 47 in the table")
	}
	m := &worldMap{RandomID: 22}
	island := newWorldEvent(510, 3, 3)
	m.addAttachment(island)
	op := &worldOp{state: &worldState{}, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
	if err := op.runEffect(island, 610, 0); err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(m.Attachments, func(a *worldAttachment) bool {
		return a.Type == worldAttachArtifact && a.ID == 510 && a.Row == 3 && a.Column == 3
	}) {
		t.Errorf("island 510 was not left as scenery at (3,3): %v", m.Attachments)
	}
}

// effect 23 places terrain (land_list) also from events that are not a
// stronghold's or the Arbiter's, and understands the flat [row, column,
// type, ...] absolute-cell format.
func TestEngine_Siren_TerrainInAllEvent(t *testing.T) {
	owners := map[uint32]uint32{}
	for id, ev := range worldEvents {
		for _, e := range ev.Effect {
			owners[e] = id
		}
	}
	var nested, flatID uint32
	for _, id := range slices.Sorted(maps.Keys(worldEffects)) {
		e := worldEffects[id]
		if e.EffectType != worldEffectTerrain || worldScripted(owners[id]) {
			continue
		}
		params := effectParams(e)
		if len(params) == 0 {
			continue
		}
		var entry []json.RawMessage
		if json.Unmarshal(params[0], &entry) != nil || len(entry) < 3 || rawUint(entry[2]) == 0 {
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(string(entry[0])), "[") {
			if nested == 0 {
				nested = id
			}
		} else if flatID == 0 {
			flatID = id
		}
	}
	if nested == 0 || flatID == 0 {
		t.Fatalf("no test effects 23: nested %d, flat %d", nested, flatID)
	}
	// nested: from any cell of a template it lands on
	try := func(effect uint32, row, col func(*worldTemplate) [][2]uint32) bool {
		for _, tid := range slices.Sorted(maps.Keys(worldTemplates)) {
			template := worldTemplates[tid]
			for _, cell := range row(template) {
				m := &worldMap{TemplateID: tid}
				op := &worldOp{state: &worldState{}, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
				ev := newWorldEvent(owners[effect], cell[0], cell[1])
				if err := op.runEffect(ev, effect, 0); err != nil {
					t.Fatal(err)
				}
				if slices.ContainsFunc(m.Lands, func(l worldLand) bool { return l.Type != 0 }) {
					return true
				}
			}
		}
		return false
	}
	cells := func(template *worldTemplate) [][2]uint32 {
		var out [][2]uint32
		for _, c := range template.Grids {
			out = append(out, [2]uint32{c.Row, c.Column})
			if len(out) == 40 {
				break
			}
		}
		return out
	}
	if !try(nested, cells, nil) {
		t.Errorf("nested effect %d (event %d) placed no terrain", nested, owners[nested])
	}
	if !try(flatID, func(*worldTemplate) [][2]uint32 { return [][2]uint32{{0, 0}} }, nil) {
		t.Errorf("flat effect %d (event %d) placed no terrain in any template", flatID, owners[flatID])
	}
}

// effect 53 puts its sequence before the effects the event has left (the
// Siren Scanning Facility: 1445 = 53 [1446, 1447, 1448]); before it was
// discarded.
func TestEngine_Siren_SequenceOfEffects(t *testing.T) {
	e := worldEffects[1445]
	if e.EffectType != worldEffectSequence || fmt.Sprint(paramUints(effectParams(e))) != "[1446 1447 1448]" {
		t.Fatalf("1445: type %d %s, expected 53 [1446 1447 1448]", e.EffectType, e.Params)
	}
	m := &worldMap{RandomID: 22}
	ev := newWorldEvent(1401, 1, 1)
	ev.Effects = []uint32{9999}
	m.addAttachment(ev)
	op := &worldOp{state: &worldState{}, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
	if err := op.runEffect(ev, 1445, 0); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(ev.Effects, []uint32{1446, 1447, 1448, 9999}) {
		t.Errorf("effects left: %v, expected [1446 1447 1448 9999]", ev.Effects)
	}
}

// an event that appears through an effect goes once per mention, on a cell
// of the union of its entries: 5133 = 10 [5101] brings a single weather
// tower (its grid has 4 strips) and 5140 = 10 [5104, 5104] two nodes (a ring
// of 4 entries). Before one copy per entry came out: up to 4 towers and 8
// nodes.
func TestEngine_Siren_ACopyByMention(t *testing.T) {
	tid := worldRandomMaps[22].Templates[0][0]
	template := worldTemplates[tid]
	var rows, columns uint32
	for _, c := range template.Grids {
		rows, columns = max(rows, c.Row), max(columns, c.Column)
	}
	for _, tc := range []struct {
		effect, event uint32
		copyCount     int
	}{{5133, 5101, 1}, {5140, 5104, 2}} {
		m := &worldMap{RandomID: 22, TemplateID: tid}
		op := &worldOp{state: &worldState{}, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
		origin := newWorldEvent(5100, rows/2, columns/2)
		m.addAttachment(origin)
		if err := op.runEffect(origin, tc.effect, 0); err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, a := range m.Attachments {
			if a.ID == tc.event {
				n++
			}
		}
		if n != tc.copyCount {
			t.Errorf("effect %d: %d copies of %d, expected %d", tc.effect, n, tc.event, tc.copyCount)
		}
	}
}

// a zone that is deleted on leaving to start anew does not come back the
// same: each time it counts and changes the seed (a map that never started
// anew keeps its own).
func TestEngine_Siren_ZoneThatStartsNewOf(t *testing.T) {
	state := &worldState{}
	if state.remakeSalt(22) != 0 {
		t.Fatal("a map that never started anew changes its seed")
	}
	tid := worldRandomMaps[22].Templates[0][0]
	seed := worldSeed(1, 1, 22)
	before := generateWorldMap(22, tid, seed^state.remakeSalt(22))
	state.countRemake(22)
	after := generateWorldMap(22, tid, seed^state.remakeSalt(22))
	places := func(m *worldMap) string { return fmt.Sprint(m.Attachments) }
	if places(before) == places(after) {
		t.Error("the zone started anew the same as before")
	}
}

// a saved map rebuilt by a newer generator notifies once (SC_33107.is_reset
// 1, the world_map_version gametip); the next request no longer does.
func TestEngine_Siren_NoticeOfMapRebuilt(t *testing.T) {
	game := newGame(t)
	now := time.Now()
	c := newTestCommander(t, game.DB, now)
	worldOfTest(t, game, c.ID, 1)
	tid := worldRandomMaps[22].Templates[0][0]
	_, _, err := game.commit(context.Background(), c.ID, func(tx *Tx) error {
		state, err := tx.worldState(now)
		if err != nil {
			return err
		}
		state.Maps = append(state.Maps, worldMapID{RandomID: 22, TemplateID: tid})
		if err := tx.saveWorldState(state); err != nil {
			return err
		}
		return tx.saveWorldMap(&worldMap{RandomID: 22, TemplateID: tid, Generation: 1})
	})
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []uint32{1, 0} {
		client := fakeClient(c.ID)
		if err := game.handleWorldMapReq(client, &protobuf.CS_33106{Id: proto.Uint32(22)}); err != nil {
			t.Fatal(err)
		}
		if got := firstOne[*protobuf.SC_33107](t, client, 33107).GetIsReset(); got != want {
			t.Errorf("request %d: is_reset %d, expected %d", i+1, got, want)
		}
	}
}

// an already secured Safe Zone that is left without infection again gets its
// closing event (family + 401, the one that puts the clean mark) and only
// with that mark starts anew on leaving, like the client's NeedClear; before
// the server rebuilt it on its own and charged an entry the game did not
// show.
func TestEngine_Siren_SafeZoneCleanNewOf(t *testing.T) {
	var zone uint32
	for _, id := range slices.Sorted(maps.Keys(worldZones)) {
		if worldZones[id] == worldZoneSafe && len(worldRandomMaps[id].Templates) > 0 {
			zone = id
			break
		}
	}
	if zone == 0 {
		t.Fatal("no Safe Zone in the tables")
	}
	tid := worldRandomMaps[zone].Templates[0][0]
	closing := worldFamilyEvent(tid, worldControllerSafeClosed)
	if closing == 0 {
		t.Fatalf("template %d has no closing event", tid)
	}
	run := func(isSecured bool) *worldMap {
		m := &worldMap{RandomID: zone, TemplateID: tid}
		state := &worldState{}
		if isSecured {
			state.CleanChapters = []uint32{zone}
		}
		op := &worldOp{state: state, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
		op.reclearSafeZone()
		return m
	}
	if m := run(true); !slices.Contains(eventsOf(m), closing) {
		t.Errorf("secured and clean Safe Zone without its closing %d: %v", closing, eventsOf(m))
	}
	if m := run(false); len(eventsOf(m)) != 0 {
		t.Errorf("unsecured Safe Zone got events: %v", eventsOf(m))
	}
	if (&worldMap{RandomID: zone, TemplateID: tid}).needClear() {
		t.Error("clean Safe Zone without the mark starts anew (the client would not)")
	}
	if !(&worldMap{RandomID: zone, TemplateID: tid, Clear: true}).needClear() {
		t.Error("Safe Zone with the clean mark does not start anew")
	}
}

// the fleets drop their loads (Energy Matrix) on leaving a map, as the
// client does; before the load stayed on the server and blocked
// redeployment.
func TestEngine_Siren_LoadsOnChangeOfMap(t *testing.T) {
	game := newGame(t)
	now := time.Now()
	c := newTestCommander(t, game.DB, now)
	worldOfTest(t, game, c.ID, 1)
	_, _, err := game.commit(context.Background(), c.ID, func(tx *Tx) error {
		state, err := tx.worldState(now)
		if err != nil {
			return err
		}
		state.Fleets = []*worldFleet{{ID: 1, Carries: []uint32{1}}}
		m, err := tx.worldMap(state, 1)
		if err != nil || m == nil {
			t.Fatalf("map 1: %v", err)
		}
		op := &worldOp{tx: tx, now: now, state: state, m: m, fleet: state.Fleets[0], reply: &protobuf.SC_33104{}, rng: worldRand(1)}
		if err := op.switchMap(2, 0, nil, false); err != nil {
			t.Fatalf("switchMap: %v", err)
		}
		if len(state.Fleets[0].Carries) != 0 {
			t.Errorf("the fleet still has loads on changing maps: %v", state.Fleets[0].Carries)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// the 72 zone files have their zone in the data (one per map) and their
// spawner exists in the client's table; generating its zone brings the one
// of file 1 of folder 1 (110000).
func TestEngine_Siren_FilesOfZone(t *testing.T) {
	total := 0
	for chapterMap, ids := range worldRecordSpawners() {
		for _, id := range ids {
			total++
			if _, ok := worldEvents[id]; !ok {
				t.Errorf("map %d: spawner %d is not in world_event_data", chapterMap, id)
			}
		}
	}
	if total != 72 {
		t.Fatalf("%d files with a zone, expected 72", total)
	}
	var chapterMap uint32
	for id, ids := range worldRecordSpawners() {
		if slices.Contains(ids, 110000) {
			chapterMap = id
		}
	}
	random := worldRandomMaps[chapterMap]
	m := generateWorldMap(chapterMap, random.Templates[0][0], 1)
	placeRecordSpawners(m, worldRand(1))
	if !slices.Contains(eventsOf(m), 110000) {
		t.Errorf("zone %d does not have spawner 110000: %v", chapterMap, eventsOf(m))
	}
}

// Operation Siren's exchange shop (genres "world" and
// "world_collection_task") sells with CS_16001: it charges the vouchers,
// counts the purchase in out_shop_buy_list and respects the limit; the
// logger gives its world item and accepts its file mission, and another is
// not sold while that mission is alive. Before everything was refused
// ("genre not sold"). The monthly reset restocks the "world" ones and keeps
// the loggers.
func TestEngine_Siren_ShopOfVouchers(t *testing.T) {
	now := time.Now()
	game := newGame(t)
	c := newTestCommander(t, game.DB, now)
	worldOfTest(t, game, c.ID, 1)
	_, _, err := game.commit(context.Background(), c.ID, func(tx *Tx) error {
		return tx.AddResource(worldResource, 5000)
	})
	if err != nil {
		t.Fatal(err)
	}
	buy := func(id, n uint32) uint32 {
		t.Helper()
		client := fakeClient(c.ID)
		if err := game.handleShopping(client, &protobuf.CS_16001{Id: proto.Uint32(id), Number: proto.Uint32(n)}); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_16002](t, client, 16002).GetResult()
	}
	theState := func() *worldState {
		t.Helper()
		var state *worldState
		_, _, err := game.commit(context.Background(), c.ID, func(tx *Tx) (err error) {
			state, err = tx.worldState(now)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return state
	}
	if r := buy(100003, 3); r != 0 { // R5 logger, limit 3
		t.Fatalf("buying 3 of 100003: result %d", r)
	}
	if r := buy(100003, 1); r == 0 {
		t.Error("100003 went over its limit of 3")
	}
	s := theState()
	if s.outShopBought(100003) != 3 || s.Items == nil {
		t.Errorf("purchases %d (3), items %v", s.outShopBought(100003), s.Items)
	}
	if r := buy(100100, 1); r != 0 { // logger X1: mission 10000
		t.Fatalf("buying logger X1: result %d", r)
	}
	s = theState()
	if task := s.task(10000); task == nil || !task.alive() {
		t.Fatalf("the logger did not give its mission 10000: %v", task)
	}
	if r := buy(100101, 1); r == 0 {
		t.Error("another logger was sold with a file mission alive")
	}
	spent := uint32(3*80 + 800)
	var vouchers uint32
	_, _, err = game.commit(context.Background(), c.ID, func(tx *Tx) error {
		rows, err := tx.ListResources(tx.ctx, c.ID)
		for _, row := range rows {
			if row.ResourceID == worldResource {
				vouchers = row.Amount
			}
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if vouchers != 5000-spent {
		t.Errorf("vouchers: %d, expected %d", vouchers, 5000-spent)
	}
	next := s.reset(now)
	if next.outShopBought(100003) != 0 || next.outShopBought(100100) != 1 {
		t.Errorf("after the reset: 100003 %d (0), logger %d (1)", next.outShopBought(100003), next.outShopBought(100100))
	}
}

// each File Zones template starts with its family (200000-200040 →
// 301-305, 200100-200140 → 311-315, 200200 → 321): the walls and the fleet
// generators, without the random filler or the X100 walls; defeating a
// fleet gives the file missions' trigger. And delivering a file mission
// gives its file.
func TestEngine_Siren_ZonesOfFile(t *testing.T) {
	expected := map[uint32]uint32{200000: 301, 200040: 305, 200100: 311, 200140: 315, 200200: 321}
	for tid, family := range expected {
		random := uint32(20020 + (tid-200000)/100)
		if got := worldFileZoneFamily(random, tid); got != family {
			t.Errorf("template %d: family %d, expected %d", tid, got, family)
			continue
		}
		m := generateWorldMap(random, tid, 7)
		ids := eventsOf(m)
		if !slices.Contains(ids, family*1000+10) && family != 321 {
			t.Errorf("template %d without generator %d: %v", tid, family*1000+10, ids)
		}
		for _, id := range ids {
			if id/1000 != family {
				t.Errorf("template %d with a foreign event %d (filler)", tid, id)
			}
			if id%1000 == 100 || id == 321010 {
				t.Errorf("template %d with %d, which does not go at the start", tid, id)
			}
		}
	}
	m := generateWorldMap(20022, 200200, 7)
	for _, id := range []uint32{321050, 321051, 321052} {
		if !slices.Contains(eventsOf(m), id) {
			t.Errorf("321 without its fleet %d (trigger 2501002)", id)
		}
	}
	// mission 10000 ("File Mission 141-1") gives file 14101
	if got := worldMissionFiles()[10000]; !slices.Equal(got, []uint32{14101}) {
		t.Errorf("files of 10000: %v, expected [14101]", got)
	}
	double := 0
	for _, files := range worldMissionFiles() {
		if len(files) == 2 {
			double++
		}
	}
	// 100 since 9.3.400: the tenth Classified Files Mission Logger adds ten
	if len(worldMissionFiles()) != 100 || double == 0 {
		t.Errorf("%d missions with a file (100), %d with two", len(worldMissionFiles()), double)
	}
	state := &worldState{}
	if drops := state.grantMissionFiles(10000); len(drops) != 1 || drops[0].GetType() != dropTypeWorldCollection || !slices.Contains(state.Count.Collections, 14101) {
		t.Errorf("delivering 10000: %v, collection %v", drops, state.Count.Collections)
	}
}

// an abyssal zone starts with its layout from the tables (walls, lock
// devices, corner scanners) on its cells, not open; and from the arrival
// cell the fleet reaches the lock device (13,6) and both scanners.
func TestEngine_Siren_ZoneAbyssal(t *testing.T) {
	var zone, tid uint32
	for _, id := range slices.Sorted(maps.Keys(worldZones)) {
		if worldZones[id] == worldZoneAbyssal && len(worldRandomMaps[id].Templates) > 0 {
			zone, tid = id, worldRandomMaps[id].Templates[0][0]
			break
		}
	}
	if zone == 0 {
		t.Fatal("no abyssal zone in the tables")
	}
	m := generateWorldMap(zone, tid, 3)
	ids := eventsOf(m)
	for _, id := range []uint32{4100000, 4100102, 4100104, 4100105, 4100200, 4100211, 4100220, 4100221} {
		if !slices.Contains(ids, id) {
			t.Errorf("template %d without %d: %v", tid, id, ids)
		}
	}
	for _, id := range ids {
		if n := id % 1000; id/1000 == 4100 && n >= 51 && n <= 99 {
			t.Errorf("an Enforcer %d placed from the start", id)
		}
	}
	start := worldStartCells(m, 1)
	if len(start) == 0 {
		t.Fatal("no arrival cell")
	}
	closed := 0
	for _, destination := range [][2]uint32{{14, 0}, {14, 12}} {
		if path := m.findPath(start[0], destination, nil, nil); len(path) == 0 {
			closed++
		}
	}
	if closed != 2 {
		t.Errorf("the corners must start closed by their walls (%d of 2)", closed)
	}
	// 4100211's automatic effects on the fleet's arrival: they remove the
	// center ring and the Siren fog from the path
	op := &worldOp{state: &worldState{}, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
	for _, a := range slices.Clone(m.Attachments) {
		if a.ID != 4100211 {
			continue
		}
		for _, effect := range []uint32{41002112, 41002113} {
			if err := op.runEffect(a, effect, 0); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, destination := range [][2]uint32{{13, 6}, {14, 0}, {14, 12}} {
		if path := m.findPath(start[0], destination, nil, nil); len(path) == 0 {
			t.Errorf("from %v %v cannot be reached", start[0], destination)
		}
	}
}

// leaving through a map's exit (OpReqJumpOut) forgets the maps of its
// reset_map: its own and, in the two-map facilities (840/841), both; the
// map arrived at stays.
func TestEngine_Siren_SortieResetsMaps(t *testing.T) {
	if r, ok := worldTemplateResets[8400]; !ok || !slices.Equal(r.ResetMap, []uint32{840, 841}) {
		t.Fatalf("world_chapter_template_reset 8400: %v", r)
	}
	now := time.Now()
	game := newGame(t)
	c := newTestCommander(t, game.DB, now)
	_, _, err := game.commit(context.Background(), c.ID, func(tx *Tx) error {
		state := &worldState{Maps: []worldMapID{{RandomID: 840}, {RandomID: 841}, {RandomID: 1}}}
		other := &worldMap{RandomID: 841, TemplateID: 8410}
		if err := tx.saveWorldMap(other); err != nil {
			return err
		}
		op := &worldOp{tx: tx, state: state, m: &worldMap{RandomID: 1}, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
		if err := op.resetJumpedMaps(840, []uint32{840, 841}); err != nil {
			return err
		}
		if !slices.Contains(op.cleared, 840) {
			t.Errorf("the left map 840 does not start anew: %v", op.cleared)
		}
		if got := len(state.Maps); got != 1 || state.Maps[0].RandomID != 1 {
			t.Errorf("maps left: %v (only 1)", state.Maps)
		}
		saved, err := tx.worldMap(state, 841)
		if err != nil {
			return err
		}
		if saved != nil && saved.TemplateID == 8410 && len(saved.Attachments) == 0 && saved.Generation == 0 {
			t.Error("the saved 841 is still in the database")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// effect 15 removes from the map all the terrain of a type, 34 puts a buff
// on the acting fleet, and conditions completerandom/activerandom of 35 pick
// the Safe Zone when the zone is secured (or the Safe Zone already exists).
func TestEngine_Siren_EffectsAndNewConditions(t *testing.T) {
	m := &worldMap{RandomID: 22, Lands: []worldLand{{Row: 1, Column: 1, Type: 1}, {Row: 2, Column: 2, Type: 4}, {Row: 3, Column: 3, Type: 1}}}
	ev := newWorldEvent(1, 0, 0)
	m.addAttachment(ev)
	theFleet := &worldFleet{ID: 7}
	op := &worldOp{state: &worldState{Fleets: []*worldFleet{theFleet}}, m: m, fleet: theFleet, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
	if err := op.runEffect(ev, 823801, 0); err != nil { // 15 [1]: the currents
		t.Fatal(err)
	}
	if len(m.Lands) != 1 || m.Lands[0].Type != 4 || len(op.lands) != 2 {
		t.Errorf("after 15 [1]: terrain %v, cells notified %v", m.Lands, op.lands)
	}
	if err := op.runEffect(ev, 800032, 0); err != nil { // 34 [307]
		t.Fatal(err)
	}
	if !slices.ContainsFunc(theFleet.Buffs, func(b worldBuff) bool { return b.ID == 307 }) || !slices.Contains(op.groups, 7) {
		t.Errorf("after 34 [307]: buffs %v, fleets notified %v", theFleet.Buffs, op.groups)
	}
	cond := json.RawMessage(`["completerandom", 22]`)
	if op.condition(cond, ev) {
		t.Error("completerandom 22 with 22 not secured")
	}
	op.state.CleanChapters = []uint32{22}
	if !op.condition(cond, ev) {
		t.Error("completerandom 22 with 22 secured")
	}
	act := json.RawMessage(`["activerandom", 1066]`)
	if op.condition(act, ev) {
		t.Error("activerandom 1066 without the Safe Zone")
	}
	op.state.Maps = []worldMapID{{RandomID: 1066}}
	if !op.condition(act, ev) {
		t.Error("activerandom 1066 with the Safe Zone")
	}
}

// the fleet picked with OpReqSwitchFleet goes first in group_list (the
// client takes it as active on loading), and on a fog cell the vision is the
// fog's strength, not the initial one.
func TestEngine_Siren_FleetActiveAndVisionInFog(t *testing.T) {
	fleets := []*worldFleet{{ID: 1}, {ID: 2}, {ID: 3, Submarine: true}}
	got := activeFirst(fleets, 2)
	if got[0].ID != 2 || got[1].ID != 1 || got[2].ID != 3 || len(got) != 3 {
		t.Errorf("order with 2 active: %d %d %d", got[0].ID, got[1].ID, got[2].ID)
	}
	if got := activeFirst(fleets, 3); got[0].ID != 1 {
		t.Errorf("a submarine does not go first: %d", got[0].ID)
	}
	tid := worldRandomMaps[22].Templates[0][0]
	m := &worldMap{RandomID: 22, TemplateID: tid, Lands: []worldLand{{Row: 5, Column: 5, Type: worldTerrainFog, Distance: 1}}}
	discoverAround(m, 5, 5)
	if len(m.Discovered) > 5 {
		t.Errorf("in fog of strength 1, %d cells were discovered (up to 5)", len(m.Discovered))
	}
}

// the submarine order gives the fleet its ammunition (the sum of each
// submarine's, GetTotalAmmo) and stores it as bullet_max; the cost goes
// down with the skills' discount (World.CalcCDTimeCost with a single
// floor); on changing zone with support on, the submarines come back
// repaired and with full ammunition.
func TestEngine_Siren_OrderOfSubmarines(t *testing.T) {
	if got := worldCDCostDiscount([2]uint32{40, 0}, 0, 0, 1200); got != 35 {
		t.Errorf("40 with 12 %%: %d, expected 35", got)
	}
	if got := worldCDCostDiscount([2]uint32{100, 1000}, 0, 500, 1000); got != 45 {
		t.Errorf("100 halfway through the cooldown with 10 %%: %d, expected 45", got)
	}
	var sub uint32
	for _, id := range slices.Sorted(maps.Keys(shipStatistics)) {
		if shipTeams[shipTemplateOf(id).Type] == teamSubmarine && shipStatistics[id].Ammo > 0 && ownableShips[id].GroupType != 0 {
			sub = id
			break
		}
	}
	if sub == 0 {
		t.Fatal("no submarine in the tables")
	}
	now := time.Now()
	game := newGame(t)
	c := newTestCommander(t, game.DB, now)
	_, _, err := game.commit(context.Background(), c.ID, func(tx *Tx) error {
		info, err := tx.AddShip(sub)
		if err != nil {
			return err
		}
		fleet := &worldFleet{ID: 9, Submarine: true, Ships: []worldShip{{ID: info.GetId(), HPRant: 5000}}}
		state := &worldState{Fleets: []*worldFleet{fleet}, Stamina: worldStamina{Power: 200}}
		tid := worldRandomMaps[22].Templates[0][0]
		op := &worldOp{tx: tx, now: now, state: state, m: &worldMap{RandomID: 22, TemplateID: tid}, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
		if err := op.submarine(); err != nil {
			return err
		}
		if want := shipStatistics[sub].Ammo; fleet.BulletMax < want || fleet.Bullet != fleet.BulletMax {
			t.Errorf("ammunition %d/%d, expected at least %d", fleet.Bullet, fleet.BulletMax, want)
		}
		if fleet.Ships[0].HPRant != fullHP {
			t.Errorf("the submarine was not repaired: %d", fleet.Ships[0].HPRant)
		}
		fleet.Bullet, fleet.Ships[0].HPRant = 0, 3000
		op.resetSubmarine()
		if fleet.Bullet != fleet.BulletMax || fleet.Ships[0].HPRant != fullHP {
			t.Errorf("on changing zone: ammunition %d/%d, HP %d", fleet.Bullet, fleet.BulletMax, fleet.Ships[0].HPRant)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// the HP a value kit (201-204) heals is divided by getProperties'
// durability: with enhancement, affinity, retrofits and gear; with gear that
// adds HP, the divisor is larger than base and growth alone.
func TestEngine_Siren_KitsByValue(t *testing.T) {
	var gear uint32
	for _, id := range slices.Sorted(maps.Keys(equipEvasions)) {
		if equipEvasions[id].durability > 0 {
			gear = id
			break
		}
	}
	if gear == 0 {
		t.Fatal("no gear with durability in the tables")
	}
	now := time.Now()
	game := newGame(t)
	c := newTestCommander(t, game.DB, now)
	_, _, err := game.commit(context.Background(), c.ID, func(tx *Tx) error {
		info, err := tx.AddShip(101171)
		if err != nil {
			return err
		}
		without, err := tx.worldShipDurability(info.GetId())
		if err != nil {
			return err
		}
		base := guildShipAttr(db.GuildOperationShip{TemplateID: 101171, Level: 1}, 1)
		if without < base {
			t.Errorf("durability %v lower than the base %v", without, base)
		}
		if err := tx.Queries.SetShipEquipment(tx.ctx, db.SetShipEquipmentParams{ShipID: info.GetId(), Pos: 1, EquipID: gear}); err != nil {
			return err
		}
		with, err := tx.worldShipDurability(info.GetId())
		if err != nil {
			return err
		}
		if with != without+equipEvasions[gear].durability {
			t.Errorf("with gear %d: %v, expected %v + %v", gear, with, without, equipEvasions[gear].durability)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// the Data Logger (102, usage_world_clean) claims the pending zone rewards
// (flag 0) but does not count the zones as secured: clean_chapter does not
// change (before it added them and they showed as Secured).
func TestEngine_Siren_DataLogger(t *testing.T) {
	now := time.Now()
	game := newGame(t)
	c := newTestCommander(t, game.DB, now)
	worldOfTest(t, game, c.ID, 1)
	var award uint32
	for id := range worldEventCompletes {
		award = id
		break
	}
	_, _, err := game.commit(context.Background(), c.ID, func(tx *Tx) error {
		state, err := tx.worldState(now)
		if err != nil {
			return err
		}
		state.ChapterAwards = []worldChapterAward{{ID: 22, Award: award, Flag: 1}}
		state.addItem(102, 1)
		return tx.saveWorldState(state)
	})
	if err != nil {
		t.Fatal(err)
	}
	client := fakeClient(c.ID)
	if err := game.handleWorldItemUse(client, &protobuf.CS_33301{Id: proto.Uint32(102), Count: proto.Uint32(1)}); err != nil {
		t.Fatal(err)
	}
	if r := firstOne[*protobuf.SC_33302](t, client, 33302); r.GetResult() != 0 {
		t.Fatalf("using the Data Logger: result %d", r.GetResult())
	}
	_, _, err = game.commit(context.Background(), c.ID, func(tx *Tx) error {
		state, err := tx.worldState(now)
		if err != nil {
			return err
		}
		if state.ChapterAwards[0].Flag != 0 {
			t.Errorf("the zone reward is still unclaimed: %v", state.ChapterAwards)
		}
		if len(state.CleanChapters) != 0 {
			t.Errorf("the Data Logger secured zones: %v", state.CleanChapters)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// what is bought with open_directly (the 21 usage_drop the ports sell)
// arrives opened: an R5 logger gives coordinates, not the logger; what does
// not have it arrives as is.
func TestEngine_Siren_OpenAlone(t *testing.T) {
	if n := len(worldOpenDirectly()); n != 21 {
		t.Errorf("%d items with open_directly, expected 21", n)
	}
	got := openDirectly([]*protobuf.DROPINFO{dropInfo(dropTypeWorldItem, 2005, 2), dropInfo(dropTypeWorldItem, 102, 1)})
	for _, drop := range got {
		if drop.GetId() == 2005 {
			t.Errorf("logger 2005 arrived unopened: %v", got)
		}
	}
	if !slices.ContainsFunc(got, func(d *protobuf.DROPINFO) bool { return d.GetId() == 102 }) {
		t.Errorf("the Data Logger (without open_directly) was lost: %v", got)
	}
	if !slices.ContainsFunc(got, func(d *protobuf.DROPINFO) bool {
		return d.GetType() == dropTypeWorldItem && worldItems[d.GetId()].Usage == "usage_world_map"
	}) {
		t.Errorf("the logger gave no coordinates: %v", got)
	}
}

// a won Siren battle gives each cat of the fleet the zone corrosion's
// exp_commander_world (1 to 4, the CN wiki's per-map correction); before it
// gave nothing.
func TestEngine_Siren_ExpOfCats(t *testing.T) {
	var template uint32
	for id := range meowfficerTemplates {
		template = id
		break
	}
	now := time.Now()
	game := newGame(t)
	c := newTestCommander(t, game.DB, now)
	_, _, err := game.commit(context.Background(), c.ID, func(tx *Tx) error {
		cat, err := tx.CreateMeowfficer(tx.ctx, db.CreateMeowfficerParams{CommanderID: c.ID, TemplateID: template})
		if err != nil {
			return err
		}
		fleet := &worldFleet{ID: 1, Commanders: []worldPos{{Pos: 1, ID: cat.ID}}}
		exps, err := tx.worldBattleCatExp([]*worldFleet{fleet}, 210000, 5)
		if err != nil {
			return err
		}
		if len(exps) != 1 || exps[0].GetCommanderId() != cat.ID || exps[0].GetExp() < 3 {
			t.Errorf("cat EXP at corrosion 5: %v (3 at least)", exps)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// the server refuses what the client does not send: Regroup and Rest less
// than 8 h after the previous one, Recon with the map already scouted, the
// submarine order with support on and ammunition, and the dock of a port of
// another faction.
func TestEngine_Siren_ValidationsOfTheClient(t *testing.T) {
	now := time.Now()
	state := &worldState{Count: worldCountInfo{Progress: 200}}
	op := &worldOp{now: now, state: state, m: &worldMap{RandomID: 22}}
	if !op.maintenanceReady() {
		t.Error("Regroup and Rest without a previous one")
	}
	state.setCD(worldReqMaintenance, now.Add(-time.Hour))
	if op.maintenanceReady() {
		t.Error("Regroup and Rest an hour after the previous one")
	}
	state.setCD(worldReqMaintenance, now.Add(-9*time.Hour))
	if !op.maintenanceReady() {
		t.Error("Regroup and Rest nine hours after the previous one")
	}
	sub := &worldFleet{ID: 5, Submarine: true, Bullet: 2}
	state.Submarine = true
	if !op.submarineSupplied(sub) {
		t.Error("submarines supporting with ammunition")
	}
	state.Camp = 1
	state.MapID = 1
	state.Maps = []worldMapID{{RandomID: 1, TemplateID: worldRandomMaps[1].Templates[0][0]}}
	if !state.ownCampPort() {
		t.Error("NY City belongs to faction 1")
	}
	state.Camp = 2
	if state.ownCampPort() {
		t.Error("NY City does not belong to faction 2")
	}
}

// the battle loot keeps what award_display_world shows for the corrosion
// (the promoted ones that show no T4 piece or loggers do not give them;
// some, like 294115, show a logger and can give it). All the promoted ones,
// in order.
func TestEngine_Siren_LootAsShowsClient(t *testing.T) {
	ids := slices.Sorted(maps.Keys(worldExpeditions))
	promoted := 0
	for _, id := range ids {
		if worldEnemyKind(id, 5) != worldEnemyPromoted {
			continue
		}
		promoted++
		shown := map[[2]uint32]bool{}
		for _, raw := range worldExpeditions[id].AwardDisplayWorld {
			var entry []json.RawMessage
			var items [][]uint32
			if json.Unmarshal(raw, &entry) != nil || len(entry) < 2 || rawUint(entry[0]) != 5 || json.Unmarshal(entry[1], &items) != nil {
				continue
			}
			for _, item := range items {
				if len(item) >= 2 {
					shown[[2]uint32{item[0], item[1]}] = true
				}
				if len(item) >= 2 && item[0] == dropTypeVItem && item[1] == vitemMetaCoords { // the Dossier's come along, unannounced
					shown[[2]uint32{dropTypeVItem, vitemWorldBossPastPt}] = true
				}
			}
		}
		if len(shown) == 0 {
			continue
		}
		for seed := range uint64(10) {
			for _, drop := range worldDisplayedLoot(worldBattleLoot(worldRand(seed), id, 5), id, 5) {
				if !shown[[2]uint32{drop.GetType(), drop.GetId()}] {
					t.Fatalf("promoted %d gave %d/%d, which the client does not show", id, drop.GetType(), drop.GetId())
				}
			}
		}
	}
	if promoted == 0 {
		t.Fatal("no promoted pawn in the tables")
	}
}

// a port of one's own faction whose shop was renewed since the last visit
// (or that was never opened) goes in port_list and in new_flag_port_list;
// one with the current offer does not.
func TestEngine_Siren_MarksOfPort(t *testing.T) {
	future := uint32(serverNow().Add(time.Hour).Unix())
	state := &worldState{Camp: 1, MapID: 1, Ports: []*worldPortState{{PortID: 1, NextRefresh: future}}}
	marks, fresh := state.portMarkLists()
	if slices.Contains(fresh, 1) || slices.Contains(marks, 1) {
		t.Errorf("NY City with the current offer marked: %v %v", marks, fresh)
	}
	if len(worldPortPools) > 1 && !slices.ContainsFunc(fresh, func(id uint32) bool { return id != 1 && worldPorts[id].PortCamp == 1 }) {
		t.Errorf("the never-opened ports without a new mark: %v", fresh)
	}
	state.Ports[0].NextRefresh = 1
	if marks, fresh := state.portMarkLists(); !slices.Contains(fresh, 1) || !slices.Contains(marks, 1) {
		t.Errorf("renewed NY City without marks: %v %v", marks, fresh)
	}
}

// META missions 305 ("Log the coordinates of 1 META ship") and 308
// ("Complete 1 port mission in Operation Siren") count with their events:
// summoning a boss and delivering a Siren daily (before nobody emitted them
// and they stayed at 0).
func TestEngine_Siren_MissionsMetaWithSender(t *testing.T) {
	views := map[uint32]bool{}
	for _, config := range metaTaskConfigs() {
		for _, sub := range []uint32{metaSubLogCoordinate, metaSubPortMission} {
			if config.SubType == sub {
				views[sub] = true
				if n := metaTaskFinishes(config, TaskEvent{SubType: sub, Count: 1}, db.Ship{}); n == 0 {
					t.Errorf("the META mission of sub_type %d does not count its event", sub)
				}
			}
		}
	}
	if !views[metaSubLogCoordinate] || !views[metaSubPortMission] {
		t.Errorf("missions 305/308 missing in task_meta_data_template: %v", views)
	}
	daily := 0
	for _, entry := range worldTaskSettings.dailyPool {
		if worldTasks[entry.task].ServerType == worldTaskServerDaily {
			daily++
		}
	}
	if daily != len(worldTaskSettings.dailyPool) || daily == 0 {
		t.Errorf("the pool's dailies must be server_type 3: %d of %d", daily, len(worldTaskSettings.dailyPool))
	}
}

// a META built while one of its group is already owned does not stay in the
// dock: it gives its crystals; and with the owned one at its last
// activation, the 10 Crystal Fragments (common_item), like
// Player.metaShip2Res.
func TestEngine_Siren_RepeatedMetaInConstruction(t *testing.T) {
	var first, last uint32
	for _, id := range slices.Sorted(maps.Keys(metaBreakouts)) {
		group := id / 10
		if _, ok := metaTransforms[group]; !ok || len(metaTransforms[group].CommonItem) == 0 {
			continue
		}
		if first == 0 && metaBreakouts[id].BreakoutID != 0 {
			first = id
		}
		if first != 0 && id/10 == first/10 && metaBreakouts[id].BreakoutID == 0 {
			last = id
			break
		}
	}
	if first == 0 || last == 0 {
		t.Fatal("no META with an activation chain in the tables")
	}
	now := time.Now()
	game := newGame(t)
	c := newTestCommander(t, game.DB, now)
	_, _, err := game.commit(context.Background(), c.ID, func(tx *Tx) error {
		if _, err := tx.collectBuiltShip(first); err != nil {
			return err
		}
		if _, err := tx.collectBuiltShip(first); err != nil {
			return err
		}
		ships, err := tx.ListShipsByCommander(tx.ctx, c.ID)
		if err != nil {
			return err
		}
		n := 0
		for _, ship := range ships {
			if ship.TemplateID/10 == first/10 {
				n++
			}
		}
		if n != 1 {
			t.Errorf("%d copies of the META in the dock after building two (1)", n)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// with the owned one at its last template: the common_item
	c2 := newTestCommander(t, game.DB, now)
	_, _, err = game.commit(context.Background(), c2.ID, func(tx *Tx) error {
		if _, err := tx.AddShip(last); err != nil {
			return err
		}
		drop, dup, err := tx.metaDuplicateDrop(last)
		if err != nil {
			return err
		}
		common := metaTransforms[last/10].CommonItem[0]
		if !dup || drop.GetId() != common[1] || drop.GetNumber() != common[2] {
			t.Errorf("copy with the maximum activation: %v, expected %v", drop, common)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// the battles won with a research ship add to its type 3 projection counter
// (ship_count_list); those of other ships do not.
func TestEngine_Siren_VictoriesOfProjection(t *testing.T) {
	var research uint32
	for _, id := range slices.Sorted(maps.Keys(ownableShips)) {
		if ownableShips[id].blueprint {
			research = id
			break
		}
	}
	now := time.Now()
	game := newGame(t)
	c := newTestCommander(t, game.DB, now)
	var ids []uint32
	_, _, err := game.commit(context.Background(), c.ID, func(tx *Tx) error {
		for _, tid := range []uint32{research, 101171} {
			info, err := tx.AddShip(tid)
			if err != nil {
				return err
			}
			ids = append(ids, info.GetId())
		}
		tx.event(TaskEvent{SubType: metaSubWinWithShip, Count: 1, Fleet: ids}, TaskEvent{SubType: metaSubSirenWin, Count: 1, Fleet: ids})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	wins, err := phantomWins(context.Background(), game.DB.Queries, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if wins[ids[0]] != 1 || wins[ids[1]] != 0 {
		t.Errorf("wins: research %d (1: one per battle with events of both types), other %d (0)", wins[ids[0]], wins[ids[1]])
	}
}

// each stronghold template fits a layout family from the tables
// (6102-6107); the generated stronghold has the final node and the 4 Siren
// nodes on its family's cells (variants 1 to 4) and its contents (what is
// not a node) placed.
func TestEngine_Siren_StrongholdsOfTables(t *testing.T) {
	templates, fit := 0, 0
	var zone, tid uint32
	for _, id := range slices.Sorted(maps.Keys(worldZones)) {
		if worldZones[id] != worldZoneStronghold {
			continue
		}
		for _, entry := range worldRandomMaps[id].Templates {
			templates++
			if family, _ := strongholdLayout(entry[0], worldTemplates[entry[0]]); family != 0 {
				fit++
				if zone == 0 {
					zone, tid = id, entry[0]
				}
			}
		}
	}
	if templates == 0 || fit != templates {
		t.Fatalf("%d of %d stronghold templates fit a family from the tables", fit, templates)
	}
	family, sites := strongholdLayout(tid, worldTemplates[tid])
	m := generateWorldMap(zone, tid, 5)
	if m.Stronghold == nil || m.Stronghold.Final != sites[0] || len(m.Stronghold.Nodes) != 4 {
		t.Fatalf("stronghold %d: %+v, expected the final one at %v", tid, m.Stronghold, sites[0])
	}
	for i, node := range m.Stronghold.Nodes {
		if node.Root != sites[i+1] || node.Structure != strongholdNodes[i] {
			t.Errorf("node %d: %v/%d, expected %v/%d", i+1, node.Root, node.Structure, sites[i+1], strongholdNodes[i])
		}
	}
	contents := 0
	for _, id := range eventsOf(m) {
		if id/10000 == 603 || id/10000 == 604 {
			contents++
		}
	}
	if contents == 0 {
		t.Errorf("stronghold %d (family %d) without its contents: %v", tid, family, eventsOf(m))
	}
}

// TestEngine_Siren_EveryStrongholdCanBeTaken: on every layout, taking the nodes
// the fleets get to opens the way to the next ones, until the final one falls.
// One of the layouts has Blockade Devices of its own, which shut its passages
// until the Siren control is under 80 % or 60 %; another, currents around its
// centre that its weather devices take away.
func TestEngine_Siren_EveryStrongholdCanBeTaken(t *testing.T) {
	layouts, shut := map[uint32]bool{}, 0
	for _, zone := range slices.Sorted(maps.Keys(worldZones)) {
		if worldZones[zone] != worldZoneStronghold {
			continue
		}
		for _, entry := range worldRandomMaps[zone].Templates {
			template := worldTemplates[entry[0]]
			family, _ := strongholdLayout(entry[0], template)
			if layouts[family] {
				continue
			}
			layouts[family] = true
			m := generateWorldMap(zone, entry[0], 5)
			op := &worldOp{state: &worldState{}, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(4)}
			start := storyLanding(m, nil, 4)
			for _, a := range m.Attachments {
				if worldEvents[a.ID].Name == "Siren Blockade Device" {
					shut++
				}
			}
			// what the fleets get to, fighting what is in the way
			reached := func() map[[2]uint32]bool {
				seen, queue := map[[2]uint32]bool{}, slices.Clone(start)
				for len(queue) > 0 {
					cell := queue[0]
					queue = queue[1:]
					if seen[cell] || !template.isWalkable(cell[0], cell[1]) || slices.ContainsFunc(m.cellAttachments(cell[0], cell[1]), func(a *worldAttachment) bool {
						return a.Type == worldAttachEvent && (worldWall(a.ID) || worldEvents[a.ID].Name == "Siren Blockade Device")
					}) {
						continue
					}
					seen[cell] = true
					for _, step := range worldSteps {
						if next, ok := worldNeighbour(cell, step); ok {
							queue = append(queue, next)
						}
					}
				}
				return seen
			}
			for m.infection() > 0 {
				seen, taken := reached(), false
				for _, a := range slices.Clone(m.Attachments) {
					cell := [2]uint32{a.Row, a.Column}
					if a.Type != worldAttachEvent || !seen[cell] || !slices.Contains(m.Attachments, a) {
						continue
					}
					if worldEvents[a.ID].InfectionValue > 0 {
						m.removeAttachment(a)
						taken = true
					} else if a.ID/1000 == family { // one of the layout's devices: the fleet uses it whole
						for slices.Contains(m.Attachments, a) && m.cellEvent(cell) == a && worldEffects[a.Effects[0]].EffectiveNum <= 1 {
							if err := op.event(cell, 0); err != nil {
								t.Fatal(err)
							}
							taken = true
						}
					}
				}
				if !taken {
					t.Errorf("layout %d (map %d): nothing else can be taken, with the Siren control at %d of %d", family, zone, m.infection(), template.IsSairen)
					break
				}
				op.strongholdStep()
			}
		}
	}
	if len(layouts) < 2 || shut == 0 {
		t.Fatalf("%d layouts, %d devices", len(layouts), shut)
	}
}

// the achievements "Retrieve sources from enhanced fleets" and "Repel
// Promoted 'Pawn' fleet ambushes" have a class (before neither advanced);
// the ambush counts with its last effect (the reward after the battle), the
// alarm with the first; and only Explorable and Safe zones count.
func TestEngine_Siren_AchievementsWithClass(t *testing.T) {
	withoutClass := 0
	for id, config := range worldTargets {
		for _, condition := range config.Condition {
			if worldTriggers[condition[0]].kind == worldTriggerNone {
				withoutClass++
				t.Logf("achievement %d without a class", id)
			}
		}
	}
	for _, id := range []uint32{worldSourcesTarget, worldAmbushTarget} {
		for _, condition := range worldTargets[id].Condition {
			if worldTriggers[condition[0]].kind != worldTriggerEvent {
				t.Errorf("achievement %d has no event class", id)
			}
		}
	}
	if got := worldCountedEffect(6102, worldEvents[6102].Effect); got != worldEvents[6102].Effect[len(worldEvents[6102].Effect)-1] {
		t.Errorf("the ambush counts with %d, expected its last effect", got)
	}
	if got := worldCountedEffect(6103, worldEvents[6103].Effect); got != worldEvents[6103].Effect[0] {
		t.Errorf("the alarm counts with %d, expected its first effect", got)
	}
	if worldAchievementZone(20020) || worldAchievementZone(202) || !worldAchievementZone(22) || !worldAchievementZone(1022) {
		t.Error("the zones that count are the Explorable and Safe ones")
	}
	if withoutClass > 0 {
		t.Logf("%d conditions without a class (the ones that are not exploration)", withoutClass)
	}
}

// TestEngine_Siren_AmbushesAndSourcesCount: an ambush beaten and an alarm
// raised where an achievement asks for them move it, and nowhere else. They come
// up at random after a Promoted "Pawn", so a play may go for months without one.
func TestEngine_Siren_AmbushesAndSourcesCount(t *testing.T) {
	for _, c := range []struct{ event, zone, target uint32 }{
		{6102, 43, 4305}, // an Ambush Node in zone 43
		{5601, 131, 13105},
		{6103, 81, 8105}, // a Siren Alarm in zone 81
		{6103, 132, 13205},
	} {
		m := generateWorldMap(c.zone, worldRandomMaps[c.zone].Templates[0][0], 1)
		state := &worldState{MapID: c.zone, EnterMapID: c.zone, Fleets: []*worldFleet{{ID: 1}}}
		op := &worldOp{m: m, state: state, fleet: state.Fleets[0], rng: rand.New(rand.NewPCG(1, 1)), reply: &protobuf.SC_33104{}}
		cell := m.nearestFree([2]uint32{5, 5}, 1)[0]
		m.addAttachment(newWorldEvent(c.event, cell[0], cell[1]))
		op.fleet.Row, op.fleet.Column = cell[0], cell[1]
		for range 40 {
			ev := m.cellEvent(cell)
			if ev == nil {
				break
			}
			if err := op.event(cell, 0); err != nil {
				t.Fatalf("event %d: %v", c.event, err)
			}
			// the fight it picks, won
			m.Attachments = slices.DeleteFunc(m.Attachments, func(a *worldAttachment) bool {
				return a.Type != worldAttachEvent && a.Row == cell[0] && a.Column == cell[1]
			})
		}
		(&Tx{}).worldTargetsUpdated(state, &op.happened)
		target := state.target(c.target)
		if target == nil || len(target.Process) == 0 || target.Process[0].Count != 1 {
			t.Errorf("event %d in zone %d: achievement %d is at %+v, expected 1", c.event, c.zone, c.target, target)
		}
	}
}

// cellWith5x5 is a cell of the template with its walkable 5×5 (without
// one, the test is skipped).
func cellWith5x5(t *testing.T, template *worldTemplate) [2]uint32 {
	t.Helper()
	for _, cell := range template.Grids {
		ok := true
		for dr := int32(-2); dr <= 2 && ok; dr++ {
			for dc := int32(-2); dc <= 2 && ok; dc++ {
				r, c := int32(cell.Row)+dr, int32(cell.Column)+dc
				ok = r >= 0 && c >= 0 && template.isWalkable(uint32(r), uint32(c))
			}
		}
		if ok {
			return [2]uint32{cell.Row, cell.Column}
		}
	}
	t.Skip("the template has no walkable 5×5")
	return [2]uint32{}
}

// effect 28 places traps around the event (the 5×5 of fire of the Obscured
// container, 10023007), stepping on them leaves their anomaly on the fleet
// (one more stack, its rounds and moves), fire burns 5 % of current HP per
// stack per step (JP wiki: 状態異常), rounds and moves wear it off, a
// Maelstrom can lose the turn (moving to one's own cell), a single-use trap
// disappears and 46 removes them from the rectangle.
func TestEngine_Siren_Traps(t *testing.T) {
	official(t)

	tid := worldRandomMaps[22].Templates[0][0]
	template := worldTemplates[tid]
	center := cellWith5x5(t, template)
	m := &worldMap{RandomID: 22, TemplateID: tid}
	ev := newWorldEvent(1, center[0], center[1])
	m.addAttachment(ev)
	theFleet := &worldFleet{ID: 7, Row: center[0], Column: center[1], Ships: []worldShip{{ID: 1, HPRant: 10000}, {ID: 2, HPRant: 1}}}
	op := &worldOp{state: &worldState{Fleets: []*worldFleet{theFleet}}, m: m, fleet: theFleet, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
	if err := op.runEffect(ev, 10023007, 0); err != nil { // 28: the 5×5 of trap 1005 (fire, buff 315)
		t.Fatal(err)
	}
	traps := 0
	for _, a := range m.Attachments {
		if a.Type == worldAttachTrap && a.ID == 1005 {
			traps++
		}
	}
	if traps < 24 {
		t.Fatalf("28 placed %d fire traps (the 5×5 minus the middle cell, or whole)", traps)
	}
	// two steps inside the fire: stack 1 and 5 %, stack 2 and 10 % of what is left
	destination := [2]uint32{center[0], center[1] + 2}
	if err := op.move(destination[0], destination[1]); err != nil {
		t.Fatal(err)
	}
	fire := slices.IndexFunc(theFleet.Buffs, func(b worldBuff) bool { return b.ID == 315 })
	if fire < 0 || theFleet.Buffs[fire].Stack != 2 || theFleet.Buffs[fire].Round != 2 {
		t.Fatalf("buffs after two steps in the fire: %+v", theFleet.Buffs)
	}
	if got := theFleet.Ships[0].HPRant; got != 8550 {
		t.Errorf("HP after two steps: %d (10000 → 9500 → 8550)", got)
	}
	if theFleet.Ships[1].HPRant != 1 {
		t.Errorf("a ship at 1 does not go down: %d", theFleet.Ships[1].HPRant)
	}
	if !slices.Contains(op.groups, 7) || !slices.Contains(op.ships, 1) {
		t.Errorf("fleets notified %v, ships notified %v", op.groups, op.ships)
	}
	// rounds wear it off: 2 rounds
	for range 2 {
		if err := op.round(); err != nil {
			t.Fatal(err)
		}
	}
	if fleetTrapFloors(theFleet, worldTrapFire) != 0 {
		t.Errorf("the fire is still there after its 2 rounds: %+v", theFleet.Buffs)
	}
	// the clean Obscured's 46 removes traps 1005-1007 from the map
	if err := op.runEffect(ev, 10000352, 0); err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(m.Attachments, func(a *worldAttachment) bool {
		return a.Type == worldAttachTrap && a.Row <= 20 && a.Column <= 20
	}) {
		t.Error("traps are left in 46's rectangle")
	}
	m.Attachments = slices.DeleteFunc(m.Attachments, func(a *worldAttachment) bool { return a.Type == worldAttachTrap })
	// Maelstrom (1007 on the event's cell): stepping on it and losing the turn
	if err := op.runEffect(ev, 10023010, 0); err != nil { // 28 [[[0], [0], 1007]]
		t.Fatal(err)
	}
	if err := op.move(center[0], center[1]); err != nil {
		t.Fatal(err)
	}
	if fleetTrapFloors(theFleet, worldTrapVortex) != 1 {
		t.Fatalf("no Maelstrom after stepping on it: %+v", theFleet.Buffs)
	}
	theRound := op.state.Round
	if err := op.move(center[0], center[1]); err != nil {
		t.Fatalf("move failed by the Maelstrom refused: %v", err)
	}
	if op.state.Round != theRound+1 || fleetTrapFloors(theFleet, worldTrapVortex) != 0 {
		t.Errorf("turn lost: round %d (before %d), buffs %+v", op.state.Round, theRound, theFleet.Buffs)
	}
	if err := op.move(center[0], center[1]); err == nil {
		t.Error("moving to one's own cell without a Maelstrom was accepted")
	}
	// single-use EMP (1014, obstacle 1): leaves its buff and disappears
	if err := op.runEffect(ev, 224500, 0); err != nil { // 28 [[[0], [0], 1014]]
		t.Fatal(err)
	}
	if trapAllows(1014, worldObstacleLeave) || !trapAllows(1014, worldObstacleArrive) {
		t.Error("obstacle 1: you can arrive, not leave")
	}
	theFleet.Row, theFleet.Column = center[0], center[1]+1
	if err := op.move(center[0], center[1]); err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(theFleet.Buffs, func(b worldBuff) bool { return b.ID == 324 }) {
		t.Errorf("without EMP 324: %+v", theFleet.Buffs)
	}
	if m.attachment(center[0], center[1], worldAttachTrap, 1014) != nil {
		t.Error("the single-use trap is still there")
	}
}

// in an Obscured with Rally Points a wave from the tables (1000011-1000013,
// one of each) arrives every 5 turns, and another on destroying a Rally
// Point, which restarts the count (JP wiki 秘密海域).
func TestEngine_Siren_ReinforcementsOfObscured(t *testing.T) {
	official(t)

	tid := worldRandomMaps[20003].Templates[0][0]
	m := &worldMap{RandomID: 20003, TemplateID: tid}
	placeObscuredZone(m, worldTemplates[tid], worldRand(3))
	if obscuredRallies(m) < 2 {
		t.Fatalf("R3 with %d Rally Points", obscuredRallies(m))
	}
	op := &worldOp{state: &worldState{}, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
	reinforcements := func() int {
		n := 0
		for _, a := range m.Attachments {
			if a.Type == worldAttachEvent && a.ID >= 1000011 && a.ID <= 1000013 {
				n++
			}
		}
		return n
	}
	op.reinforceRallyDown() // the first Rally Point count
	for i := 1; i <= 4; i++ {
		if err := op.round(); err != nil {
			t.Fatal(err)
		}
	}
	if reinforcements() != 0 {
		t.Fatalf("reinforcements before the fifth turn: %d", reinforcements())
	}
	if err := op.round(); err != nil {
		t.Fatal(err)
	}
	if reinforcements() != 3 || m.ReinforceRounds != 0 {
		t.Fatalf("after 5 turns: %d reinforcements (3), count %d", reinforcements(), m.ReinforceRounds)
	}
	op.round()
	op.round()
	// a Rally Point destroyed: a wave and the count goes back to 0
	i := slices.IndexFunc(m.Attachments, func(a *worldAttachment) bool { return worldEvents[a.ID].Name == worldRallyName })
	m.removeAttachment(m.Attachments[i])
	op.reinforceRallyDown()
	if reinforcements() < 4 || m.ReinforceRounds != 0 {
		t.Errorf("after destroying a Rally Point: %d reinforcements, count %d", reinforcements(), m.ReinforceRounds)
	}
}

// each Obscured has 1, 4 or 9 areas depending on its template (9×9, 15×15,
// 21×21; JP wiki) with the wikis' Rally Points (1, 1, 2, 2, 3, 3 by
// corrosion) and a gadget in each free area; the controller of its size
// arms 100000 and 100003.
func TestEngine_Siren_ObscuredByAreas(t *testing.T) {
	expected := map[uint32]int{20001: 1, 20002: 1, 20003: 2, 20004: 2, 20005: 3, 20006: 3}
	for id, rallies := range expected {
		for _, tids := range worldRandomMaps[id].Templates[:min(3, len(worldRandomMaps[id].Templates))] {
			tid := tids[0]
			template := worldTemplates[tid]
			m := &worldMap{RandomID: id, TemplateID: tid}
			placeObscuredZone(m, template, worldRand(uint64(tid)))
			if got := int(obscuredRallies(m)); got != rallies {
				t.Errorf("%d/%d: %d Rally Points, the wiki says %d", id, tid, got, rallies)
			}
			areas := len(obscuredAreas(template))
			contents := 0
			for _, a := range m.Attachments {
				if a.Type == worldAttachEvent && isContentsOfArea(a.ID) {
					contents++
				}
			}
			if contents != areas-rallies {
				t.Errorf("%d/%d: %d areas with contents in %d areas with %d Rally Points", id, tid, contents, areas, rallies)
			}
			if !m.armed(100000) || !m.armed(100003) {
				t.Errorf("%d/%d: armed triggers %v", id, tid, m.Armed)
			}
		}
	}
}

// the wind Rally Point asks for its device (25 [100012] → 1000202, which
// appears in another area); the first Rally Point destroyed places 1000030
// (arms 100004) and the second 1000031, which brings a Mk. II DEFMOD fleet
// (the JP wiki's elite).
func TestEngine_Siren_TriggersOfObscured(t *testing.T) {
	official(t)
	tid := worldRandomMaps[20005].Templates[0][0]
	m := &worldMap{RandomID: 20005, TemplateID: tid}
	placeObscuredZone(m, worldTemplates[tid], worldRand(5))
	op := &worldOp{state: &worldState{}, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
	var rally *worldAttachment
	for _, a := range m.Attachments {
		if a.Type == worldAttachEvent && worldEvents[a.ID].Name == worldRallyName {
			rally = a
			break
		}
	}
	if rally == nil {
		t.Fatal("no Rally Point")
	}
	wind := newWorldEvent(1000200, rally.Row, rally.Column)
	if err := op.runEffect(wind, 10002013, 0); err != nil { // 25 [100012]
		t.Fatal(err)
	}
	if !m.hasEvent(1000202) || m.armed(100012) {
		t.Errorf("after 25 [100012]: device %v, armed %v", m.hasEvent(1000202), m.Armed)
	}
	if err := op.runEffect(rally, 10000320, 0); err != nil { // 21 [100003, 100004, 100005]
		t.Fatal(err)
	}
	if !m.armed(100004) || m.armed(100003) {
		t.Fatalf("after the first Rally Point: armed %v", m.Armed)
	}
	if err := op.runEffect(rally, 10000320, 0); err != nil {
		t.Fatal(err)
	}
	elite := slices.ContainsFunc(m.Attachments, func(a *worldAttachment) bool { return a.ID >= 1000021 && a.ID <= 1000025 })
	if !elite || m.armed(100004) {
		t.Errorf("after the second Rally Point: elite %v, armed %v", elite, m.Armed)
	}
	// the promoted wave: one of every three
	for range 3 {
		op.reinforce()
	}
	if !slices.ContainsFunc(m.Attachments, func(a *worldAttachment) bool { return a.ID >= 1000015 && a.ID <= 1000017 }) {
		t.Error("no promoted wave after 3 waves")
	}
}

// ice also carries the fleet when it enters it with a single-cell move (the
// direction is the one it brings from its cell). Ice lets you arrive and
// leave but not pass (WorldMapCell.TerrainObstacleConfig), so on an ice
// field almost every move is a single step: without this the fleet stopped
// on every cell and the puzzle did not work as one.
func TestEngine_Siren_IceOfAStep(t *testing.T) {
	tid := worldRandomMaps[22].Templates[0][0]
	template := worldTemplates[tid]
	var a [2]uint32
	found := false
	for _, cell := range template.Grids {
		free := true
		for n := uint32(0); n < 4; n++ {
			free = free && cell.Column+n < 30 && template.isWalkable(cell.Row, cell.Column+n)
		}
		if free {
			a, found = [2]uint32{cell.Row, cell.Column}, true
			break
		}
	}
	if !found {
		t.Skip("no four cells in a row")
	}
	b, c, d := [2]uint32{a[0], a[1] + 1}, [2]uint32{a[0], a[1] + 2}, [2]uint32{a[0], a[1] + 3}
	m := &worldMap{RandomID: 22, TemplateID: tid, Lands: []worldLand{
		{Row: b[0], Column: b[1], Type: worldTerrainIce},
		{Row: c[0], Column: c[1], Type: worldTerrainIce},
	}}
	// one step from a to b: slides over b and c and stops at d, the first without ice
	got := m.slide(a, [][2]uint32{b}, nil, nil)
	if len(got) != 3 || got[1] != c || got[2] != d {
		t.Errorf("one step on ice from %v: path %v, it had to go on through %v to %v", a, got, c, d)
	}
	// with something that cannot be passed at c, it stops at b
	m.addAttachment(&worldAttachment{Row: c[0], Column: c[1], Type: worldAttachEnemy, ID: 1, Data: 1})
	got = m.slide(a, [][2]uint32{b}, nil, nil)
	if len(got) != 2 || got[1] != c {
		t.Errorf("ice with an enemy at %v: path %v, it had to stop on it", c, got)
	}
	// the multi-step path stays the same: the direction is the last step's
	m.Attachments = nil
	got = m.slide([2]uint32{a[0], a[1]}, [][2]uint32{a, b}, nil, nil)
	if len(got) != 4 || got[3] != d {
		t.Errorf("two steps to the ice: path %v, it had to end at %v", got, d)
	}
}

// a current that carries to a cell with an enemy leaves the fleet on it even
// if that cell also has a current (a play report: the enemy was unreachable
// because the slide passed over it).
func TestEngine_Siren_CurrentStopsInEnemy(t *testing.T) {
	tid := worldRandomMaps[22].Templates[0][0]
	template := worldTemplates[tid]
	var a [2]uint32
	found := false
	for _, cell := range template.Grids {
		if cell.Column+2 < 30 && template.isWalkable(cell.Row, cell.Column) && template.isWalkable(cell.Row, cell.Column+1) && template.isWalkable(cell.Row, cell.Column+2) {
			a, found = [2]uint32{cell.Row, cell.Column}, true
			break
		}
	}
	if !found {
		t.Skip("no three cells in a row")
	}
	b, c := [2]uint32{a[0], a[1] + 1}, [2]uint32{a[0], a[1] + 2}
	m := &worldMap{RandomID: 22, TemplateID: tid, Lands: []worldLand{
		{Row: a[0], Column: a[1], Type: worldTerrainStream, DirColumn: 1, Distance: 1},
		{Row: b[0], Column: b[1], Type: worldTerrainStream, DirColumn: 1, Distance: 1},
	}}
	m.addAttachment(&worldAttachment{Row: b[0], Column: b[1], Type: worldAttachEnemy, ID: 1, Data: 1})
	got := m.slide(a, [][2]uint32{a}, nil, nil)
	if len(got) != 2 || got[1] != b {
		t.Errorf("slide %v: it had to stop at enemy %v (not go on to %v)", got, b, c)
	}
	// without an enemy, the current goes on
	m.Attachments = nil
	if got := m.slide(a, [][2]uint32{a}, nil, nil); len(got) < 3 {
		t.Errorf("without an enemy the current did not go on: %v", got)
	}
}

// isContentsOfArea: a device, an area or edge gadget, or the
// beacon.
func isContentsOfArea(id uint32) bool {
	for _, d := range obscuredDevices {
		if d == id {
			return true
		}
	}
	return (slices.Contains(obscuredDraw, id) && !slices.Contains(obscuredWeatherRallies, id)) || slices.Contains(obscuredEdge, id) || id == obscuredGuideBeacon
}

// the tables' arming (controllers 1000001-1000003 and area events
// 10000401-403) in 300 zones of each size: the medium one has 2 Rally
// Points, 1 edge gadget and a device (if a Rally Point with weather came
// out) or an area gadget; the large one 3 Rally Points, as many devices as
// Rally Points with weather, 3 - those area gadgets, 2 edge ones and the
// beacon; none has 1002100; the missing Rally Points are the simple ones
// (1000090).
func TestEngine_Siren_ObscuredDrawOfTables(t *testing.T) {
	for _, id := range []uint32{20003, 20005} {
		tid := worldRandomMaps[id].Templates[0][0]
		template := worldTemplates[tid]
		large := len(obscuredAreas(template)) >= 9
		for seed := range uint64(300) {
			m := &worldMap{RandomID: id, TemplateID: tid}
			placeObscuredZone(m, template, worldRand(seed))
			var weather, plain, deviceCount, areaG, edgeCount, beaconCount int
			for _, a := range m.Attachments {
				if a.Type != worldAttachEvent {
					continue
				}
				switch {
				case a.ID == 1002100:
					t.Fatalf("%d seed %d: 1002100, which no draw brings", id, seed)
				case slices.Contains(obscuredWeatherRallies, a.ID):
					weather++
				case a.ID == obscuredPlainRally:
					plain++
				case slices.Contains(obscuredDraw, a.ID):
					areaG++
				case slices.Contains(obscuredEdge, a.ID):
					edgeCount++
				case a.ID == obscuredGuideBeacon:
					beaconCount++
				default:
					for _, d := range obscuredDevices {
						if d == a.ID {
							deviceCount++
						}
					}
				}
			}
			if deviceCount != weather {
				t.Fatalf("%d seed %d: %d devices for %d Rally Points with weather", id, seed, deviceCount, weather)
			}
			if large {
				if weather+plain != 3 || areaG != 3-weather || edgeCount != 2 || beaconCount != 1 {
					t.Fatalf("large, seed %d: weather %d simple %d area %d edge %d beacon %d", seed, weather, plain, areaG, edgeCount, beaconCount)
				}
			} else if weather+plain != 2 || weather+areaG != 1 || edgeCount != 1 || beaconCount != 0 {
				t.Fatalf("medium, seed %d: weather %d simple %d area %d edge %d beacon %d", seed, weather, plain, areaG, edgeCount, beaconCount)
			}
		}
	}
}

// the second Rally Point destroyed brings the DEFMOD elite only in a large
// zone, and there the 5-turn count goes on (JP wiki); in a medium one there
// is no elite.
func TestEngine_Siren_EliteOnlyLargeIn(t *testing.T) {
	official(t)
	for _, tc := range []struct {
		id    uint32
		elite bool
	}{{20003, false}, {20005, true}} {
		tid := worldRandomMaps[tc.id].Templates[0][0]
		m := &worldMap{RandomID: tc.id, TemplateID: tid}
		placeObscuredZone(m, worldTemplates[tid], worldRand(7))
		op := &worldOp{state: &worldState{}, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
		var rally *worldAttachment
		for _, a := range m.Attachments {
			if a.Type == worldAttachEvent && worldEvents[a.ID].Name == worldRallyName {
				rally = a
				break
			}
		}
		for range 2 {
			if err := op.runEffect(rally, 10000320, 0); err != nil { // 21 [100003, 100004, 100005]
				t.Fatal(err)
			}
		}
		elite := slices.ContainsFunc(m.Attachments, func(a *worldAttachment) bool { return a.ID >= 1000021 && a.ID <= 1000025 })
		if elite != tc.elite {
			t.Errorf("zone %d: elite %v (%v)", tc.id, elite, tc.elite)
		}
	}
	// the large one: with the second Rally Point down the count does not go back to 0
	tid := worldRandomMaps[20005].Templates[0][0]
	m := &worldMap{RandomID: 20005, TemplateID: tid}
	placeObscuredZone(m, worldTemplates[tid], worldRand(7))
	op := &worldOp{state: &worldState{}, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
	m.Rallies = obscuredRallies(m)
	remove := func() {
		i := slices.IndexFunc(m.Attachments, func(a *worldAttachment) bool { return worldEvents[a.ID].Name == worldRallyName })
		m.removeAttachment(m.Attachments[i])
	}
	remove()
	m.ReinforceRounds = 3
	op.reinforceRallyDown()
	if m.ReinforceRounds != 0 {
		t.Errorf("the first: count %d (0)", m.ReinforceRounds)
	}
	m.ReinforceRounds = 3
	remove()
	op.reinforceRallyDown()
	if m.ReinforceRounds != 3 {
		t.Errorf("the second in a large one: count %d (3, goes on)", m.ReinforceRounds)
	}
}

// with phase 100001 armed (the first Rally Point fell) the wave is the
// promoted one (1000014); before, the common one.
func TestEngine_Siren_WavePromoted(t *testing.T) {
	official(t)
	tid := worldRandomMaps[20005].Templates[0][0]
	m := &worldMap{RandomID: 20005, TemplateID: tid}
	placeObscuredZone(m, worldTemplates[tid], worldRand(3))
	op := &worldOp{state: &worldState{}, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
	countRows := func(from, until uint32) int {
		n := 0
		for _, a := range m.Attachments {
			if a.ID >= from && a.ID <= until {
				n++
			}
		}
		return n
	}
	op.reinforce()
	if countRows(1000015, 1000017) != 0 || countRows(1000011, 1000013) == 0 {
		t.Errorf("before phase 100001: promoted %d, common %d", countRows(1000015, 1000017), countRows(1000011, 1000013))
	}
	m.arm(worldPhasePromoted)
	common := countRows(1000011, 1000013)
	op.reinforce()
	if countRows(1000015, 1000017) == 0 || countRows(1000011, 1000013) != common {
		t.Errorf("with phase 100001: promoted %d, common %d → %d", countRows(1000015, 1000017), common, countRows(1000011, 1000013))
	}
}

// the drifting wreckage (5900 arms 1020) sinks on collecting the third
// (5903 removes the other two), not before.
func TestEngine_Siren_WreckageThreeOfFive(t *testing.T) {
	tid := worldRandomMaps[20003].Templates[0][0]
	m := &worldMap{RandomID: 20003, TemplateID: tid}
	op := &worldOp{state: &worldState{}, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
	m.arm(1020)
	var nodes []*worldAttachment
	for i := range 5 {
		id := uint32(5901)
		if i == 4 {
			id = 5902
		}
		a := newWorldEvent(id, uint32(1+i), 1)
		m.addAttachment(a)
		nodes = append(nodes, a)
	}
	collect := func(a *worldAttachment) {
		if err := op.runEffect(a, 5904, 0); err != nil { // 21 [1020]
			t.Fatal(err)
		}
		m.removeAttachment(a)
	}
	collect(nodes[0])
	collect(nodes[1])
	stay := func() int {
		n := 0
		for _, a := range m.Attachments {
			if a.ID == 5901 || a.ID == 5902 {
				n++
			}
		}
		return n
	}
	if stay() != 3 || !m.armed(1020) {
		t.Fatalf("after two: %d left (3), armed %v", stay(), m.armed(1020))
	}
	collect(nodes[2])
	if stay() != 0 || m.armed(1020) {
		t.Errorf("after the third: %d left (0), armed %v", stay(), m.armed(1020))
	}
}

// the second, fourth and fifth move with the device armed move it to 5702,
// 5703 and 5704 (events 5706-5708 of the tables); then it turns off.
func TestEngine_Siren_DeviceOfCommunications(t *testing.T) {
	official(t)
	tid := worldRandomMaps[20003].Templates[0][0]
	m := &worldMap{RandomID: 20003, TemplateID: tid}
	op := &worldOp{state: &worldState{}, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
	m.addAttachment(newWorldEvent(worldCommDevice, 3, 3))
	for _, t := range worldCommTriggers {
		m.arm(t)
	}
	theState := func() uint32 {
		for _, a := range m.Attachments {
			if a.ID >= 5701 && a.ID <= 5705 {
				return a.ID
			}
		}
		return 0
	}
	want := []uint32{5701, 5702, 5702, 5703, 5704}
	for i, w := range want {
		op.commMove()
		if got := theState(); got != w {
			t.Errorf("move %d: device %d (%d)", i+1, got, w)
		}
	}
	if slices.ContainsFunc(worldCommTriggers, m.armed) {
		t.Errorf("after the fifth still armed %v", m.Armed)
	}
}

// in each stronghold template the two allied nodes are there from the start
// at X020/X021, the fleets come in split between them, the single retake
// arrives at the 2nd or 3rd capture against one of them (Obstructor or
// Navigator) and, if it is not defeated, retakes the node in 1 to 5 turns.
func TestEngine_Siren_StrongholdNodesAllies(t *testing.T) {
	tested := 0
	for _, id := range slices.Sorted(maps.Keys(worldZones)) {
		if worldZones[id] != worldZoneStronghold {
			continue
		}
		for _, entry := range worldRandomMaps[id].Templates {
			tid := entry[0]
			family, _ := strongholdLayout(tid, worldTemplates[tid])
			if family == 0 {
				continue
			}
			m := generateWorldMap(id, tid, uint64(tid))
			sh := m.Stronghold
			if len(sh.Allied) != 2 || sh.RetakeAt < 2 || sh.RetakeAt > 3 {
				t.Fatalf("%d: allies %v, retake at capture %d", tid, sh.Allied, sh.RetakeAt)
			}
			for i, node := range sh.Allied {
				cell, _ := eventCell(family*1000 + 20 + uint32(i))
				if node.Root != cell || !m.hasEvent(node.Structure+structureFlagship-10) {
					t.Errorf("%d: allied node %d at %v (X02%d at %v), marker %v", tid, i, node.Root, i, cell, m.hasEvent(node.Structure+structureFlagship-10))
				}
			}
			cells := storyLanding(m, &[2]uint32{0, 0}, 4) // whatever cell of the edge the client picks
			if len(cells) != 4 || chebyshev(cells[0], sh.Allied[0].Root) > chebyshev(cells[0], sh.Allied[1].Root) || chebyshev(cells[1], sh.Allied[1].Root) > chebyshev(cells[1], sh.Allied[0].Root) {
				t.Errorf("%d: entry %v with allies at %v and %v", tid, cells, sh.Allied[0].Root, sh.Allied[1].Root)
			}
			tested++
		}
	}
	if tested == 0 {
		t.Fatal("no stronghold with a family")
	}
	// the retake, in one
	var zone, tid uint32
	for _, id := range slices.Sorted(maps.Keys(worldZones)) {
		if worldZones[id] == worldZoneStronghold {
			zone, tid = id, worldRandomMaps[id].Templates[0][0]
			break
		}
	}
	m := generateWorldMap(zone, tid, 9)
	sh := m.Stronghold
	op := &worldOp{state: &worldState{}, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(4)}
	retakes := func() int {
		n := 0
		for _, a := range m.Attachments {
			if a.Type == worldAttachEvent && (a.ID%1000 == 410 || a.ID%1000 == 411) && (a.ID/1000 == 6020 || a.ID/1000 == 6021) {
				n++
			}
		}
		return n
	}
	sh.RetakeAt = 2
	op.alliedRetakeDue(1)
	if retakes() != 0 || sh.Retake != nil {
		t.Fatal("retake with one capture")
	}
	op.alliedRetakeDue(2)
	if retakes() != 1 || sh.Retake == nil || !sh.Retake.Allied || sh.Retake.Turns < 1 || sh.Retake.Turns > 5 {
		t.Fatalf("at the 2nd capture: %d fleets, %+v", retakes(), sh.Retake)
	}
	node := sh.Allied[sh.Retake.Node]
	turns := sh.Retake.Turns
	for range turns - 1 {
		op.alliedRetakeRound()
	}
	if m.hasEvent(node.Structure + structureRetake) {
		t.Fatal("retaken before time")
	}
	op.alliedRetakeRound()
	if !m.hasEvent(node.Structure+structureRetake) || sh.Retake != nil {
		t.Errorf("after %d turns: retake %v, %+v", turns, m.hasEvent(node.Structure+structureRetake), sh.Retake)
	}
	op.alliedRetakeDue(3)
	if sh.Retake != nil || sh.Retakes != 1 {
		t.Errorf("a second retake: %+v (%d)", sh.Retake, sh.Retakes)
	}
}
