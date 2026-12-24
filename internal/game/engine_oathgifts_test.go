package game

import (
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// oathShips are ships of seven characters.
var oathShips = []uint32{101171, 201211, 301051, 401231, 102051, 202011, 107061}

// giveLoved gives a ship ready for her Oath, with the ring for it, and returns her id.
func giveLoved(t *testing.T, game *Game, commander, template uint32) uint32 {
	t.Helper()
	rings, err := ringConversion()
	if err != nil {
		t.Fatal(err)
	}
	var id uint32
	inTx(t, game, commander, func(tx *Tx) error {
		ship, err := tx.AddShip(template)
		if err != nil {
			return err
		}
		id = ship.GetId()
		if err := tx.AddItem(rings[0], 1); err != nil {
			return err
		}
		return tx.UpdateShipBattleState(tx.ctx, db.UpdateShipBattleStateParams{Level: 100, Intimacy: maxIntimacy, Energy: 100, ID: ship.GetId(), CommanderID: commander})
	})
	return id
}

func swear(t *testing.T, game *Game, commander, ship uint32) {
	t.Helper()
	client := fakeClient(commander)
	if err := game.handlePropose(client, &protobuf.CS_12032{ShipId: proto.Uint32(ship)}); err != nil {
		t.Fatal(err)
	}
	if reply := firstOne[*protobuf.SC_12033](t, client, 12033); reply.GetResult() != 0 {
		t.Fatalf("the Oath of %d: result %d", ship, reply.GetResult())
	}
}

// TestEngine_Oath_AkashisFurniture: the third, fifth and seventh character oathed bring
// Akashi's mail with its furniture there and then, once each; another copy of a character
// oathed before doesn't count. They never came.
func TestEngine_Oath_AkashisFurniture(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	want := []db.Drops{}
	for i, template := range oathShips {
		swear(t, game, c.ID, giveLoved(t, game, c.ID, template))
		if i == 1 {
			swear(t, game, c.ID, giveLoved(t, game, c.ID, template)) // the same character
		}
		switch i + 1 {
		case 3:
			want = append(want, db.Drops{{dropTypeFurniture, 12102, 1}})
		case 5:
			want = append(want, db.Drops{{dropTypeFurniture, 12103, 1}})
		case 7:
			want = append(want, db.Drops{{dropTypeFurniture, 12002, 1}})
		}
		if _, presents := akashiMails(t, game, c.ID); !slices.EqualFunc(presents, want, func(a, b db.Drops) bool { return slices.Equal(a, b) }) {
			t.Fatalf("after %d characters: %v, want %v", i+1, presents, want)
		}
	}
	if err := game.oathGiftsLogin(t.Context(), c.ID); err != nil {
		t.Fatal(err)
	}
	if _, presents := akashiMails(t, game, c.ID); len(presents) != 3 {
		t.Errorf("they came again at login: %v", presents)
	}
}

// TestEngine_Oath_GiftsOwed: whoever made the Oaths before the gifts were sent gets them at
// the next login, once.
func TestEngine_Oath_GiftsOwed(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	for _, template := range oathShips[:5] {
		ship := giveLoved(t, game, c.ID, template)
		inTx(t, game, c.ID, func(tx *Tx) error {
			if err := tx.ProposeShip(tx.ctx, db.ProposeShipParams{Propose: 1, ID: ship, CommanderID: c.ID}); err != nil {
				return err
			}
			row, err := tx.commanderShip(ship)
			if err != nil {
				return err
			}
			_, err = tx.raiseArchive(row)
			return err
		})
	}
	for range 2 {
		if err := game.oathGiftsLogin(t.Context(), c.ID); err != nil {
			t.Fatal(err)
		}
	}
	if _, presents := akashiMails(t, game, c.ID); len(presents) != 2 {
		t.Errorf("five characters oathed: %v, want the first two gifts once", presents)
	}
}
