package game

import (
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Siren_RestBringsSupplies: Regroup and Rest repairs the fleets and
// leaves the logistics team's event with the acting one, which gives three Energy
// Storage Devices and a Full Complete Repair Pack, once.
func TestEngine_Siren_RestBringsSupplies(t *testing.T) {
	official(t)
	template := worldRandomMaps[22].Templates[0][0]
	var at [2]uint32
	for _, c := range worldTemplates[template].Grids {
		if worldTemplates[template].isWalkable(c.Row, c.Column) {
			at = [2]uint32{c.Row, c.Column}
			break
		}
	}
	fleet := &worldFleet{ID: 1, Row: at[0], Column: at[1], Damage: 2, Ships: []worldShip{{ID: 7, HPRant: 10}}}
	other := &worldFleet{ID: 2, Ships: []worldShip{{ID: 8, HPRant: 20}}}
	state := &worldState{Count: worldCountInfo{Progress: 200}, Fleets: []*worldFleet{fleet, other}}
	state.Stamina.Power = 100
	m := &worldMap{RandomID: 22, TemplateID: template}
	op := &worldOp{now: time.Now(), state: state, m: m, fleet: fleet, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
	if err := op.maintenance(); err != nil {
		t.Fatal(err)
	}
	if fleet.Ships[0].HPRant != fullHP || other.Ships[0].HPRant != fullHP || fleet.Damage != 0 || state.Stamina.Power != 50 {
		t.Errorf("the fleets %+v and %+v with %d action points left", fleet, other, state.Stamina.Power)
	}
	ev := m.cellEvent(at)
	if ev == nil || ev.ID != 310 {
		t.Fatalf("no supplies with the fleet: %+v", ev)
	}
	for n := range ev.Effects {
		if worldEffects[ev.Effects[n]].AutoActivate == 0 {
			t.Errorf("the client wouldn't ask for effect %d by itself", ev.Effects[n])
		}
	}
	for range 2 {
		if err := op.event(at, 0); err != nil {
			t.Fatal(err)
		}
	}
	got := map[[2]uint32]uint32{}
	for _, drop := range op.drops {
		got[[2]uint32{drop.GetType(), drop.GetId()}] += drop.GetNumber()
	}
	if len(got) != 2 || got[[2]uint32{dropTypeWorldItem, 110}] != 3 || got[[2]uint32{dropTypeWorldItem, 206}] != 1 {
		t.Errorf("the supplies are %v", got)
	}
	if m.cellEvent(at) != nil {
		t.Error("the supplies are still there")
	}
}
