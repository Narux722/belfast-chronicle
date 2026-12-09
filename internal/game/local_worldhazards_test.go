//go:build !core

package game

import (
	"slices"
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestLocal_Siren_WithoutTraps: with no_traps, effect 28 places no trap
// (without the option it places them: TestEngine_Siren_Traps).
func TestLocal_Siren_WithoutTraps(t *testing.T) {
	withVariable(t, &worldHazards.noTraps, true)
	tid := worldRandomMaps[22].Templates[0][0]
	center := cellWith5x5(t, worldTemplates[tid])
	m := &worldMap{RandomID: 22, TemplateID: tid}
	ev := newWorldEvent(1, center[0], center[1])
	m.addAttachment(ev)
	theFleet := &worldFleet{ID: 7, Row: center[0], Column: center[1], Ships: []worldShip{{ID: 1, HPRant: 10000}}}
	op := &worldOp{state: &worldState{Fleets: []*worldFleet{theFleet}}, m: m, fleet: theFleet, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
	if err := op.runEffect(ev, 10023007, 0); err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(m.Attachments, func(a *worldAttachment) bool { return a.Type == worldAttachTrap && a.ID == 1005 }) {
		t.Error("with no_traps traps were placed")
	}
}

// TestLocal_Siren_WithoutReinforcements: with no_reinforcements, an Obscured
// with Rally Points gets no wave, neither by turns nor on destroying a Rally
// Point (without the option they arrive: TestEngine_Siren_ReinforcementsOfObscured).
func TestLocal_Siren_WithoutReinforcements(t *testing.T) {
	withVariable(t, &worldHazards.noReinforcements, true)
	tid := worldRandomMaps[20003].Templates[0][0]
	m := &worldMap{RandomID: 20003, TemplateID: tid}
	placeObscuredZone(m, worldTemplates[tid], worldRand(3))
	if obscuredRallies(m) < 2 {
		t.Fatalf("R3 with %d Rally Points", obscuredRallies(m))
	}
	op := &worldOp{state: &worldState{}, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
	reinforcements := func() int {
		n := 0
		for _, a := range m.Attachments {
			if a.Type == worldAttachEvent && a.ID >= 1000011 && a.ID <= 1000013 {
				n++
			}
		}
		return n
	}
	op.reinforceRallyDown()
	for range 6 {
		if err := op.round(); err != nil {
			t.Fatal(err)
		}
	}
	i := slices.IndexFunc(m.Attachments, func(a *worldAttachment) bool { return worldEvents[a.ID].Name == worldRallyName })
	m.removeAttachment(m.Attachments[i])
	op.reinforceRallyDown()
	if reinforcements() != 0 {
		t.Errorf("with no_reinforcements reinforcements arrived: %d", reinforcements())
	}
}
