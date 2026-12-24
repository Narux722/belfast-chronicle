package game

import (
	"slices"
	"strconv"
	"testing"
)

// wallsOf are the sides the client closes in each cell of a stage's grids
// (ChapterCell:SetWalkable: a number's four low bits), by row and column; the
// cells nobody walks on aren't there.
func wallsOf(row map[string]any) map[[2]uint32]uint32 {
	cells := map[[2]uint32]uint32{}
	for _, grid := range listLua(row["grids"]) {
		g := listLua(grid)
		at := [2]uint32{uint32(g[0].(float64)), uint32(g[1].(float64))}
		switch walk := g[2].(type) {
		case bool:
			if walk {
				cells[at] = 0
			}
		case float64:
			cells[at] = uint32(walk) & 15
		}
	}
	return cells
}

// stepsWithWalls is how far each cell is from start for a fleet that minds the
// walls: a cell is left through the sides that aren't closed (ForbiddenRight 1,
// ForbiddenLeft 2, ForbiddenDown 4, ForbiddenUp 8).
func stepsWithWalls(cells map[[2]uint32]uint32, start [2]uint32) map[[2]uint32]int {
	steps := map[[2]uint32]int{start: 0}
	for queue := [][2]uint32{start}; len(queue) > 0; queue = queue[1:] {
		at := queue[0]
		for side, delta := range map[uint32][2]int{1: {0, 1}, 2: {0, -1}, 4: {1, 0}, 8: {-1, 0}} {
			next := [2]uint32{uint32(int(at[0]) + delta[0]), uint32(int(at[1]) + delta[1])}
			if _, walkable := cells[next]; !walkable || cells[at]&side != 0 {
				continue
			}
			if _, seen := steps[next]; !seen {
				steps[next] = steps[at] + 1
				queue = append(queue, next)
			}
		}
	}
	return steps
}

// TestOracle_Map_Walls: the third value of a grid can be a number, the sides of
// the cell a wall closes, and a fleet goes around them: with an empty sea, every
// path the server gives is as long as the client's, and never leaves a cell
// through a closed side. In both modes.
func TestOracle_Map_Walls(t *testing.T) {
	official(t)
	stages, around := 0, 0
	for _, loop := range []bool{false, true} {
		table := "chapter_template"
		if loop {
			table = "chapter_template_loop"
		}
		rows := tableClient(t, table)
		for _, id := range numericKeys(rows) {
			cells := wallsOf(rows[strconv.Itoa(id)].(map[string]any))
			walled := false
			for _, closed := range cells {
				walled = walled || closed != 0
			}
			template := chapterTemplateFor(uint32(id), loop)
			if !walled || template == nil {
				continue
			}
			stages++
			session := &chapterSession{template: template, info: newChapter(template, sortieFleets{}, 0)}
			session.info.CellList, session.info.AiList = nil, nil // nothing in the way
			for start := range cells {
				open := map[[2]uint32]uint32{}
				for at := range cells {
					open[at] = 0
				}
				straight, want := stepsWithWalls(open, start), stepsWithWalls(cells, start)
				for goal := range cells {
					if goal == start {
						continue
					}
					path := session.findPath(start[0], start[1], goal[0], goal[1])
					if len(path) != want[goal] {
						t.Fatalf("%d loop %v, %v to %v: %d steps, the client %d", id, loop, start, goal, len(path), want[goal])
					}
					if want[goal] > straight[goal] {
						around++
					}
					at := start
					for _, next := range path {
						side := map[[2]int]uint32{{0, 1}: 1, {0, -1}: 2, {1, 0}: 4, {-1, 0}: 8}[[2]int{int(next[0]) - int(at[0]), int(next[1]) - int(at[1])}]
						if side == 0 || cells[at]&side != 0 {
							t.Fatalf("%d loop %v, %v to %v: through the wall between %v and %v", id, loop, start, goal, at, next)
						}
						at = next
					}
				}
			}
		}
	}
	if stages < 10 || around < 1000 {
		t.Errorf("%d stages with walls, %d paths around one", stages, around)
	}
}

// TestEngine_Map_WallsLeaveAWay: no stage is shut by its walls. From every cell a
// fleet starts on there is a way to each cell the stage puts something on (the
// enemies, the bosses, the boxes, the ammo, the submarines) that there was
// without them. Some stages have open sea past their walls, with nothing on it,
// where nobody gets.
func TestEngine_Map_WallsLeaveAWay(t *testing.T) {
	official(t)
	stages, past := 0, 0
	eachStage(func(id uint32, loop bool, template *chapterTemplate) {
		if !slices.ContainsFunc(template.grids, func(grid chapterGrid) bool { return grid.closed != 0 }) {
			return
		}
		stages++
		kinds, walled, open := map[[2]uint32]uint32{}, map[[2]uint32]uint32{}, map[[2]uint32]uint32{}
		for _, grid := range template.grids {
			if at := [2]uint32{grid.row, grid.column}; grid.walkable {
				kinds[at], walled[at], open[at] = grid.kind, uint32(grid.closed), 0
			}
		}
		starts, bosses := 0, 0
		for from, kind := range kinds {
			if kind != gridBorn {
				continue
			}
			starts++
			with, without := stepsWithWalls(walled, from), stepsWithWalls(open, from)
			for to := range without {
				if _, ok := with[to]; !ok && kinds[to] != 0 {
					t.Errorf("%d loop %v: the walls shut %v, of kind %d, off from %v", id, loop, to, kinds[to], from)
				} else if !ok {
					past++
				} else if kinds[to] == gridBoss {
					bosses++
				}
			}
		}
		if starts == 0 || bosses < starts {
			t.Errorf("%d loop %v: %d cells to start on, %d ways to a boss", id, loop, starts, bosses)
		}
	})
	if stages < 10 || past == 0 {
		t.Errorf("%d stages with walls, %d cells past them", stages, past)
	}
}
