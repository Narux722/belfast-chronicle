package game

import (
	"slices"
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Siren_AnomalyNodeIsReconnoitredByStandingOnIt: entering a zone
// runs the node's own first effect (its weather) and counts nothing; a fleet
// that stops on it counts one reconnaissance and the node goes, so the
// client's automatic search doesn't come back to it.
func TestEngine_Siren_AnomalyNodeIsReconnoitredByStandingOnIt(t *testing.T) {
	const node = 9000
	var nodes []uint32
	for id := range worldEventTriggers {
		if worldReconNode(id) {
			nodes = append(nodes, id)
		}
	}
	if !slices.Equal(nodes, []uint32{node}) {
		t.Fatalf("the nodes that count as a reconnaissance are %v, expected only %d (the others only place it)", nodes, node)
	}
	tid := worldRandomMaps[22].Templates[0][0]
	m := &worldMap{RandomID: 22, TemplateID: tid}
	fleet := &worldFleet{ID: 1}
	op := &worldOp{state: &worldState{Fleets: []*worldFleet{fleet}}, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(1), fleet: fleet}
	recon := worldEventTriggers[node]

	// two cells side by side where a fleet can stand
	var from, to [2]uint32
	for _, c := range worldTemplates[tid].Grids {
		next := [2]uint32{c.Row, c.Column + 1}
		if worldTemplates[tid].isWalkable(c.Row, c.Column) && worldTemplates[tid].isWalkable(next[0], next[1]) {
			from, to = [2]uint32{c.Row, c.Column}, next
			break
		}
	}
	fleet.Row, fleet.Column = from[0], from[1]
	ev := newWorldEvent(node, to[0], to[1])
	m.addAttachment(ev)

	if err := op.event(to, 0); err != nil {
		t.Fatal(err)
	}
	if _, events := worldTriggerCounts(&op.happened); events[recon] != 0 {
		t.Errorf("entering the zone counts %d reconnaissances", events[recon])
	}
	if !slices.Contains(m.Attachments, ev) {
		t.Fatal("the node went before anybody got to it")
	}
	if err := op.move(to[0], to[1]); err != nil {
		t.Fatal(err)
	}
	if _, events := worldTriggerCounts(&op.happened); events[recon] != 1 {
		t.Errorf("standing on it counts %d reconnaissances, expected 1", events[recon])
	}
	if slices.Contains(m.Attachments, ev) {
		t.Error("the node is still there")
	}
}
