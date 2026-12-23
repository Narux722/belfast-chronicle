package game

import (
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Atelier_BoxesCountForTheirMission: "Open 20 Gear Skin Boxes
// (Atelier Ryza) (obtainable from Synthesis, the Event Exchange and the Supply
// Shop)" counts the boxes synthesized; so does Atelier Yumia's. Each mission
// names two boxes, the one the recipe makes and the shops'.
func TestEngine_Atelier_BoxesCountForTheirMission(t *testing.T) {
	var activities []uint32
	for id, config := range activityConfigs {
		if config.Type == activityTypeAtelier {
			activities = append(activities, id)
		}
	}
	slices.Sort(activities)
	if len(activities) == 0 {
		t.Fatal("no Atelier in the tables")
	}
	atelier := openTestActivity(t, activities[0], activityTypeAtelier)
	game := newGame(t)
	for mission, recipeID := range map[uint32]uint32{24197: 180, 24271: 1026} {
		recipe := atelierRecipes[recipeID]
		if len(recipe.ItemID) < 2 || recipe.ItemID[0] != dropTypeItem || !taskConfigs[mission].target.matches(recipe.ItemID[1]) {
			t.Fatalf("recipe %d makes %v, which mission %d doesn't name", recipeID, recipe.ItemID, mission)
		}
		c := newTestCommander(t, game.DB, time.Now())
		startTask(t, game, c.ID, mission)
		req := &protobuf.CS_26053{ActId: proto.Uint32(atelier.ID), RecipeId: proto.Uint32(recipeID), Times: proto.Uint32(2)}
		inTx(t, game, c.ID, func(tx *Tx) error {
			for _, circleID := range recipe.RecipeCircle {
				material := uint32(0)
				for id := range atelierItems {
					if atelierAccepts(recipe, atelierCircles[circleID], id) && (material == 0 || id < material) {
						material = id
					}
				}
				if material == 0 {
					t.Fatalf("recipe %d: nothing goes in circle %d", recipeID, circleID)
				}
				if err := tx.addAtelierItem(material, 2); err != nil {
					return err
				}
				req.Items = append(req.Items, &protobuf.KVDATA{Key: proto.Uint32(circleID), Value: proto.Uint32(material)})
			}
			return nil
		})
		client := fakeClient(c.ID)
		if err := game.handleAtelierComposite(client, req); err != nil {
			t.Fatal(err)
		}
		if got := firstOne[*protobuf.SC_26054](t, client, 26054).GetResult(); got != 0 {
			t.Fatalf("synthesizing recipe %d: result %d", recipeID, got)
		}
		var pushes []proto.Message
		for _, sent := range sentPackets(t, client) {
			pushes = append(pushes, sent.Msg)
		}
		if got := taskPushed(pushes, mission); got != 2 {
			t.Errorf("two boxes of recipe %d made: mission %d is told at %d, 2 was expected", recipeID, mission, got)
		}
	}
}
