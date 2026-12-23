package game

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_BuildingMaterial_PaidAsItsResource: DATE A LANE's missions pay the data its
// upgrades take as a resource (589), and it gets to the page that has the upgrades
// (50255): the client is told the page after the reply, an upgrade takes it, and what was
// kept as a resource before is there at the next login, once.
func TestEngine_BuildingMaterial_PaidAsItsResource(t *testing.T) {
	const page, resource, item, building = 50255, 589, 65742, 31
	mission, ok := taskConfigs[24721]
	if !ok || len(mission.awards) == 0 || mission.awards[0][0] != dropTypeResource || mission.awards[0][1] != resource {
		t.Fatalf("the mission 24721 pays %v", mission.awards)
	}
	if materialResources()[resource] != item || len(buildingConfigs()[building].Material) == 0 {
		t.Fatalf("the materials that are resources: %v; the building: %+v", materialResources(), buildingConfigs()[building])
	}
	openTestActivity(t, page, activityTypeBuildingBuff)
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	have := func() uint32 {
		t.Helper()
		lists, err := activityKeyValues(t.Context(), game.DB.Queries, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range lists[page][virtualBagList] {
			if entry.GetKey() == item {
				return entry.GetValue()
			}
		}
		return 0
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		if err := tx.grantDrops([]*protobuf.DROPINFO{dropInfo(dropTypeResource, resource, 3)}); err != nil {
			return err
		}
		if len(tx.pushesAfterReply) != 1 {
			t.Errorf("%d messages after the reply, want the page's", len(tx.pushesAfterReply))
		}
		return nil
	})
	if have() != 3 || resources(t, game, c.ID)[resource] != 0 {
		t.Errorf("the page has %d and the commander %d as a resource, want 3 and none", have(), resources(t, game, c.ID)[resource])
	}
	cost := buildingConfigs()[building].Material[0][0][2]
	if reply := operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(page), Cmd: proto.Uint32(1), Arg1: proto.Uint32(building)}); reply.GetResult() != 0 || have() != 3-cost {
		t.Errorf("the upgrade: result %d with %d left, want %d", reply.GetResult(), have(), 3-cost)
	}
	// claimed before
	if err := game.DB.AddResource(t.Context(), db.AddResourceParams{CommanderID: c.ID, ResourceID: resource, Amount: 10}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		inTx(t, game, c.ID, func(tx *Tx) error { return tx.settleMaterialResources(time.Now()) })
		if have() != 13-cost || resources(t, game, c.ID)[resource] != 0 {
			t.Errorf("after the login the page has %d and the commander %d as a resource, want %d and none", have(), resources(t, game, c.ID)[resource], 13-cost)
		}
	}
}
