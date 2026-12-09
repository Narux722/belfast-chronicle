package game

// Oracles and tests of the submarine's hunting range and the unlimited support.

import (
	"context"
	"strconv"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestOracle_Map_RadioOfHunt: for each ship with hunting_range in the
// client's table, the level of a ship without skills or gear is
// huntingrange_level up to #hunting_range (getHuntingLv, getMaxHuntingLv),
// and the range at each level is row 1 plus rows 2 to that level
// (Ship:getHuntingRange).
func TestOracle_Map_RadioOfHunt(t *testing.T) {
	table := tableClient(t, "ship_data_statistics")
	checked := 0
	for _, id := range numericKeys(table) {
		row := table[strconv.Itoa(id)].(map[string]any)
		rows := listLua(row["hunting_range"])
		if len(rows) == 0 {
			continue
		}
		ship := db.Ship{TemplateID: uint32(id)}
		base, _ := row["huntingrange_level"].(float64)
		if got, want := shipHuntingLv(ship, nil, make([]uint32, shipEquipSlots), 1), min(int(base), len(rows)); got != want {
			t.Errorf("%d: hunting level %d, the client %d", id, got, want)
		}
		center := cellPos(10, 10)
		for level := 1; level <= len(rows); level++ {
			want := map[[2]int]bool{}
			for i := 1; i <= level; i++ {
				for _, pair := range listLua(rows[i-1]) {
					p := listLua(pair)
					want[[2]int{10 + int(p[0].(float64)), 10 + int(p[1].(float64))}] = true
				}
			}
			got := huntingRange(ship, level, center)
			if len(got) != len(want) {
				t.Errorf("%d level %d: %d cells, the client %d", id, level, len(got), len(want))
				continue
			}
			for c := range want {
				if !got[c] {
					t.Errorf("%d level %d: %v is missing", id, level, c)
				}
			}
		}
		checked++
	}
	if checked < 50 {
		t.Errorf("only %d ships with a hunting range", checked)
	}
}

// TestEngine_Map_SupportWithoutLimit: if the submarine supported a battle
// outside its range (from its start_pos), writeBack spends an "Unlimited
// support" (10) from its fleet (ship_strategy_list); inside the range, or
// with a cat in the submarine fleet (its hunting skills are not in the
// engine's data), it does not.
func TestEngine_Map_SupportWithoutLimit(t *testing.T) {
	sub, _ := shipWithStrategy(t, strategyCallSubOutOfRange)
	game := newGame(t)
	c := newTestCommander(t, game.DB, date(2026, 12, 2, 12, 0))
	var fleet []uint32
	var submarine uint32
	inTx(t, game, c.ID, func(tx *Tx) error {
		ship, err := tx.AddShip(101171)
		if err != nil {
			return err
		}
		fleet = append(fleet, ship.GetId())
		if ship, err = tx.AddShip(sub); err != nil {
			return err
		}
		submarine = ship.GetId()
		return tx.AddResource(ResourceOil, 5000)
	})
	client := fakeClient(c.ID)
	if err := game.handleTracking13101(client, &protobuf.CS_13101{Id: proto.Uint32(304), Fleet: &protobuf.FLEET_INFO{
		Id:            proto.Uint32(1),
		MainTeam:      []*protobuf.TEAM_INFO{{Id: proto.Uint32(1), ShipList: fleet}},
		SubmarineTeam: []*protobuf.TEAM_INFO{{Id: proto.Uint32(11), ShipList: []uint32{submarine}}},
	}}); err != nil {
		t.Fatal(err)
	}
	if r := firstOne[*protobuf.SC_13102](t, client, 13102); r.GetResult() != 0 {
		t.Fatalf("sortie: %d", r.GetResult())
	}
	ctx := context.Background()
	session, _ := loadChapter(ctx, game.DB.Queries, c.ID)
	subGroup := session.info.GetSubmarineGroupList()[0]
	ships, err := shipsByID(ctx, game.DB.Queries, c.ID, []uint32{submarine})
	if err != nil {
		t.Fatal(err)
	}
	aiding := map[uint32]db.Ship{submarine: ships[submarine]}
	used := func() uint32 { return strategyList(subGroup.GetShipStrategyList())[strategyCallSubOutOfRange] }

	inside := subGroup.GetStartPos()
	if err := game.useUnrestrictedSupport(ctx, c.ID, session, inside, aiding); err != nil {
		t.Fatal(err)
	}
	if used() != 0 {
		t.Errorf("inside the range the unlimited support was spent")
	}
	far := cellPos(inside.GetRow()+20, inside.GetColumn()+20)
	if err := game.useUnrestrictedSupport(ctx, c.ID, session, far, aiding); err != nil {
		t.Fatal(err)
	}
	if used() != 1 {
		t.Errorf("outside the range: %d used, the client spends 1", used())
	}
	subGroup.CommanderList = []*protobuf.COMMANDERSINFO{{Id: proto.Uint32(1), Pos: proto.Uint32(1)}}
	if err := game.useUnrestrictedSupport(ctx, c.ID, session, far, aiding); err != nil {
		t.Fatal(err)
	}
	if used() != 1 {
		t.Errorf("with a cat: %d used (its range cannot be known)", used())
	}
}
