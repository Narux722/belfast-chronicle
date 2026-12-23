//go:build !core

package game

import "testing"

// TestLocal_DeletedEvents_Stages: the stages of the big events of 2021 and 2022,
// which the client deleted, are whole: every one that gives rewards has a boss, each
// of its bosses gives the event's points (but a side stage, which the wiki gives
// none), and the Specialized Cores are the ones of the wiki's lists.
func TestLocal_DeletedEvents_Stages(t *testing.T) {
	cores := map[uint32]uint32{
		// Virtual Tower, a list of its own
		1630001: 2, 1630002: 2, 1630003: 3, 1630004: 5, 1630041: 10,
	}
	// Mirror Involution, Upon the Shimmering Blue, Tower of Transcendence, Abyssal
	// Refrain, Rondo at Rainbow's End, Pledge of the Radiant Court: A, B, C, D and SP
	for _, first := range []uint32{1520001, 1560001, 1600001, 1620001, 1640001, 1650001} {
		for i := range uint32(3) {
			cores[first+i], cores[first+3+i], cores[first+20+i], cores[first+23+i] = 2, 3, 4, 6
		}
		cores[first+40] = 10
	}
	for id, want := range cores {
		template := chapterTemplates[id]
		if template == nil {
			t.Errorf("no stage %d", id)
			continue
		}
		name := chapterLabels()[id].name
		if n := bossCores(template); n != want {
			t.Errorf("%d (%s): %d cores, wanted %d", id, name, n, want)
		}
		if len(template.bosses) == 0 {
			t.Errorf("%d (%s) has no boss", id, name)
		}
		for _, boss := range template.bosses {
			if len(eventPTTables()[boss]) == 0 {
				t.Errorf("%d (%s): its boss %d gives no event points", id, name, boss)
			}
		}
	}
	// the boss battle of Angel of the Iris, by difficulty
	for stage, points := range map[uint32]uint32{1659001: 30, 1659002: 70, 1659003: 120, 1659004: 287} {
		if got := activityBossDropRows()[stage].Contribution; got != points {
			t.Errorf("the boss stage %d gives %d points, wanted %d", stage, got, points)
		}
	}
}
