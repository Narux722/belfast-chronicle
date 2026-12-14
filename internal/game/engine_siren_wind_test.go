package game

import (
	"slices"
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// windyZone is an Explorable zone with a Promoted "Pawn" (10330017) on (9, 2)
// and the weather another one left (5100) on (7, 2), whose winds may fall on it.
func windyZone() (*worldOp, *worldAttachment) {
	const zone = 33
	m := &worldMap{RandomID: zone, TemplateID: worldRandomMaps[zone].Templates[0][0]}
	m.addAttachment(newWorldEvent(10330017, 9, 2))
	source := newWorldEvent(5100, 7, 2)
	m.addAttachment(source)
	return &worldOp{m: m, state: &worldState{}, rng: worldRand(1), reply: &protobuf.SC_33104{}}, source
}

// TestEngine_Siren_NoWindOverWhatHasToBeReached: the weather a Promoted "Pawn"
// leaves puts its whirlwinds around it, but not on another one, which no fleet
// could stay next to: the map's turn comes before the battle.
func TestEngine_Siren_NoWindOverWhatHasToBeReached(t *testing.T) {
	winds := map[[2]uint32]bool{}
	for effect := uint32(5103); effect <= 5132; effect++ {
		if worldEffects[effect].EffectType != worldEffectTerrain {
			continue
		}
		op, source := windyZone()
		if err := op.runEffect(source, effect, 0); err != nil {
			t.Fatal(err)
		}
		for _, land := range op.m.Lands {
			if land.Type == worldTerrainWind {
				winds[[2]uint32{land.Row, land.Column}] = true
			}
		}
		if land, ok := op.m.land([2]uint32{9, 2}); ok && land.Type == worldTerrainWind {
			t.Errorf("effect %d: a wind over the Pawn", effect)
		}
	}
	if len(winds) == 0 {
		t.Fatal("the weather has no winds at all")
	}
}

// TestEngine_Siren_AStoredWindIsCalmed: a zone kept with a wind over something
// to reach loses that wind, and no other.
func TestEngine_Siren_AStoredWindIsCalmed(t *testing.T) {
	op, _ := windyZone()
	op.m.Lands = []worldLand{
		{Row: 9, Column: 2, Type: worldTerrainWind, DirRow: -1, Distance: 2},
		{Row: 5, Column: 2, Type: worldTerrainWind, DirRow: -1, Distance: 2},
	}
	if op.calmWinds(); !slices.Equal(op.lands, [][2]uint32{{9, 2}}) {
		t.Errorf("the client is told of %v", op.lands)
	}
	if _, ok := op.m.land([2]uint32{5, 2}); !ok {
		t.Error("the other wind is gone too")
	}
}
