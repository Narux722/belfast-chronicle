package game

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Siren_TheStoryTakesTheFleetsToTheNextSector: the story tasks
// that open chapters 2, 3 and 4 have an event that teleports the fleets to
// their map; it is put where the fleets are, not on that map, which they
// can't reach. A world left without it gets it on entering.
func TestEngine_Siren_TheStoryTakesTheFleetsToTheNextSector(t *testing.T) {
	ways := map[uint32]uint32{2100: 20901, 2200: 21901, 2300: 22901}
	for id, config := range worldTasks {
		way, ok := worldTravelRoot(config)
		if want, expected := ways[id]; ok != expected || way.event != want {
			t.Errorf("task %d: travel event %d (%v), expected %d", id, way.event, ok, want)
		}
	}
	const zone, liverpool = 44, 2
	now := time.Now()
	game := newGame(t)
	c := newTestCommander(t, game.DB, now)
	worldOfTest(t, game, c.ID, zone,
		worldTask{ID: 2010, AcceptTime: 1, SubmitTime: 2, Progress: 8},
		worldTask{ID: 2100, AcceptTime: 3})
	// as it was left before: the event in Liverpool
	_, _, err := game.commit(context.Background(), c.ID, func(tx *Tx) error {
		state, err := tx.worldState(now)
		if err != nil {
			return err
		}
		m, err := tx.worldMap(state, liverpool)
		if err != nil {
			return err
		}
		m.addAttachment(newWorldEvent(20901, 0, 0))
		return tx.saveWorldMap(m)
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := game.handleWorldState(fakeClient(c.ID), &protobuf.CS_33000{}); err != nil {
		t.Fatal(err)
	}
	if got := eventsIn(t, game, c.ID, zone); !slices.Contains(got, 20901) {
		t.Errorf("the fleets' map has %v, not the way to Liverpool", got)
	}
	if got := eventsIn(t, game, c.ID, liverpool); slices.Contains(got, 20901) {
		t.Errorf("the way to Liverpool is still in Liverpool: %v", got)
	}
}

// TestEngine_Siren_TheTripStartsFromAnyZone: with the controller of the zone's
// hidden resources on the map or without it, the event brings the one that
// takes the fleets away.
func TestEngine_Siren_TheTripStartsFromAnyZone(t *testing.T) {
	for way, controller := range map[uint32][2]uint32{20901: {20910, 10440300}, 21901: {21910, 11120300}, 22901: {22910, 10920300}} {
		for _, hidden := range []bool{false, true} {
			m := &worldMap{RandomID: 44, TemplateID: worldRandomMaps[44].Templates[0][0]}
			if hidden {
				m.addAttachment(newWorldEvent(controller[1], 4, 4))
			}
			ev := newWorldEvent(way, 0, 1)
			m.addAttachment(ev)
			op := &worldOp{m: m, state: &worldState{MapID: 44, Fleets: []*worldFleet{{ID: 1, Row: 5}}}, rng: worldRand(1), reply: &protobuf.SC_33104{}}
			op.fleet = op.state.Fleets[0]
			for range worldEvents[way].Effect {
				if len(ev.Effects) == 0 {
					break
				}
				if err := op.event([2]uint32{ev.Row, ev.Column}, 0); err != nil {
					t.Fatal(err)
				}
			}
			if !m.hasEvent(controller[0]) {
				t.Errorf("%d, hidden resources %v: the fleets stay", way, hidden)
			}
		}
	}
}

// TestEngine_Siren_EveryMissionsEventsAreWhereTheFleetsCanGo: the map of each
// story mission's events is one that some zone offers, or where the mission
// itself takes the fleets.
func TestEngine_Siren_EveryMissionsEventsAreWhereTheFleetsCanGo(t *testing.T) {
	var zones map[uint32]struct {
		Chapter     uint32      `json:"chapter"`
		TaskChapter [][2]uint32 `json:"task_chapter"`
	}
	if err := gamedata.LoadAll(gamedata.Load("world_chapter_colormask", &zones)); err != nil {
		t.Fatal(err)
	}
	offered := map[uint32]bool{}
	for _, zone := range zones {
		offered[zone.Chapter] = true
		for _, task := range zone.TaskChapter {
			offered[task[1]] = true
		}
	}
	for id, config := range worldTasks {
		if config.Type != worldStoryTaskType || len(config.TaskEvent) == 0 || len(config.FollowingRandom) == 0 {
			continue
		}
		if _, travels := worldTravelRoot(config); travels {
			continue
		}
		if randomID := taskEventMap(config, config.FollowingRandom[0]); !offered[randomID] {
			t.Errorf("mission %d: its events are on map %d, which no zone offers", id, randomID)
		}
	}
	// a world left with Dakar's events on map 232 gets them on entering
	now := time.Now()
	game := newGame(t)
	c := newTestCommander(t, game.DB, now)
	const dakar = 8
	worldOfTest(t, game, c.ID, dakar, worldTask{ID: 2302, AcceptTime: 1})
	for range 2 { // and only once
		if err := game.handleWorldState(fakeClient(c.ID), &protobuf.CS_33000{}); err != nil {
			t.Fatal(err)
		}
	}
	got := eventsIn(t, game, c.ID, dakar)
	if n := len(slices.DeleteFunc(slices.Clone(got), func(id uint32) bool { return id != 23200 })); n != 1 {
		t.Errorf("Dakar has %v, with the mission's event %d times", got, n)
	}
}

// TestEngine_Siren_TheNextChapterGoesWithTheFleets: the event that hands out
// "Chapter 4-SP" is on the map the fleets are taken to at the end of 4-6, once.
func TestEngine_Siren_TheNextChapterGoesWithTheFleets(t *testing.T) {
	const dakar, next = 8, 23600
	for _, given := range []bool{false, true} {
		state := &worldState{MapID: dakar, Fleets: []*worldFleet{{ID: 1, Row: 3, Column: 3}}, Tasks: []worldTask{{ID: 2305, AcceptTime: 1, SubmitTime: 2}}}
		if given {
			state.Tasks = append(state.Tasks, worldTask{ID: 2310, AcceptTime: 3})
		}
		m := &worldMap{RandomID: dakar, TemplateID: worldRandomMaps[dakar].Templates[0][0]}
		op := &worldOp{m: m, state: state, rng: worldRand(1), reply: &protobuf.SC_33104{}}
		op.storyRootsHere()
		op.storyRootsHere()
		n := 0
		for _, a := range m.Attachments {
			if a.ID == next {
				n++
			}
		}
		if want := map[bool]int{false: 1, true: 0}[given]; n != want {
			t.Errorf("mission given %v: the event is there %d times, expected %d", given, n, want)
		}
	}
}
