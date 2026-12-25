package game

import (
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_NianBeast: the beast of 30306 takes the attacks of the days that have come,
// gives a die and a Red Envelope for every five, the nine always, and Fu Shun once.
func TestEngine_NianBeast(t *testing.T) {
	const act, die = 30306, 59763
	game := newGame(t)
	attack := func(c uint32) *protobuf.SC_11203 {
		return operate(t, game, c, &protobuf.CS_11202{ActivityId: proto.Uint32(act), Cmd: proto.Uint32(1)})
	}
	beast := nianBeasts()[2]
	if beast.HP != 65 || beast.Daily != 5 || beast.FirstExtra != 5 {
		t.Fatalf("the beast: %+v", beast)
	}
	first := newTestCommander(t, game.DB, time.Now())
	config := openedDaysAgo(t, act, activityTypeNianBeast, 0)
	for n := 1; n <= 10; n++ {
		if r := attack(first.ID); r.GetResult() != 0 {
			t.Fatalf("attack %d of the first day: result %d", n, r.GetResult())
		}
	}
	if attack(first.ID).GetResult() == 0 {
		t.Error("an eleventh attack on the first day")
	}
	openedDaysAgo(t, act, activityTypeNianBeast, 20)
	for range 5 {
		c := newTestCommander(t, game.DB, time.Now())
		dice, ships, taken := uint32(0), uint32(0), uint32(0)
		for n := 1; taken < beast.HP; n++ {
			r := attack(c.ID)
			if r.GetResult() != 0 || len(r.GetNumber()) != 1 {
				t.Fatalf("attack %d: result %d, %v", n, r.GetResult(), r.GetNumber())
			}
			if harm := r.GetNumber()[0] - taken; harm < beast.MinHarm || harm > beast.MaxHarm {
				t.Fatalf("attack %d takes %d", n, harm)
			}
			taken = r.GetNumber()[0]
			got := dropsOf(r.GetAwardList())
			if (got[[2]uint32{dropTypeVItem, die}] == 1) != (n%5 == 0 && n <= 45) {
				t.Errorf("attack %d gives %v", n, got)
			}
			dice += got[[2]uint32{dropTypeVItem, die}]
			ships += got[[2]uint32{dropTypeShip, nianShip}]
		}
		if dice != 9 || ships != 1 {
			t.Errorf("the beast gave %d dice and %d ships", dice, ships)
		}
		if attack(c.ID).GetResult() == 0 {
			t.Error("an attack on a beast that is down")
		}
		if state := stateOf(t, game, c.ID, config); state.Data1 != 1 {
			t.Errorf("with the beast down: %+v", state)
		}
	}
}

// TestEngine_Dodgem: The Warrior's Special Training (30259) gives one Proof of Veterancy
// for each day that has come, only for a battle passed, and The Warrior's Prowess with
// the seven, once.
func TestEngine_Dodgem(t *testing.T) {
	const act, prowess = 30259, 59762
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	config := openedDaysAgo(t, act, activityTypeDodgem, 1)
	ask := func(cmd, arg1, arg2 uint32) *protobuf.SC_11203 {
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(act), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(arg1), Arg2: proto.Uint32(arg2)})
	}
	if r := ask(1, 2, 900); !slices.Equal(r.GetNumber(), []uint32{0, 0}) {
		t.Errorf("a battle not passed leaves %v to take", r.GetNumber())
	}
	round := func(want uint32) {
		t.Helper()
		if r := ask(1, scoreS, 500); !slices.Equal(r.GetNumber(), []uint32{want, 0}) {
			t.Errorf("a battle passed leaves %v to take, want %d", r.GetNumber(), want)
		}
		if want == 0 {
			return
		}
		before := stateOf(t, game, c.ID, config).Data2
		if r := ask(2, 0, 0); r.GetResult() != 0 || !slices.Equal(r.GetNumber(), []uint32{before + 1, 0, 1}) {
			t.Errorf("the prize of the day: result %d, %v", r.GetResult(), r.GetNumber())
		}
	}
	round(1)
	round(1)
	round(0) // two days have come
	if ask(3, 0, 0).GetResult() == 0 {
		t.Error("the last prize with two")
	}
	openedDaysAgo(t, act, activityTypeDodgem, 30)
	for range 5 {
		round(1)
	}
	round(0)
	if got := dropsOf(ask(3, 0, 0).GetAwardList()); got[[2]uint32{dropTypeItem, prowess}] != 1 {
		t.Errorf("the seven give %v", got)
	}
	if ask(3, 0, 0).GetResult() == 0 {
		t.Error("the last prize twice")
	}
	info := &protobuf.ACTIVITYINFO{}
	dodgemInfo(activityConfigs[act], stateOf(t, game, c.ID, config), info)
	if info.GetData1List()[0] != 900 || len(info.GetData2List()) != 2 || info.GetData1() == 0 {
		t.Errorf("the page reads %v", info)
	}
}

// TestEngine_BlackWhite: the boards of the Purification Virtual Space (30125) go in order
// and pay once.
func TestEngine_BlackWhite(t *testing.T) {
	const act = 30125
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	config := openTestActivity(t, act, activityTypeBlackWhite)
	board := func(id, score uint32) *protobuf.SC_11203 {
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(act), Cmd: proto.Uint32(1), Arg1: proto.Uint32(id), Arg2: proto.Uint32(score)})
	}
	if board(2, 10).GetResult() == 0 || board(6, 10).GetResult() == 0 {
		t.Error("a board before its turn, or one that isn't")
	}
	for id, kinds := range []int{2, 2, 2, 2, 0} {
		if r := board(uint32(id)+1, 10+uint32(id)); r.GetResult() != 0 || len(r.GetAwardList()) != kinds {
			t.Errorf("board %d: result %d, %v", id+1, r.GetResult(), r.GetAwardList())
		}
	}
	if r := board(2, 30); r.GetResult() != 0 || len(r.GetAwardList()) != 0 {
		t.Errorf("a board again: result %d, %v", r.GetResult(), r.GetAwardList())
	}
	if state := stateOf(t, game, c.ID, config); !slices.Equal(state.Data1List, []uint32{1, 2, 3, 4, 5}) {
		t.Errorf("the boards done: %v", state.Data1List)
	}
	keyValues, err := activityKeyValues(t.Context(), game.DB.Queries, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	info := &protobuf.ACTIVITYINFO{}
	if blackWhiteInfo(stateOf(t, game, c.ID, config), info, keyValues[act]); !slices.Equal(info.GetData2List(), []uint32{10, 30, 12, 13, 14}) {
		t.Errorf("their scores: %v", info.GetData2List())
	}
}

// TestEngine_Expedition_BattleFoundTold: a cell with a battle comes with the whole
// activity behind the reply. The client keeps the last battle won once its prize
// is taken; with the next one on the same cell of another map it would ask for a
// prize it hasn't, and wait for good. The other cells need nothing.
func TestEngine_Expedition_BattleFoundTold(t *testing.T) {
	const act = 30712
	found := map[bool]int{}
	for range 40 { // two battles in 31 cells: a new page each time, until both kinds come
		game := newGame(t)
		c := newTestCommander(t, game.DB, time.Now())
		openedDaysAgo(t, act, activityTypeExpedition, 0)
		for cell := uint32(1); cell <= 35 && (found[true] == 0 || found[false] == 0); cell++ {
			client := fakeClient(c.ID)
			if err := game.handleActivityOperation(client, &protobuf.CS_11202{ActivityId: proto.Uint32(act), Cmd: proto.Uint32(1), Arg1: proto.Uint32(cell)}); err != nil {
				t.Fatal(err)
			}
			sent := sentPackets(t, client)
			reply := sentOf[*protobuf.SC_11203](t, sent)
			if reply.GetResult() != 0 {
				continue // not beside the ones open
			}
			battle := reply.GetNumber()[0]&expeditionCellBattle != 0
			found[battle]++
			ids := sentIDs(sent)
			if told := slices.Index(ids, 11201) > slices.Index(ids, 11203); told != battle {
				t.Fatalf("a battle %v: %v sent", battle, ids)
			}
			if battle {
				info := sentOf[*protobuf.SC_11201](t, sent).GetActivityInfo()
				if info.GetData4() != 0 || info.GetData2() != cell || info.GetData1List()[cell-1] != reply.GetNumber()[0] {
					t.Errorf("the activity told: %v", info)
				}
			}
			operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(act), Cmd: proto.Uint32(2), Arg1: proto.Uint32(cell)})
		}
		if found[true] > 0 && found[false] > 0 {
			return
		}
	}
	t.Fatalf("the cells found: %v", found)
}

// TestEngine_Expedition walks the seven maps of the Manjuu Chronicles (30712) with the
// points the seven days and the missions give, which are just the cells there are.
func TestEngine_Expedition(t *testing.T) {
	const act, point = 30712, 59179
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	config := openedDaysAgo(t, act, activityTypeExpedition, 0)
	ask := func(cmd, arg1, arg2 uint32) *protobuf.SC_11203 {
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(act), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(arg1), Arg2: proto.Uint32(arg2)})
	}
	page := func() *protobuf.ACTIVITYINFO {
		info := &protobuf.ACTIVITYINFO{}
		expeditionInfo(activityConfigs[act], stateOf(t, game, c.ID, config), info, time.Now())
		return info
	}
	if info := page(); info.GetData1() != 1 || info.GetData3() != 11 || len(info.GetData1List()) != 35 {
		t.Fatalf("the first day: %v", info)
	}
	openedDaysAgo(t, act, activityTypeExpedition, 30)
	if info := page(); info.GetData3() != 77 {
		t.Errorf("the seven days give %d points", info.GetData3())
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops([]*protobuf.DROPINFO{dropInfo(dropTypeVItem, point, 140)}) // 14 missions
	})
	kinds := map[uint32]int{}
	for level := uint32(1); level <= 7; level++ {
		battles := map[uint32]bool{}
		for step := range 31 {
			info := page()
			if info.GetData1() != level || info.GetData3() != 217-(level-1)*31-uint32(step) {
				t.Fatalf("map %d, step %d: the page is on %d with %d points", level, step, info.GetData1(), info.GetData3())
			}
			row := expeditionMaps()[level]
			cell := uint32(0)
			for at := uint32(1); at <= 35 && cell == 0; at++ {
				if info.GetData1List()[at-1] != 0 || !row.exists(at) {
					continue
				}
				if step == 0 {
					cell = at
				}
				for from, held := range info.GetData1List() {
					if held&expeditionCellGot != 0 && row.beside(at, uint32(from)+1) {
						cell = at
					}
				}
			}
			r := ask(1, cell, 0)
			if cell == 0 || r.GetResult() != 0 || len(r.GetNumber()) != 1 {
				t.Fatalf("map %d, cell %d: result %d, %v", level, cell, r.GetResult(), r.GetNumber())
			}
			held := r.GetNumber()[0]
			kinds[held&7]++
			if held&expeditionCellBattle != 0 {
				battles[held>>4] = true
				if ask(2, cell, 0).GetResult() == 0 {
					t.Error("the prize of a battle not fought")
				}
				if ask(3, scoreC, cell); page().GetData4() != 0 {
					t.Error("a battle lost counts")
				}
				if ask(3, scoreS, cell); page().GetData4() != cell {
					t.Error("a battle won doesn't count")
				}
			}
			r = ask(2, cell, 0)
			if r.GetResult() != 0 || len(r.GetAwardList()) != 1 || len(r.GetNumber()) != 2 || r.GetNumber()[0] != held|expeditionCellGot {
				t.Fatalf("map %d, the prize of %d: result %d, %v, %v", level, cell, r.GetResult(), r.GetNumber(), r.GetAwardList())
			}
			if (r.GetNumber()[1] != level) != (step == 30) {
				t.Errorf("map %d, step %d: the next map is %d", level, step, r.GetNumber()[1])
			}
			if step < 30 && ask(2, cell, 0).GetResult() == 0 {
				t.Error("a prize twice")
			}
		}
		if len(battles) != len(expeditionMaps()[level].Battles) {
			t.Errorf("map %d has the battles %v", level, battles)
		}
	}
	if kinds[1] != 167 || kinds[2] != 35 || kinds[4] != 15 {
		t.Errorf("the cells: %v", kinds)
	}
	if info := page(); info.GetData1() != 0 || info.GetData3() != 0 || ask(1, 1, 0).GetResult() == 0 {
		t.Errorf("with all explored: %v", info)
	}
	// a cell has to touch one explored
	row := expeditionMaps()[1]
	if !row.beside(8, 1) || !row.beside(1, 9) || row.beside(2, 8) || row.beside(1, 3) || row.beside(7, 8) {
		t.Error("which cells touch")
	}
}
