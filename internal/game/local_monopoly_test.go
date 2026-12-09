//go:build !core

package game

// The local_monopoly.go layer.

import (
	"context"
	"slices"
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestLocal_Monopoly_Layer: with monopoly.json the roll comes out even from 1
// to 6, an r13 gold cell has one of its three gold events, event 701's drop
// gives its story's 100 gold and r02's first lap gives the start's gold, the
// Dyna Wing furniture and 150 Arclight Crystal; off, the board does not roll
// and the cells have no events.
func TestLocal_Monopoly_Layer(t *testing.T) {
	t.Run("on", func(t *testing.T) {
		views := map[uint32]bool{}
		for range 600 {
			roll, ok := localMonopolyRoll()
			if !ok || roll < 1 || roll > 6 {
				t.Fatalf("roll %d %v", roll, ok)
			}
			views[roll] = true
		}
		if len(views) != 6 {
			t.Errorf("in 600 rolls %v came out", views)
		}
		for range 50 {
			if e := localMonopolyEvent(9, "icon_2"); !slices.Contains([]uint32{701, 702, 703}, e) {
				t.Fatalf("r13 gold cell: event %d", e)
			}
		}
		if e := localMonopolyEvent(9, "icon_0"); e != 0 {
			t.Errorf("r13's start has event %d", e)
		}
		if d := localMonopolyDrops(910553); len(d) != 1 || d[0].GetType() != dropTypeResource || d[0].GetId() != 1 || d[0].GetNumber() != 100 {
			t.Errorf("drop 910553 (event 701, 'You received 100 Coins!'): %v", d)
		}
		lap := localMonopolyStart(5, 1)
		want := []*protobuf.DROPINFO{dropInfo(1, 1, 100), dropInfo(5, 84180, 1), dropInfo(1, 359, 150)}
		if len(lap) != len(want) {
			t.Fatalf("lap 1 of r02: %v", lap)
		}
		for i := range want {
			if lap[i].GetType() != want[i].GetType() || lap[i].GetId() != want[i].GetId() || lap[i].GetNumber() != want[i].GetNumber() {
				t.Errorf("r02's lap 1: %v, expected %v", lap, want)
				break
			}
		}
	})
	t.Run("off", func(t *testing.T) {
		if !inProcessApart(t, map[string]*string{"monopoly.json": text(`{"enabled": false, "roll": [1, 6]}`)}) {
			return
		}
		if _, ok := localMonopolyRoll(); ok {
			t.Error("rolled while off")
		}
		if e := localMonopolyEvent(9, "icon_2"); e != 0 {
			t.Errorf("off, the cell has event %d", e)
		}
		const act = 51111
		openBoard(t, act)
		game := newGame(t)
		c := newTestCommander(t, game.DB, dayShop)
		if r := operateBoard(t, game, c.ID, act, 1, 0); r.GetResult() == 0 {
			t.Error("the board rolled with the layer off")
		}
	})
}

// TestEngine_Monopoly_Board: r13's board (51111, config 9) end to end: a new
// commander's state (cell 1, lap 1, the lists the page indexes), picking a
// ship (only once until the three are picked), rolling (1 to 6, one roll
// less), walking and activating the cell's event, the lap 3 reward (2000
// gold, sum_lap_reward_show) and without rolls.
func TestEngine_Monopoly_Board(t *testing.T) {
	const act = 51111
	config := openBoard(t, act)
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)

	list, err := game.activityList(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	var info *protobuf.ACTIVITYINFO
	for _, a := range list.GetActivityList() {
		if a.GetId() == act {
			info = a
		}
	}
	if info == nil {
		t.Fatal("51111 is not in SC_11200")
	}
	if info.GetData2() != 1 || !slices.Equal(info.GetData1List(), []uint32{0, 0, 1, 0, 0, 0}) || len(info.GetData2List()) != 3 || info.GetData1() != uint32(config.Time.Start.Unix()) {
		t.Errorf("new commander: data1 %d data2 %d data1_list %v data2_list %v", info.GetData1(), info.GetData2(), info.GetData1List(), info.GetData2List())
	}

	if r := operateBoard(t, game, c.ID, act, 6, 99999); r.GetResult() == 0 {
		t.Error("picked a ship that is not the board's")
	}
	if r := operateBoard(t, game, c.ID, act, 6, 10720); r.GetResult() != 0 {
		t.Fatalf("choosing 10720: result %d", r.GetResult())
	}
	if r := operateBoard(t, game, c.ID, act, 6, 10720); r.GetResult() == 0 {
		t.Error("picked 10720 again without having picked the three")
	}
	s := boardOf(t, game, c.ID, config)
	if s.Data1List[monopolyShip] != 10720 || !slices.Equal(s.picked, []uint32{10720}) {
		t.Errorf("after choosing: data1_list %v data3_list %v", s.Data1List, s.picked)
	}

	if r := operateBoard(t, game, c.ID, act, 2, 0); r.GetResult() == 0 {
		t.Error("walked without rolling")
	}
	roll := operateBoard(t, game, c.ID, act, 1, 0)
	if roll.GetResult() != 0 || len(roll.GetNumber()) < 1 || roll.GetNumber()[0] < 1 || roll.GetNumber()[0] > 6 {
		t.Fatalf("rolling: result %d number %v", roll.GetResult(), roll.GetNumber())
	}
	step := roll.GetNumber()[0]
	if r := operateBoard(t, game, c.ID, act, 1, 0); r.GetResult() == 0 {
		t.Error("rolled again with steps pending")
	}
	move := operateBoard(t, game, c.ID, act, 2, 0)
	number := move.GetNumber()
	if move.GetResult() != 0 || len(number) != 2+int(step) || number[0] != 0 || number[len(number)-1] != 1+step {
		t.Fatalf("walking %d: result %d number %v ([0, event, 2..%d])", step, move.GetResult(), number, 1+step)
	}
	tables, _ := monopolyTables()
	icon := tables.cells[7000+1+step].Icon
	if event := number[1]; !slices.Contains(monopolyLayer().Boards["9"].Cells[icon], event) {
		t.Errorf("cell %d (%s) has event %d, which the layer does not give it", 1+step, icon, event)
	}
	s = boardOf(t, game, c.ID, config)
	if s.Data2 != 1+step || s.Data3 != 0 || s.Data4 != number[1] || s.Data1List[monopolyUsedRolls] != 1 {
		t.Errorf("after walking: data2 %d data3 %d data4 %d data1_list %v", s.Data2, s.Data3, s.Data4, s.Data1List)
	}
	event := tables.events[s.Data4]
	activate := operateBoard(t, game, c.ID, act, 3, 0)
	if activate.GetResult() != 0 {
		t.Fatalf("activating event %d: result %d", s.Data4, activate.GetResult())
	}
	if want := localMonopolyDrops(event.Drop); !proto.Equal(&protobuf.SC_11203{AwardList: want}, &protobuf.SC_11203{AwardList: activate.GetAwardList()}) {
		if name, _ := event.effect(); name == "" {
			t.Errorf("event %d (drop %d): rewards %v, the layer gives %v", s.Data4, event.Drop, activate.GetAwardList(), want)
		}
	}

	// lap 3 claimed through the page (gameset MONOPOLY_AWARD_LIST)
	inTx(t, game, c.ID, func(tx *Tx) error {
		s := boardOf(t, game, c.ID, config)
		s.Data3, s.Data4, s.Data1List[monopolyLaps] = 0, 0, 4
		return tx.saveMonopoly(config, s)
	})
	if r := operateBoard(t, game, c.ID, act, 9, 6); r.GetResult() == 0 {
		t.Error("claimed lap 6 with 3 laps")
	}
	lap := operateBoard(t, game, c.ID, act, 9, 3)
	if lap.GetResult() != 0 || len(lap.GetAwardList()) != 1 || lap.GetAwardList()[0].GetType() != dropTypeResource || lap.GetAwardList()[0].GetNumber() != 2000 {
		t.Errorf("lap 3: result %d rewards %v (2000 gold)", lap.GetResult(), lap.GetAwardList())
	}
	if r := operateBoard(t, game, c.ID, act, 9, 3); r.GetResult() == 0 {
		t.Error("claimed lap 3 twice")
	}

	// without rolls
	inTx(t, game, c.ID, func(tx *Tx) error {
		s := boardOf(t, game, c.ID, config)
		s.Data1List[monopolyUsedRolls] = 100
		return tx.saveMonopoly(config, s)
	})
	if r := operateBoard(t, game, c.ID, act, 1, 0); r.GetResult() == 0 {
		t.Error("rolled without rolls")
	}
}
