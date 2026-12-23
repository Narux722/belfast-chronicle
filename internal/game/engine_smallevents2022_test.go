package game

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// openOldActivity opens an activity of 2022 as its row of then said it was: the
// client's table no longer has it.
func openOldActivity(t *testing.T, config activityConfig) activityConfig {
	t.Helper()
	old, existed := activityConfigs[config.ID]
	config.Time = gamedata.Window{Always: true}
	activityConfigs[config.ID] = config
	t.Cleanup(func() {
		if existed {
			activityConfigs[config.ID] = old
		} else {
			delete(activityConfigs, config.ID)
		}
	})
	return config
}

func givenOf(drops []*protobuf.DROPINFO, kind, id uint32) uint32 {
	return dropCounts(drops)[[2]uint32{kind, id}]
}

// TestEngine_LunarNewYear2022_RedEnvelopes: the envelopes of Manjuu Resort (4218) come
// from the parts of its event, as many as the wiki counts: seven of Fu Shun's Great
// Adventure III, three of the drawing book and the nine chests of the painting, whose
// tiles and landmarks give Hai Chi and Hai Tien. The 25th envelope is U-73's skin.
// None of them gave anything.
func TestEngine_LunarNewYear2022_RedEnvelopes(t *testing.T) {
	packets := openOldActivity(t, activityConfig{ID: 4218, Type: activityTypeRedPackets, ConfigID: 3})
	painting := openOldActivity(t, activityConfig{ID: 4230, Type: activityTypeWorldInPicture, ConfigData: json.RawMessage(`[1]`)})
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	const envelope = 60023
	var minigame, book uint32
	for stage := range uint32(8) {
		drops, _ := miniGameServerStage(miniGameHub[29], stage)
		minigame += givenOf(drops, dropTypeVItem, envelope)
	}
	for id := range uint32(7) {
		drops := coloringAwards[96728+id].draw()
		if len(drops) == 0 {
			t.Errorf("picture %d gives nothing", id+1)
		}
		book += givenOf(drops, dropTypeVItem, envelope)
	}
	if givenOf(coloringAwards[96734].draw(), dropTypeShip, 501011) != 1 {
		t.Error("the last picture doesn't give An Shan")
	}

	// the painting: every tile, then every landmark
	inTx(t, game, c.ID, func(tx *Tx) error {
		state, err := activityState(tx.ctx, tx.Queries, c.ID, painting)
		if err != nil {
			return err
		}
		state.Data2, state.Data3 = 35, 7 // the Exploration and Landmark Points of its missions
		return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
	})
	paint := func(cmd, arg1, arg2 uint32) []*protobuf.DROPINFO {
		reply := operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(painting.ID), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(arg1), Arg2: proto.Uint32(arg2)})
		if reply.GetResult() != 0 {
			t.Fatalf("painting %d %d %d: %d", cmd, arg1, arg2, reply.GetResult())
		}
		return reply.GetAwardList()
	}
	var chests, ships uint32
	for row := range uint32(5) {
		for column := range uint32(7) {
			drops := paint(worldPictureTurn, row+1, column+1)
			chests += givenOf(drops, dropTypeVItem, envelope)
			ships += givenOf(drops, dropTypeShip, 502081)
		}
	}
	for landmark := range uint32(7) {
		ships += givenOf(paint(worldPictureDraw, landmark+1, 0), dropTypeShip, 502071)
	}
	if minigame != 7 || book != 3 || chests != 9 || ships != 2 {
		t.Errorf("envelopes: %d of the mini-game, %d of the book, %d chests; %d of the two ships", minigame, book, chests, ships)
	}
	if got := stateOf(t, game, c.ID, packets).Data1; got != chests {
		t.Errorf("%d envelopes to open, not %d", got, chests)
	}
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.addRedPackets(envelope, 17, time.Now()) })
	for opened := range uint32(26) {
		reply := operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(packets.ID), Cmd: proto.Uint32(1)})
		if skin := givenOf(reply.GetAwardList(), dropTypeSkin, 408052); reply.GetResult() != 0 || (skin == 1) != (opened == 24) {
			t.Errorf("envelope %d: result %d, %d of the skin", opened+1, reply.GetResult(), skin)
		}
	}
}

// TestEngine_DarknessWithinDawn_AKeyIsAGrid: the hub of Darkness Within Dawn has no daily
// tickets: the Info Pts of its missions are, one a grid. Every ten grids give their
// reward and the 60 of them the Intel Report. Before, no grid could be opened.
func TestEngine_DarknessWithinDawn_AKeyIsAGrid(t *testing.T) {
	openOldActivity(t, activityConfig{ID: 4263, Type: 57, ConfigID: 31})
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	send := func(cmd uint32) *protobuf.SC_26104 {
		client := fakeClient(c.ID)
		if err := game.handleMiniGameOperation(client, &protobuf.CS_26103{Hubid: proto.Uint32(31), Cmd: proto.Uint32(cmd)}); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_26104](t, client, 26104)
	}
	left := func() uint32 {
		states, err := miniGameHubStates(context.Background(), game.DB.Queries, c.ID, 31, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return states[31].tickets(time.Now())
	}
	if left() != 0 || send(miniGameComplete).GetResult() == 0 {
		t.Error("a grid opened without a key")
	}
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.grantDrops(configDrops([][]uint32{{dropTypeVItem, 60234, 60}})) })
	if left() != 60 {
		t.Fatalf("%d keys, 60 given", left())
	}
	rewards := 0
	for grid := range 60 {
		reply := send(miniGameComplete)
		if reply.GetResult() != 0 {
			t.Fatalf("grid %d: %d", grid+1, reply.GetResult())
		}
		if gave := len(reply.GetAwardList()) > 0; gave != ((grid+1)%10 == 0) {
			t.Errorf("grid %d: %v", grid+1, reply.GetAwardList())
		} else if gave {
			rewards++
		}
	}
	if rewards != 6 || left() != 0 {
		t.Errorf("%d rewards, %d keys left", rewards, left())
	}
	if reply := send(miniGameUltimate); reply.GetResult() != 0 || givenOf(reply.GetAwardList(), dropTypeEquip, 980) != 1 {
		t.Errorf("the final reward: %v", reply)
	}
}

// TestEngine_BandOfBulins_Prize: the April Fools' page of 2022 (4291, type 81) unlocks its
// battle with the three stars and pays its furniture once.
func TestEngine_BandOfBulins_Prize(t *testing.T) {
	page := openOldActivity(t, activityConfig{ID: 4291, Type: activityTypeAprilReward, ConfigData: json.RawMessage(`[97114]`)})
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	send := func(cmd, arg uint32) *protobuf.SC_11203 {
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(page.ID), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(arg)})
	}
	if send(aprilRewardClaim, 0).GetResult() == 0 {
		t.Error("claimed before the stars")
	}
	if send(aprilRewardUnlock, 1).GetResult() != 0 || send(aprilRewardUnlock, 1).GetResult() == 0 {
		t.Error("the stars: once")
	}
	if reply := send(aprilRewardClaim, 0); reply.GetResult() != 0 || givenOf(reply.GetAwardList(), dropTypeFurniture, 222) != 1 {
		t.Errorf("the prize: %v", reply)
	}
	if send(aprilRewardClaim, 0).GetResult() == 0 {
		t.Error("the prize twice")
	}
	if state := stateOf(t, game, c.ID, page); state.Data1 != 1 || state.Data2 != 1 {
		t.Errorf("state %+v", state)
	}
}
