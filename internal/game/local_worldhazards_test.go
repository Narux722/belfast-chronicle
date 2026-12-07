//go:build !core

package game

import (
	"slices"
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestLocal_Sirena_SinTrampas: con no_traps, el efecto 28 no pone ninguna
// trampa (sin la opción las pone: TestMotor_Sirena_Trampas).
func TestLocal_Sirena_SinTrampas(t *testing.T) {
	conVariable(t, &worldHazards.noTraps, true)
	tid := worldRandomMaps[22].Templates[0][0]
	centro := casillaCon5x5(t, worldTemplates[tid])
	m := &worldMap{RandomID: 22, TemplateID: tid}
	ev := newWorldEvent(1, centro[0], centro[1])
	m.addAttachment(ev)
	flota := &worldFleet{ID: 7, Row: centro[0], Column: centro[1], Ships: []worldShip{{ID: 1, HPRant: 10000}}}
	op := &worldOp{state: &worldState{Fleets: []*worldFleet{flota}}, m: m, fleet: flota, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
	if err := op.runEffect(ev, 10023007, 0); err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(m.Attachments, func(a *worldAttachment) bool { return a.Type == worldAttachTrap && a.ID == 1005 }) {
		t.Error("con no_traps se pusieron trampas")
	}
}

// TestLocal_Sirena_SinRefuerzos: con no_reinforcements, a una Obscured con
// Rally Points no le llega ninguna oleada, ni por turnos ni al destruir un
// Rally Point (sin la opción llegan: TestMotor_Sirena_RefuerzosDeObscured).
func TestLocal_Sirena_SinRefuerzos(t *testing.T) {
	conVariable(t, &worldHazards.noReinforcements, true)
	tid := worldRandomMaps[20003].Templates[0][0]
	m := &worldMap{RandomID: 20003, TemplateID: tid}
	placeObscuredZone(m, worldTemplates[tid], worldRand(3))
	if obscuredRallies(m) < 2 {
		t.Fatalf("R3 con %d Rally Points", obscuredRallies(m))
	}
	op := &worldOp{state: &worldState{}, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
	refuerzos := func() int {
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
	if refuerzos() != 0 {
		t.Errorf("con no_reinforcements llegaron refuerzos: %d", refuerzos())
	}
}
