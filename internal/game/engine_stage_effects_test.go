package game

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Map_StageEffects: the fleets that sail a stage with effects of its own carry
// them, for the client to show them and to take them into each fight; the ones of a stage
// without them carry none.
func TestEngine_Map_StageEffects(t *testing.T) {
	const stage = 304
	surface := chapterTemplates[stage]
	if surface == nil {
		t.Skip("the tables have no 3-4")
	}
	t.Cleanup(func() { chapterTemplates[stage] = surface })
	for _, effects := range [][]uint32{nil, {8874, 8877}} {
		template := *surface
		template.stageEffects = effects
		chapterTemplates[stage] = &template
		game := newGame(t)
		c := newTestCommander(t, game.DB, date(2026, 12, 2, 12, 0))
		var fleet []uint32
		inTx(t, game, c.ID, func(tx *Tx) error {
			for _, id := range []uint32{101171, 201211} {
				ship, err := tx.AddShip(id)
				if err != nil {
					return err
				}
				fleet = append(fleet, ship.GetId())
			}
			return tx.AddResource(ResourceOil, 5000)
		})
		client := fakeClient(c.ID)
		if err := game.handleTracking13101(client, &protobuf.CS_13101{Id: proto.Uint32(stage), Fleet: &protobuf.FLEET_INFO{
			Id: proto.Uint32(1), MainTeam: []*protobuf.TEAM_INFO{{Id: proto.Uint32(1), ShipList: fleet}},
		}}); err != nil {
			t.Fatal(err)
		}
		reply := firstOne[*protobuf.SC_13102](t, client, 13102)
		groups := reply.GetCurrentChapter().GetMainGroupList()
		if reply.GetResult() != 0 || len(groups) == 0 {
			t.Fatalf("the sortie didn't start: %v", reply.GetResult())
		}
		for _, group := range groups {
			if !slices.Equal(group.GetStrategyIds(), effects) {
				t.Errorf("a fleet carries %v, and the stage has %v", group.GetStrategyIds(), effects)
			}
		}
	}
}
