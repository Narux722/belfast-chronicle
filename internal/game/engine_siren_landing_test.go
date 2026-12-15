package game

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// TestEngine_Siren_FleetsLandWhereTheStoryGoesOn: on a story map the fleets
// come in on its own cells, where they are known; on the others, on the cell
// the client picked, unless what the story asks for can't be reached from it:
// then, on the nearest one from which it can.
func TestEngine_Siren_FleetsLandWhereTheStoryGoesOn(t *testing.T) {
	landing := func(randomID uint32, picked *[2]uint32) (*worldMap, [][2]uint32) {
		t.Helper()
		m := generateWorldMap(randomID, worldRandomMaps[randomID].Templates[0][0], 1)
		return m, storyLanding(m, picked, 2)
	}
	for _, c := range []struct {
		name         string
		random       uint32
		picked, want [2]uint32
		aim          [2]uint32
	}{
		{"Deja Vu from zone 44", 203, [2]uint32{7, 0}, [2]uint32{1, 0}, [2]uint32{2, 7}},
		{"Deja Vu from zone 42", 203, [2]uint32{0, 7}, [2]uint32{1, 0}, [2]uint32{2, 7}},
		{"Crimson Shadow from zone 24", 205, [2]uint32{2, 0}, [2]uint32{3, 0}, [2]uint32{5, 5}},
		{"Formidable Foe from zone 111", 215, [2]uint32{0, 3}, [2]uint32{2, 10}, [2]uint32{4, 5}},
		{"Rescue from zone 84", 223, [2]uint32{8, 8}, [2]uint32{8, 8}, [2]uint32{3, 4}},
		{"One Fell Swoop from zone 91", 225, [2]uint32{0, 5}, [2]uint32{0, 4}, [2]uint32{3, 1}},
	} {
		m, got := landing(c.random, &c.picked)
		if len(got) != 2 || got[0] != c.want {
			t.Errorf("%s: the fleets land on %v, expected %v", c.name, got, c.want)
			continue
		}
		for _, cell := range got {
			if !m.getsTo(cell)[c.aim] {
				t.Errorf("%s: %v can't be reached from %v", c.name, c.aim, cell)
			}
		}
	}
	// the prologue's Exercise Area: west of the wall, by the event that opens
	// it, not past the wall where more of the story is (the guide waits for the
	// first event)
	if m, got := landing(202, nil); len(got) != 2 || got[0] != [2]uint32{6, 1} || !m.getsTo(got[0])[[2]uint32{4, 1}] {
		t.Errorf("Exercise Area: the fleets land on %v, expected (6, 1), by the event on (4, 1)", got)
	}
	// wherever they come from, in all of the maps the story goes through
	for id, config := range worldTasks {
		if config.Type != worldStoryTaskType || len(config.FollowingRandom) == 0 || len(worldEventFamily(config.FollowingRandom[0])) == 0 {
			continue
		}
		m, _ := landing(config.FollowingRandom[0], nil)
		template := worldTemplates[m.TemplateID]
		aims := storyAims(m, template)
		for _, grid := range template.Grids[:min(len(template.Grids), 12)] {
			got := storyLanding(m, &[2]uint32{grid.Row, grid.Column}, 2)
			if len(got) == 0 {
				t.Errorf("task %d, map %d: nothing of the story can be reached", id, m.RandomID)
				break
			}
			if seen := m.getsTo(got[0]); !slices.ContainsFunc(aims, func(aim [2]uint32) bool { return seen[aim] }) {
				t.Errorf("task %d, map %d: from %v nothing of the story can be reached", id, m.RandomID, got[0])
			}
		}
	}
	// the rest of the maps keep the client's cell
	if m := generateWorldMap(44, worldRandomMaps[44].Templates[0][0], 1); storyLanding(m, &[2]uint32{1, 1}, 2) != nil {
		t.Error("a zone that isn't of the story is given other cells")
	}
}

// TestEngine_Siren_TheKnownEntriesAreCellsOfTheirMap: every fleet of the story
// fits, each on a cell of its own.
func TestEngine_Siren_TheKnownEntriesAreCellsOfTheirMap(t *testing.T) {
	for random, entry := range worldStoryEntries {
		m := generateWorldMap(random, worldRandomMaps[random].Templates[0][0], 1)
		cells := storyLanding(m, nil, 4)
		if len(cells) != 4 || !slices.Equal(cells[:len(entry)], entry) {
			t.Errorf("map %d: the fleets come in on %v, expected %v first", random, cells, entry)
		}
		for i, cell := range cells {
			if !m.stayPoint(cell, nil, nil) || slices.Contains(cells[:i], cell) {
				t.Errorf("map %d: a fleet can't come in on %v", random, cell)
			}
		}
	}
}

// TestEngine_Siren_BackFromAChapterByTheFirstCorner: where the server chooses,
// the fleets of an ordinary zone are next to its first corner, the first one
// below it and the second on its right.
func TestEngine_Siren_BackFromAChapterByTheFirstCorner(t *testing.T) {
	for _, zone := range []uint32{31, 33} {
		m := &worldMap{RandomID: zone, TemplateID: worldRandomMaps[zone].Templates[0][0]}
		if got := worldStartCells(m, 2); !slices.Equal(got, [][2]uint32{{1, 0}, {0, 1}}) {
			t.Errorf("zone %d: the fleets come in on %v", zone, got)
		}
	}
}

// TestEngine_Siren_EventsLeaveThePortItsCells: an event whose cell in the
// tables is one of the port's goes to the nearest free one, as the second event
// of "Chapter 5-4 Teatime" does in the official game.
func TestEngine_Siren_EventsLeaveThePortItsCells(t *testing.T) {
	m := generateWorldMap(263, worldRandomMaps[263].Templates[0][0], 1)
	op := &worldOp{m: m, state: &worldState{}, rng: rand.New(rand.NewPCG(1, 1))}
	op.spawnEvents(nil, []uint32{26311}, false)
	at := slices.IndexFunc(m.Attachments, func(a *worldAttachment) bool { return a.ID == 26311 })
	if at < 0 {
		t.Fatal("the event isn't on the map")
	}
	if a := m.Attachments[at]; [2]uint32{a.Row, a.Column} != [2]uint32{5, 3} {
		t.Errorf("the event is on (%d, %d), expected (5, 3)", a.Row, a.Column)
	}
}

// TestEngine_Siren_NothingTakesTheStoryBack: no event of a story map hands out
// a story task from before the map's own, which is how 26720 of "Chapter 5-6-2
// Deep Circulation" took the fleets back to 5-6-1.
func TestEngine_Siren_NothingTakesTheStoryBack(t *testing.T) {
	m := generateWorldMap(267, worldRandomMaps[267].Templates[0][0], 1)
	has := func(id uint32) bool {
		return slices.ContainsFunc(m.Attachments, func(a *worldAttachment) bool { return a.ID == id })
	}
	if has(26720) || !has(26700) {
		t.Errorf("26720 on the map: %v, 26700: %v; expected only 26700", has(26720), has(26700))
	}
	if !leadsBack(267, 26720) || leadsBack(260, 26000) {
		t.Error("26720 leads back to 5-6-1 and 26000, which starts the chapter, doesn't")
	}
}

// TestEngine_Siren_TheAbyssIsEnteredByItsGate: whatever cell the client picks,
// the fleets come in on an Abyssal Zone together, where they get to its gate.
func TestEngine_Siren_TheAbyssIsEnteredByItsGate(t *testing.T) {
	for random, zone := range worldZones {
		if zone != worldZoneAbyssal {
			continue
		}
		m := generateWorldMap(random, worldRandomMaps[random].Templates[0][0], 1)
		cells := storyLanding(m, &[2]uint32{2, 12}, 4)
		if !slices.Equal(cells, worldAbyssalEntry) {
			t.Errorf("map %d: the fleets come in on %v, expected %v", random, cells, worldAbyssalEntry)
			continue
		}
		if !m.getsTo(cells[0])[[2]uint32{14, 6}] {
			t.Errorf("map %d: the gate can't be reached", random)
		}
	}
}
