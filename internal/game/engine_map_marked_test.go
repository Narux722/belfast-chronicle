package game

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"
)

// TestEngine_Map_MarkedCells: hololive's lava and night cells and Kizuna AI's
// alarms do to a fleet that goes through them what ambush_ratio_extra says:
// the alarm always, the lava now and then, the ambush only at night.
func TestEngine_Map_MarkedCells(t *testing.T) {
	official(t)
	enter := func(session *chapterSession, at [2]uint32, times int) (boxes, ambushes int) {
		for range times {
			cell := session.springMarked(at[0], at[1])
			switch {
			case cell == nil:
				continue
			case cell.GetItemType() == attachBox:
				boxes++
			case cell.GetItemType() == attachAmbush && cell.GetItemFlag() == cellFlagAmbush:
				ambushes++
			}
			setCell(cell, attachNone, 0, 0)
			session.ambushed = slices.DeleteFunc(session.ambushed, func(key [2]uint32) bool { return key == at })
		}
		return boxes, ambushes
	}
	const night, day = statusNight, 3
	for _, c := range []struct {
		stage    uint32
		flag     uint32
		status   uint32
		low, top float64 // how often
		box      bool
	}{
		{1220004, flagAlarm, 0, 1, 1, true},
		{1290009, flagLava, 0, 0.25, 0.75, true},
		{1290009, flagNightmare, night, 1, 1, false},
		{1290009, flagNightmare, day, 0, 0, false},
	} {
		if chapterTemplates[c.stage] == nil {
			continue // the client no longer has it
		}
		session := stageLaidOut(t, c.stage, false)
		session.info.MainGroupList = nil
		if c.status != 0 {
			session.info.ExtraFlagList = []uint32{c.status}
		}
		cells := 0
		for _, event := range session.template.events {
			for _, rule := range event.flags {
				if rule.flag != c.flag {
					continue
				}
				if cell := session.cell(rule.from[0], rule.from[1]); cell == nil || cell.GetItemType() != attachNone || session.occupied(rule.from[0], rule.from[1]) {
					continue // a fleet is on it
				}
				cells++
				const times = 400
				boxes, ambushes := enter(session, rule.from, times)
				got, other := ambushes, boxes
				if c.box {
					got, other = boxes, ambushes
				}
				if rate := float64(got) / times; rate < c.low || rate > c.top || other != 0 {
					t.Errorf("%d: the cell %v, flag %d with status %d: %d boxes and %d ambushes of %d", c.stage, rule.from, c.flag, c.status, boxes, ambushes, times)
				}
			}
		}
		if cells == 0 {
			t.Errorf("%d: no cell with the flag %d", c.stage, c.flag)
		}
	}
	if chapterTemplates[1290009] == nil {
		return // the client no longer has it
	}
	// a cell with no mark does nothing
	session := stageLaidOut(t, 1290009, false)
	session.info.ExtraFlagList = []uint32{night}
	for _, grid := range session.template.grids {
		if marked := session.flagged(grid.row, grid.column, flagNightmare) || session.flagged(grid.row, grid.column, flagLava); !marked && session.springMarked(grid.row, grid.column) != nil {
			t.Errorf("the plain cell %d, %d sprang", grid.row, grid.column)
		}
	}
	// and in Clearing Mode none is
	if chapterLoopTemplates[1290009] == nil {
		t.Fatal("1290009 has no Clearing Mode")
	}
	for _, cell := range stageLaidOut(t, 1290009, true).info.GetCellFlagList() {
		if slices.ContainsFunc(cell.GetFlagList(), func(flag uint32) bool { return flag == flagAlarm || flag == flagLava || flag == flagNightmare }) {
			t.Errorf("marked in Clearing Mode: %v", cell)
		}
	}
}

// TestEngine_Map_StrongholdsWin: Line of Defense (Ashen Simulacrum's SP) is won
// once its two Siren Strongholds are down, and only then; they bring the elite
// fleets that go for the harbour, never another stronghold.
func TestEngine_Map_StrongholdsWin(t *testing.T) {
	official(t)
	const stage, stronghold = 1250017, 1241214
	if chapterTemplates[stage] == nil {
		t.Skip("the client no longer has the stage")
	}
	session := stageLaidOut(t, stage, false)
	if standing, _ := session.fleetsOf([]uint32{stronghold}); standing != 2 {
		t.Fatalf("%d strongholds on the map", standing)
	}
	for _, id := range session.brought() {
		if expeditionTemplates[id].AI == lairAI || !slices.ContainsFunc(harbourStages()[stage].DamageByID, func(entry [2]uint32) bool { return entry[0] == id }) {
			t.Errorf("a stronghold brings %d", id)
		}
	}
	down := 0
	for _, fleet := range session.info.GetAiList() {
		if fleet.GetItemId() != stronghold {
			continue
		}
		if session.won() {
			t.Fatalf("won with %d strongholds down", down)
		}
		fleet.ItemFlag = proto.Uint32(cellFlagDisabled)
		down++
	}
	if !session.won() {
		t.Errorf("%d strongholds down and not won", down)
	}
}
