package game

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Map_AirSupportArea: the airstrike reaches the row it is called on
// and the one above, two columns to each side, and no enemy past them.
func TestEngine_Map_AirSupportArea(t *testing.T) {
	const size, row, column = 8, 4, 4
	enemy := chapterTemplates[101].enemies[0].id
	session := &chapterSession{template: &chapterTemplate{}, info: &protobuf.CURRENTCHAPTERINFO{}}
	var want [][2]uint32
	for r := uint32(1); r <= size; r++ {
		for c := uint32(1); c <= size; c++ {
			cell := &protobuf.CHAPTERCELLINFO_P13{Pos: cellPos(r, c)}
			setCell(cell, attachEnemy, enemy, cellFlagActive)
			session.info.CellList = append(session.info.CellList, cell)
			if r >= row-1 && r <= row && c >= column-2 && c <= column+2 {
				want = append(want, [2]uint32{r, c})
			}
		}
	}
	reply := session.airSupport(row, column)
	var told, hurt [][2]uint32
	for _, cell := range reply.GetAiActList()[0].GetMapUpdate() {
		told = append(told, [2]uint32{cell.GetPos().GetRow(), cell.GetPos().GetColumn()})
	}
	for _, cell := range session.info.CellList {
		if cell.GetItemData() != 0 {
			hurt = append(hurt, [2]uint32{cell.GetPos().GetRow(), cell.GetPos().GetColumn()})
		}
	}
	if len(want) != 10 || !slices.Equal(told, want) || !slices.Equal(hurt, want) {
		t.Errorf("a strike on (%d, %d) tells of %v and hurts %v (%v)", row, column, told, hurt, want)
	}
	// on an edge it reaches what there is
	session.info.CellList = session.info.CellList[:1]
	session.info.CellList[0].ItemData = proto.Uint32(0)
	if session.airSupport(1, 1); session.info.CellList[0].GetItemData() == 0 {
		t.Error("a strike on the corner misses it")
	}
}

// TestEngine_Map_IsolationOntoAWreck: Tactical Isolation leaves the enemy where
// the client offers it (considerAsStayPoint): on an empty cell or on the wreck of
// a fleet, never on another enemy, a box or an obstacle.
func TestEngine_Map_IsolationOntoAWreck(t *testing.T) {
	official(t)
	const enemy = 1
	from, to := [2]uint32{2, 2}, [2]uint32{2, 3}
	for _, c := range []struct {
		what       string
		kind, flag uint32
		data       uint32
		free       bool
	}{
		{"nothing", attachNone, cellFlagActive, 0, true},
		{"a sunk enemy", attachEnemy, cellFlagDisabled, 0, true},
		{"a sunk elite", attachElite, cellFlagDisabled, 0, true},
		{"an enemy", attachEnemy, cellFlagActive, 0, false},
		{"a box", attachBox, cellFlagActive, 0, false},
		{"an obstacle", attachStory, cellFlagTriggerActive, eventObstacle, false},
	} {
		session := &chapterSession{template: &chapterTemplate{}, info: &protobuf.CURRENTCHAPTERINFO{}}
		for column := uint32(1); column <= 4; column++ {
			session.template.grids = append(session.template.grids, chapterGrid{row: 2, column: column, walkable: true})
			cell := &protobuf.CHAPTERCELLINFO_P13{Pos: cellPos(2, column)}
			setCell(cell, attachNone, 0, cellFlagActive)
			session.info.CellList = append(session.info.CellList, cell)
		}
		setCell(session.cell(from[0], from[1]), attachEnemy, enemy, cellFlagActive)
		target := session.cell(to[0], to[1])
		setCell(target, c.kind, enemy, c.flag)
		target.ItemData = proto.Uint32(c.data)
		if free := session.expel(from, to).GetResult() == 0; free != c.free {
			t.Errorf("onto %s: done %v, %v was expected", c.what, free, c.free)
		}
		if moved := session.cell(from[0], from[1]).GetItemType() == attachNone && target.GetItemType() == attachEnemy && target.GetItemFlag() == cellFlagActive; moved != c.free {
			t.Errorf("onto %s: the enemy moved %v", c.what, moved)
		}
	}
}
