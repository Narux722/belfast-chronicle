package game

// The Luxury Bay Mall (type 140).

import (
	"context"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestOracle_Mall_Floor: a floor's rank is MallUtil.GetFloorRank (copied) on
// the attributes with floor_target's base and cap, and its profit
// floor_basic_profit × activity_mall_profit_factor's factor: floor 1 at
// level 1 (base 100, the first attribute's target 30).
func TestOracle_Mall_Floor(t *testing.T) {
	tables, err := mallTables()
	if err != nil {
		t.Fatal(err)
	}
	client := func(cur, base float64) uint32 {
		v := cur / base
		if v <= 0 {
			return mallRankClose
		}
		if v >= 1.5 {
			return mallRankS
		}
		if v >= 1 && v < 1.5 {
			return mallRankA
		}
		return mallRankB
	}
	floor := tables.floors[1]
	for _, tc := range []struct {
		attrs    [][]uint32
		rank    uint32
		income uint32
	}{
		{nil, mallRankClose, 0},
		{[][]uint32{{20, 50, 50}}, mallRankB, 80},
		{[][]uint32{{31, 0, 0}}, mallRankA, 100},
		{[][]uint32{{30, 0, 0}, {15, 0, 0}}, mallRankS, 120},
	} {
		cur := 0.0
		for _, a := range tc.attrs {
			cur += float64(a[0])
		}
		if got, want := mallFloorRank(floor, 1, tc.attrs), client(cur, 30); got != want || got != tc.rank {
			t.Errorf("%v: rank %d, the client says %d (expected %d)", tc.attrs, got, want, tc.rank)
		}
		if got := tables.floorIncome(floor, 1, tc.attrs); got != tc.income {
			t.Errorf("%v: profit %d, expected %d", tc.attrs, got, tc.income)
		}
	}
}

// operateTestMall sends a CS_11202 to the Mall.
func operateTestMall(t *testing.T, game *Game, commanderID uint32, req *protobuf.CS_11202) *protobuf.SC_11203 {
	t.Helper()
	req.ActivityId = proto.Uint32(50602)
	client := fakeClient(commanderID)
	if err := game.handleActivityOperation(client, req); err != nil {
		t.Fatal(err)
	}
	return firstOne[*protobuf.SC_11203](t, client, 11203)
}

func mallOf(t *testing.T, game *Game, commanderID uint32, config activityConfig) mallState {
	t.Helper()
	lists, err := activityKeyValues(context.Background(), game.DB.Queries, commanderID)
	if err != nil {
		t.Fatal(err)
	}
	tables, err := mallTables()
	if err != nil {
		t.Fatal(err)
	}
	return mallStateOf(config, lists[config.ID], tables)
}

// TestEngine_Mall: a new commander has config_data[3]'s six Manjuu; their
// attributes come out within their ranges (cmd 8: drawn by the extension
// point, which the test sets here to the minimum); the staff go to the open
// floors (cmd 7); a round gives the floor's profit in award_list (the Mall's
// gold) and three rounds raise it to level 2; a request asks for its staff
// and attributes, takes cost_time and gives its rewards, with an id of its
// own for each Manjuu; the gold goes to the PT page (cmd 4); the stories,
// only of the levels reached.
func TestEngine_Mall(t *testing.T) {
	official(t)
	withVariable(t, &mallStaffAttrsExt, func(ranges [][]uint32) ([]uint32, bool) {
		attrs := make([]uint32, len(ranges))
		for i, r := range ranges {
			if len(r) == 2 {
				attrs[i] = r[0]
			}
		}
		return attrs, true
	})
	const act = 50602
	old, existed := activityConfigs[act]
	if !existed || old.Type != activityTypeMall {
		t.Fatalf("50602: %+v, the client says type 140", old)
	}
	config := old
	config.Time = gamedata.Window{Start: startOfDay(time.Now()).Add(-day), End: time.Now().Add(30 * day)}
	activityConfigs[act] = config
	defer func() { activityConfigs[act] = old }()
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)

	list, err := game.activityList(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	for _, info := range list.GetActivityList() {
		if info.GetId() == act {
			m := info.GetMall()
			if m == nil || m.GetLevel() != 1 || len(m.GetEmployeeList()) != 6 || m.GetEmployeeList()[0].GetTid() != 65982 || len(m.GetFloorList()) != 1 {
				t.Fatalf("SC_11200 mall: %v (level 1, config_data[3]'s 6 Manjuu, floor 1)", m)
			}
		}
	}

	tables, _ := mallTables()
	data := operateTestMall(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(8), Arg1: proto.Uint32(1)})
	if data.GetResult() != 0 || len(data.GetNumber()) != 6 {
		t.Fatalf("attributes of Manjuu 1: result %d number %v", data.GetResult(), data.GetNumber())
	}
	for i, rank := range tables.staff[65982].Attr {
		if v := data.GetNumber()[2*i+1]; v < rank[0] || v > rank[1] {
			t.Errorf("attribute %d: %d out of %v", i+1, v, rank)
		}
	}
	if r := operateTestMall(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(8), Arg1: proto.Uint32(99)}); r.GetResult() == 0 {
		t.Error("gave attributes to a Manjuu that does not exist")
	}

	// fixed attributes for the counts
	s := mallOf(t, game, c.ID, config)
	for id := uint32(1); id <= 4; id++ {
		s.attrs[id] = []uint32{25, 25, 25}
	}
	s.attrs[5], s.attrs[6] = []uint32{50, 0, 0}, []uint32{10, 10, 10}
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.saveMall(config, s) })
	if r := operateTestMall(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(7), ArgList: []uint32{1, 1, 2}}); r.GetResult() == 0 {
		t.Error("placed the same Manjuu twice")
	}
	if r := operateTestMall(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(7), ArgList: []uint32{1, 2}}); r.GetResult() == 0 {
		t.Error("accepted a list that does not fill floor 1")
	}
	if r := operateTestMall(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(7), ArgList: []uint32{1, 2, 0}}); r.GetResult() != 0 {
		t.Fatalf("floor 1's staff: result %d", r.GetResult())
	}
	// 50 against 30: S, 120 per round
	for round := 1; round <= 3; round++ {
		r := operateTestMall(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(3)})
		if r.GetResult() != 0 || len(r.GetNumber()) != 5 || r.GetNumber()[1] != 120 || len(r.GetAwardList()) != 1 || r.GetAwardList()[0].GetId() != 65890 {
			t.Fatalf("round %d: result %d number %v rewards %v", round, r.GetResult(), r.GetNumber(), r.GetAwardList())
		}
		if want := uint32(1 + round/3); r.GetNumber()[0] != want {
			t.Errorf("round %d: level %d, expected %d", round, r.GetNumber()[0], want)
		}
	}
	if s := mallOf(t, game, c.ID, config); s.fields[mallFieldGold] != 360 || s.fields[mallFieldRound] != 3 || s.level() != 2 {
		t.Errorf("after 3 rounds: gold %d round %d level %d (360, 3, 2)", s.fields[mallFieldGold], s.fields[mallFieldRound], s.level())
	}

	// request 1: two Manjuu with 40 of the first attribute (25 + 25)
	if r := operateTestMall(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(1), Arg1: proto.Uint32(1), ArgList: []uint32{1, 3}}); r.GetResult() == 0 {
		t.Error("started a request with a Manjuu that is on a floor")
	}
	// 5 alone reaches the attribute's 40, but the request asks for two
	if r := operateTestMall(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(1), Arg1: proto.Uint32(1), ArgList: []uint32{5}}); r.GetResult() == 0 {
		t.Error("started a request with fewer staff")
	}
	// two free ones, but 10 + 25 do not reach 40
	if r := operateTestMall(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(1), Arg1: proto.Uint32(1), ArgList: []uint32{6, 4}}); r.GetResult() == 0 {
		t.Error("started a request without the attributes")
	}
	if r := operateTestMall(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(1), Arg1: proto.Uint32(1), ArgList: []uint32{3, 4}}); r.GetResult() != 0 {
		t.Fatalf("starting request 1: result %d", r.GetResult())
	}
	if r := operateTestMall(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(2), Arg1: proto.Uint32(1)}); r.GetResult() == 0 {
		t.Error("finished the request before cost_time")
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, act, mallFields, mallFieldOrderStart, uint32(time.Now().Add(-time.Minute).Unix()))
	})
	end := operateTestMall(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(2), Arg1: proto.Uint32(1)})
	if end.GetResult() != 0 || len(end.GetAwardList()) != 3 || end.GetAwardList()[1].GetNumber() != 7 || end.GetAwardList()[2].GetNumber() != 8 {
		t.Fatalf("finishing request 1: result %d rewards %v (gold and two Manjuu with ids 7 and 8)", end.GetResult(), end.GetAwardList())
	}
	if s := mallOf(t, game, c.ID, config); s.staff[7] != 65891 || s.staff[8] != 65892 || !slices.Equal(s.done, []uint32{1}) || s.fields[mallFieldGold] != 660 {
		t.Errorf("after the request: Manjuu 7 %d 8 %d done %v gold %d (65891, 65892, [1], 660)", s.staff[7], s.staff[8], s.done, s.fields[mallFieldGold])
	}

	invert := operateTestMall(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(4), Arg1: proto.Uint32(100)})
	if invert.GetResult() != 0 || len(invert.GetAwardList()) != 1 || invert.GetAwardList()[0].GetId() != 680 || invert.GetAwardList()[0].GetNumber() != 100 {
		t.Errorf("investing 100: result %d rewards %v (100 of resource 680)", invert.GetResult(), invert.GetAwardList())
	}
	if r := operateTestMall(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(4), Arg1: proto.Uint32(100000)}); r.GetResult() == 0 {
		t.Error("invested more gold than there is")
	}

	if r := operateTestMall(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(6), Arg1: proto.Uint32(201)}); r.GetResult() != 0 {
		t.Errorf("story 201 (level 1): result %d", r.GetResult())
	}
	if r := operateTestMall(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(6), Arg1: proto.Uint32(201)}); r.GetResult() == 0 {
		t.Error("played story 201 twice")
	}
	if r := operateTestMall(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(6), Arg1: proto.Uint32(301)}); r.GetResult() == 0 {
		t.Error("played story 301 (level 3) at level 2")
	}

	// the PT page (50604) open today: its target 7 opens on day 2; with 3000
	// (target 6) within the gold's reach, there are no more rounds
	oldPt := activityConfigs[50604]
	pt := oldPt
	pt.Time = gamedata.Window{Start: startOfDay(time.Now()), End: time.Now().Add(30 * day)}
	activityConfigs[50604] = pt
	defer func() { activityConfigs[50604] = oldPt }()
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, act, mallFields, mallFieldGold, 5000)
	})
	if r := operateTestMall(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(3)}); r.GetResult() == 0 {
		t.Error("ran a round with the last open target within reach")
	}
}

// TestEngine_Mall_RepeatedManjuu: a Manjuu that arrives with a number
// already used (a mission that pays it with count 1) takes a new one and does
// not overwrite config_data[3]'s Manjuu 1.
func TestEngine_Mall_RepeatedManjuu(t *testing.T) {
	const act = 50602
	old := activityConfigs[act]
	config := old
	config.Time = gamedata.Window{Always: true}
	activityConfigs[act] = config
	defer func() { activityConfigs[act] = old }()
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops(configDrops([][]uint32{{dropTypeVItem, 65891, 1}}))
	})
	if s := mallOf(t, game, c.ID, config); s.staff[1] != 65982 || s.staff[7] != 65891 {
		t.Errorf("Manjuu 1 %d y 7 %d (65982 y 65891)", s.staff[1], s.staff[7])
	}
}
