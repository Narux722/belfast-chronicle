package game

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Exercise_NoSurplusExp: an exercise gives a ship at its max level
// no EXP, though the ship keeps the surplus of its sorties for its Cognitive
// Awakening, and one that reaches that level with it drops the rest [client:
// BattleGateDuel, addShipsExp(..., false); wiki CN 演习, wiki JP 認識覚醒]. A
// ship under it gains as always.
func TestEngine_Exercise_NoSurplusExp(t *testing.T) {
	game := newGame(t)
	ctx := context.Background()
	c := newTestCommander(t, game.DB, time.Now())
	for range 6 {
		newTestCommander(t, game.DB, time.Now())
	}
	const template = 101174 // Laffey, fully limit broken: she keeps the surplus
	if leveling := shipLevelings[template]; !leveling.accumulate || leveling.ur {
		t.Fatalf("template %d: %+v", template, leveling)
	}
	// level, EXP into it, max level; what an exercise leaves
	cases := []struct {
		name            string
		level, exp, top uint32
		keeps           bool
	}{
		{"at the cap", 100, 50000, 100, true},
		{"about to reach it", 99, shipLevelExp[98] - 1, 100, false},
		{"under it", 50, 0, 100, false},
	}
	ids := make([]uint32, len(cases))
	inTx(t, game, c.ID, func(tx *Tx) error {
		for i, tc := range cases {
			info, err := tx.AddShip(template)
			if err != nil {
				return err
			}
			ids[i] = info.GetId()
			if err := tx.UpdateShipGrowth(tx.ctx, db.UpdateShipGrowthParams{TemplateID: template, Level: tc.level, Exp: tc.exp, MaxLevel: tc.top, ID: ids[i], CommanderID: c.ID}); err != nil {
				return err
			}
		}
		return nil
	})
	client := fakeClient(c.ID)
	if err := game.handleSeasonInfo(client, &protobuf.CS_18001{Type: proto.Uint32(0)}); err != nil {
		t.Fatal(err)
	}
	rivals := firstOne[*protobuf.SC_18002](t, client, 18002).GetTargetList()
	if len(rivals) == 0 {
		t.Fatal("no rivals")
	}
	stats := make([]*protobuf.STATISTICSINFO, len(ids))
	for i, id := range ids {
		stats[i] = &protobuf.STATISTICSINFO{ShipId: proto.Uint32(id), HpRest: proto.Uint32(10000)}
	}
	client = fakeClient(c.ID)
	if err := game.finishDuel(client, &protobuf.CS_40003{System: proto.Uint32(systemDuel), Data: rivals[0].Id, Score: proto.Uint32(scoreS), Statistics: stats}); err != nil {
		t.Fatal(err)
	}
	reply := firstOne[*protobuf.SC_40004](t, client, 40004)
	if reply.GetResult() != 0 || len(reply.GetShipExpList()) != len(ids) {
		t.Fatalf("the exercise is answered %d with %d ships", reply.GetResult(), len(reply.GetShipExpList()))
	}
	for i, tc := range cases {
		ship, err := game.DB.GetShip(ctx, db.GetShipParams{ID: ids[i], CommanderID: c.ID})
		if err != nil {
			t.Fatal(err)
		}
		gained := reply.GetShipExpList()[i].GetExp()
		if gained == 0 {
			t.Errorf("%s: the reply gives no EXP", tc.name)
		}
		switch {
		case tc.keeps:
			if ship.Level != tc.level || ship.Exp != tc.exp {
				t.Errorf("%s: Lv.%d with %d EXP, it had %d and %d", tc.name, ship.Level, ship.Exp, tc.level, tc.exp)
			}
		case tc.level+1 == tc.top:
			if ship.Level != tc.top || ship.Exp != 0 {
				t.Errorf("%s: Lv.%d with %d EXP, Lv.%d with none was expected", tc.name, ship.Level, ship.Exp, tc.top)
			}
		default:
			if ship.Level == tc.level && ship.Exp != tc.exp+gained {
				t.Errorf("%s: %d EXP after gaining %d", tc.name, ship.Exp, gained)
			}
		}
	}
}
