package game

// The construction Wishing Well (type 55).

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestOracle_Pray_Election: praypoolselectshipview.lua's validations:
// pickup_num (2) different ships from the pool's pickup_list, at most one UR
// (pray_build_UR_warning).
func TestOracle_Pray_Election(t *testing.T) {
	special := prayPools()[3]
	if special.CreateID != 6 || special.PickupNum != 2 {
		t.Fatalf("pool 3: %+v, the client says create_id 6 and pickup_num 2", special)
	}
	for _, tc := range []struct {
		ships []uint32
		vale  bool
	}{
		{[]uint32{105171, 107061}, true},  // UR + SR
		{[]uint32{107061, 107091}, true},  // SR + SR
		{[]uint32{105171, 107101}, false}, // two URs
		{[]uint32{107061}, false},         // a single one
		{[]uint32{107061, 107061}, false}, // repeated
		{[]uint32{107061, 999999}, false}, // outside the list
	} {
		if got := prayChoiceValid(special, tc.ships); got != tc.vale {
			t.Errorf("%v: %v, expected %v", tc.ships, got, tc.vale)
		}
	}
}

// TestOracle_Pray_Pool: the Wishing Well's pool is the permanent one
// (Special, ship_icon 1) with the two picked at their rarity's ratio_display
// (UR 1.2 %, SR 2 %) and, with a UR picked, no other UR (help 4 and 7); in a
// thousand constructions no other UR comes out.
func TestOracle_Pray_Pool(t *testing.T) {
	pool, ok := prayBuildPool(prayPools()[3], []uint32{105171, 107061})
	if !ok {
		t.Fatal("no pool")
	}
	if len(pool.candidates[shipRarityUR]) != 0 {
		t.Errorf("with a UR picked other URs are left: %v", pool.candidates[shipRarityUR])
	}
	if f := pool.featured[shipRarityUR]; len(f) != 1 || f[0].template != 105171 {
		t.Errorf("featured URs: %+v", f)
	}
	if f := pool.featured[5]; len(f) != 1 || f[0].template != 107061 || f[0].rate <= 0 {
		t.Errorf("featured SR: %+v, expected 107061", f)
	}
	if len(pool.candidates[5]) == 0 || len(pool.candidates[2]) == 0 {
		t.Error("the rest of the permanent pool was not left")
	}
	for range 1000 {
		template, _, ok := pickBuildShip(pool)
		if !ok {
			t.Fatal("pickBuildShip without a ship")
		}
		if shipTemplates[template].Rarity == shipRarityUR && template != 105171 {
			t.Fatalf("another UR came out: %d", template)
		}
	}
	// without a UR picked, the permanent pool's URs stay
	if pool, _ := prayBuildPool(prayPools()[3], []uint32{107061, 107091}); len(pool.candidates[shipRarityUR]) == 0 {
		t.Error("without a UR picked, the pool lost its URs")
	}
}

// TestEngine_Pray_Operation: picking (cmd 1) leaves data1 the pool and
// data1_list the ships, only once; building (cmd 2) starts arg1
// constructions in the pool's create_id (6), charges gold and cubes and adds
// the UR exchange's points (exchange_count 2 each); without picking, it
// refuses.
func TestEngine_Pray_Operation(t *testing.T) {
	const act = 30909
	old, existed := activityConfigs[act]
	if !existed || old.Type != activityTypeBuildPray {
		t.Fatalf("30909: %+v, the client says type 55", old)
	}
	activityConfigs[act] = activityConfig{ID: act, Type: activityTypeBuildPray, ConfigData: old.ConfigData, Time: gamedata.Window{Always: true}}
	defer func() { activityConfigs[act] = old }()
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	inTx(t, game, c.ID, func(tx *Tx) error {
		if err := tx.AddItem(ItemWisdomCube, 100); err != nil {
			return err
		}
		return tx.AddResource(ResourceGold, 100000)
	})
	request := func(cmd, arg1, arg2, arg3 uint32) *protobuf.SC_11203 {
		client := fakeClient(c.ID)
		if err := game.handleActivityOperation(client, &protobuf.CS_11202{ActivityId: proto.Uint32(act), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(arg1), Arg2: proto.Uint32(arg2), Arg3: proto.Uint32(arg3)}); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_11203](t, client, 11203)
	}
	if r := request(2, 1, 0, 0); r.GetResult() == 0 {
		t.Error("built without picking")
	}
	if r := request(1, 3, 105171, 107061); r.GetResult() != 0 {
		t.Fatalf("choosing: result %d", r.GetResult())
	}
	state, err := activityState(t.Context(), game.DB.Queries, c.ID, activityConfigs[act])
	if err != nil {
		t.Fatal(err)
	}
	if state.Data1 != 3 || len(state.Data1List) != 2 || state.Data1List[0] != 105171 || state.Data1List[1] != 107061 {
		t.Errorf("state: data1 %d data1_list %v", state.Data1, state.Data1List)
	}
	if r := request(1, 2, 103141, 103241); r.GetResult() == 0 {
		t.Error("picked twice")
	}
	before, err := buildPoints(t.Context(), game.DB.Queries, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	r := request(2, 2, 0, 0)
	if r.GetResult() != 0 || len(r.GetBuild()) != 2 || r.GetBuild()[0].GetBuildId() != 6 {
		t.Fatalf("building: result %d build %v (2, in pool 6)", r.GetResult(), r.GetBuild())
	}
	if after, _ := buildPoints(t.Context(), game.DB.Queries, c.ID); after != before+4 {
		t.Errorf("the UR exchange's points: %d -> %d, expected +4", before, after)
	}
}
