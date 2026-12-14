package game

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// puzzleOp is a puzzle with its fleets where they come in.
func puzzleOp(t *testing.T, random uint32) *worldOp {
	t.Helper()
	m := generateWorldMap(random, worldRandomMaps[random].Templates[0][0], 1)
	op := &worldOp{m: m, state: &worldState{}, rng: rand.New(rand.NewPCG(1, 1)), reply: &protobuf.SC_33104{}}
	for i := range uint32(4) {
		op.state.Fleets = append(op.state.Fleets, &worldFleet{ID: i + 1})
	}
	op.fleet = op.state.Fleets[0]
	op.placeFleets(nil)
	return op
}

func (op *worldOp) count(id uint32) int {
	return len(slices.DeleteFunc(slices.Clone(op.m.Attachments), func(a *worldAttachment) bool { return a.Type != worldAttachEvent || a.ID != id }))
}

// TestEngine_Siren_PuzzlesStartWithTheirPieces: the puzzles of a floor have
// what they start with, and not what it turns into or comes back later.
func TestEngine_Siren_PuzzlesStartWithTheirPieces(t *testing.T) {
	for random, want := range map[uint32]map[uint32]int{
		820: {82010: 1, 82021: 5, 82022: 0, 82051: 1, 82052: 0, 82056: 1, 82057: 0},
		823: {82371: 1, 82380: 1, 82381: 1, 82310: 0, 82311: 0, 82301: 0, 82340: 0},
		826: {82621: 1, 82630: 1, 82601: 0, 82602: 0, 82640: 1, 82650: 0},
		860: {86020: 1, 86021: 3, 86022: 0, 86030: 2, 86031: 2, 86033: 0},
		866: {86600: 1, 86610: 1, 86612: 0, 86615: 0, 86617: 0, 86630: 1},
	} {
		op := puzzleOp(t, random)
		for id, n := range want {
			if got := op.count(id); got != n {
				t.Errorf("map %d: %d of event %d, expected %d", random, got, id, n)
			}
		}
		for i, fleet := range op.state.Fleets {
			if cell := fleetCell(fleet); cell != worldPuzzleEntries[random][i] {
				t.Errorf("map %d: fleet %d comes in on %v, expected %v", random, i+1, cell, worldPuzzleEntries[random][i])
			}
		}
	}
}

// TestEngine_Siren_TheIceComesBackAfterSixActions: once its device is used, the
// outer ice of 866 is back after three actions and the inner one after six.
func TestEngine_Siren_TheIceComesBackAfterSixActions(t *testing.T) {
	op := puzzleOp(t, 866)
	op.triggerEffect(worldEffectTriggerReset, nil, []uint32{866000, 866001})
	for action := 1; action <= 6; action++ {
		if err := op.round(); err != nil {
			t.Fatal(err)
		}
		if outer, inner := op.count(86615) > 0, op.count(86617) > 0; outer != (action >= 3) || inner != (action >= 6) {
			t.Errorf("after %d actions: the outer ice %v, the inner %v", action, outer, inner)
		}
	}
	op.triggerEffect(worldEffectTriggerWait, nil, []uint32{866000, 866001})
	if len(op.m.Armed) > 0 {
		t.Errorf("the clocks go on: %v", op.m.Armed)
	}
}

// TestEngine_Siren_TheCorrosionSpreads: the corrosion of 826 goes to the cells
// around it, not over an obstacle nor where it already is.
func TestEngine_Siren_TheCorrosionSpreads(t *testing.T) {
	op := puzzleOp(t, 826)
	ev := newWorldEvent(worldCorrosionSpread, 12, 6)
	op.m.addAttachment(ev)
	op.m.addAttachment(newWorldEvent(82650, 12, 7))
	op.spawnEvents(ev, []uint32{worldCorrosionNext, worldCorrosionNext, worldCorrosionNext, worldCorrosionNext}, true)
	if n := op.count(worldCorrosionNext); n != 3 {
		t.Fatalf("it went to %d cells, expected 3: there is an obstacle on the other", n)
	}
	op.spawnEvents(ev, []uint32{worldCorrosionNext, worldCorrosionNext, worldCorrosionNext, worldCorrosionNext}, true)
	if n := op.count(worldCorrosionNext); n != 3 {
		t.Errorf("it came again where it was: %d", n)
	}
}

// TestEngine_Siren_TheWindJumps: a wind takes a fleet as far as it is strong,
// over the rocks, on every map that has one.
func TestEngine_Siren_TheWindJumps(t *testing.T) {
	op := puzzleOp(t, 860)
	op.fleet.Row, op.fleet.Column = 12, 6
	if err := op.round(); err != nil {
		t.Fatal(err)
	}
	if cell := fleetCell(op.fleet); cell != [2]uint32{12, 2} {
		t.Errorf("the wind of (12, 6) takes the fleet to %v, expected (12, 2)", cell)
	}
	for id, template := range worldTemplates {
		m := &worldMap{TemplateID: id, Lands: templateLands(template)}
		for _, land := range m.Lands {
			if land.Type != worldTerrainWind {
				continue
			}
			fleet := &worldFleet{Row: land.Row, Column: land.Column}
			op := &worldOp{m: m, state: &worldState{Fleets: []*worldFleet{fleet}}}
			if n := len(op.windPath(fleet, land)); n != int(land.Distance) {
				t.Errorf("template %d: the wind of (%d, %d) takes a fleet %d cells, expected %d", id, land.Row, land.Column, n, land.Distance)
			}
		}
	}
}
