package game

import (
	"testing"
)

// TestEngine_Map_SubmarineAroundObstacles: the submarines go around what closes
// the way as the sortie begins (existBarrier: the map events of type 2), and the
// move costs those steps [client: ChapterLevelData:findPath without a subject].
// The steps are the client's, on its own tables.
func TestEngine_Map_SubmarineAroundObstacles(t *testing.T) {
	official(t)
	checked := 0
	for _, c := range []struct {
		stage    uint32
		from, to [2]uint32
		steps    int
	}{
		{1740004, [2]uint32{7, 4}, [2]uint32{3, 4}, 6},
		{1740005, [2]uint32{6, 9}, [2]uint32{4, 9}, 4},
		{2100404, [2]uint32{7, 9}, [2]uint32{2, 8}, 16},
		{2100405, [2]uint32{8, 8}, [2]uint32{4, 8}, 24},
		{2100406, [2]uint32{8, 7}, [2]uint32{8, 5}, 14},
	} {
		if chapterTemplates[c.stage] == nil {
			continue // the client no longer has it
		}
		checked++
		session := stageLaidOut(t, c.stage, false)
		if got := session.submarineSteps(c.from, c.to); got != c.steps {
			t.Errorf("%d, %v to %v: %d steps, the client's %d", c.stage, c.from, c.to, got, c.steps)
		}
	}
	if checked < 3 {
		t.Errorf("only %d stages with obstacles", checked)
	}
	// nowhere to go: onto the obstacle itself
	session := stageLaidOut(t, 101, false)
	var free [][2]uint32
	for _, grid := range session.template.grids {
		if grid.walkable && session.cell(grid.row, grid.column).GetItemType() == attachNone {
			free = append(free, [2]uint32{grid.row, grid.column})
		}
	}
	if session.submarineSteps(free[0], free[1]) <= 0 {
		t.Fatalf("no way from %v to %v in an open sea", free[0], free[1])
	}
	cell := session.cell(free[1][0], free[1][1])
	setCell(cell, attachStory, 1, cellFlagTriggerActive)
	cell.ItemData = new(uint32)
	*cell.ItemData = eventObstacle
	if got := session.submarineSteps(free[0], free[1]); got != -1 {
		t.Errorf("onto an obstacle: %d steps", got)
	}
}
