package game

import (
	"math/rand/v2"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// coordinatesOf are the META Coordinates and the Dossier Coordinate Data of a
// reply's drops.
func coordinatesOf(drops []*protobuf.DROPINFO) (current, past uint32) {
	for _, drop := range drops {
		if drop.GetType() != dropTypeVItem {
			continue
		}
		switch drop.GetId() {
		case vitemWorldBossPt:
			current += drop.GetNumber()
		case vitemWorldBossPastPt:
			past += drop.GetNumber()
		}
	}
	return current, past
}

// TestEngine_Siren_DossierCoordinates: whatever gives META Coordinates in
// Operation Siren gives as many of the Dossier's, so that its battles can be
// summoned; a resource node, a promoted "Pawn", a daily mission.
func TestEngine_Siren_DossierCoordinates(t *testing.T) {
	official(t)
	rng := rand.New(rand.NewPCG(3, 3))
	var promoted uint32
	for id := range worldExpeditions {
		if current, _ := coordinatesOf(worldDisplayedLoot(worldBattleLoot(rng, id, 5), id, 5)); current > 0 && len(worldExpeditions[id].AwardDisplayWorld) > 0 && (promoted == 0 || id < promoted) {
			promoted = id
		}
	}
	for name, drops := range map[string][]*protobuf.DROPINFO{
		"a Safe Zone's node": worldEventLoot(rng, 1100500, 5, worldZoneSafe),
		"a promoted enemy":   worldDisplayedLoot(worldBattleLoot(rng, promoted, 5), promoted, 5),
	} {
		if current, past := coordinatesOf(drops); current == 0 || past != current {
			t.Errorf("%s gives %d META Coordinates and %d of the Dossier's", name, current, past)
		}
	}
	if current, past := coordinatesOf(worldBattleLoot(rng, 292000, 5)); current != 0 || past != 0 {
		t.Errorf("a story fleet gives %d and %d", current, past)
	}

	// the dailies pay 10 or 20 each: 21 of them pass both limits
	daily := uint32(0)
	for id, config := range worldTasks {
		if config.ServerType == worldTaskServerDaily && config.Drop != 0 && config.CompleteCondition != worldTaskSubmitItem && config.CompleteCondition != worldTaskPressing && (daily == 0 || id < daily) {
			if current, _ := coordinatesOf(configDrops(config.Show)); current > 0 {
				daily = id
			}
		}
	}
	if daily == 0 {
		t.Fatal("no daily mission with META Coordinates")
	}
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now())
	each := uint32(0)
	for n := range uint32(21) {
		worldOfTest(t, game, commander.ID, 32, worldTask{ID: daily, AcceptTime: 1, Progress: max(worldTasks[daily].CompleteParameterNum, 1)})
		client := fakeClient(commander.ID)
		if err := game.handleWorldSubmitTask(client, &protobuf.CS_33207{TaskId: proto.Uint32(daily)}); err != nil {
			t.Fatal(err)
		}
		current, past := coordinatesOf(firstOne[*protobuf.SC_33208](t, client, 33208).GetDrops())
		if current == 0 || past != current {
			t.Fatalf("daily %d tells the client of %d META Coordinates and %d of the Dossier's", daily, current, past)
		}
		each = current
		boss, err := loadWorldBoss(t.Context(), game.DB.Queries, commander.ID, serverNow())
		if err != nil {
			t.Fatal(err)
		}
		if want := min(each*(n+1), 200); boss.SummonPt != want || boss.SummonPtOld != want {
			t.Fatalf("after %d dailies: %d META Coordinates and %d of the Dossier's, want %d", n+1, boss.SummonPt, boss.SummonPtOld, want)
		}
	}
	if each*21 <= 200 {
		t.Fatalf("21 dailies of %d don't reach the limit", each)
	}
}
