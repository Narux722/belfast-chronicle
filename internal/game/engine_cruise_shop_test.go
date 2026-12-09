package game

import (
	"context"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// The cruise shop (cruiseshop.go): the ship and gear skins of previous
// passes, for gems, bought with CS_16001.

// rowOfCruise is a row of that genre open on the given date.
func rowOfCruise(t *testing.T, genero string, now time.Time) uint32 {
	t.Helper()
	var ids []uint32
	for id, goods := range shopTemplate {
		if goods.Genre == genero && goods.Time.Open(now) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		t.Skipf("the tables have no %s rows open on %s", genero, now.Format(time.DateOnly))
	}
	slices.Sort(ids)
	return ids[0]
}

func buyInCruise(t *testing.T, game *Game, commander, id uint32) *protobuf.SC_16002 {
	t.Helper()
	client := fakeClient(commander)
	if err := game.handleShopping(client, &protobuf.CS_16001{Id: proto.Uint32(id), Number: proto.Uint32(1)}); err != nil {
		t.Fatal(err)
	}
	return firstOne[*protobuf.SC_16002](t, client, 16002)
}

// TestEngine_CruiseShop_ShipSkin: the row is bought with its gems, the skin
// arrives in drop_list (ShoppingCommand adds it from there) and stays
// forever; with the skin already in the wardrobe it is not sold again.
func TestEngine_CruiseShop_ShipSkin(t *testing.T) {
	now := time.Now()
	id := rowOfCruise(t, genreCruiseSkin, now)
	goods := shopTemplate[id]
	game := newGame(t)
	c := newTestCommander(t, game.DB, now)
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddResource(ResourceGem, 5000) })

	answer := buyInCruise(t, game, c.ID, id)
	if answer.GetResult() != 0 {
		t.Fatalf("result %d", answer.GetResult())
	}
	if d := answer.GetDropList(); len(d) != 1 || d[0].GetType() != dropTypeSkin || d[0].GetId() != goods.target {
		t.Fatalf("drop_list %v, wanted skin %d (type %d)", d, goods.target, dropTypeSkin)
	}
	skins, err := ownedSkins(context.Background(), game.DB.Queries, c.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	if end, ok := skins[goods.target]; !ok || end != 0 {
		t.Fatalf("skin %d did not stay forever (%v, end %d)", goods.target, ok, end)
	}
	// with the skin, the row is no longer sold and does not charge again
	if r := buyInCruise(t, game, c.ID, id).GetResult(); r == 0 {
		t.Fatal("the second purchase of the same skin had to be refused")
	}
}

// TestEngine_CruiseShop_GearSkin: it is sold one at a time, arrives in
// drop_list and goes into the gear skins box; the gear skins' group stops at
// its cap (group_limit) even if they are different rows.
func TestEngine_CruiseShop_GearSkin(t *testing.T) {
	now := time.Now()
	first := rowOfCruise(t, genreCruiseGearSkin, now)
	goods := shopTemplate[first]
	if goods.Group == 0 || goods.GroupLimit == 0 {
		t.Skip("the row has no group with a cap")
	}
	var rows []uint32
	for id, other := range shopTemplate {
		if other.Genre == genreCruiseGearSkin && other.Group == goods.Group && other.Time.Open(now) {
			rows = append(rows, id)
		}
	}
	slices.Sort(rows)
	if uint32(len(rows)) <= goods.GroupLimit {
		t.Skipf("more than %d rows of group %d are needed", goods.GroupLimit, goods.Group)
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, now)
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddResource(ResourceGem, 5000) })

	for i := uint32(0); i < goods.GroupLimit; i++ {
		row := shopTemplate[rows[i]]
		answer := buyInCruise(t, game, c.ID, rows[i])
		if answer.GetResult() != 0 {
			t.Fatalf("purchase %d (row %d): result %d", i+1, rows[i], answer.GetResult())
		}
		if d := answer.GetDropList(); len(d) != 1 || d[0].GetType() != dropTypeEquipSkin || d[0].GetId() != row.target || d[0].GetNumber() != 1 {
			t.Fatalf("row %d: drop_list %v, wanted gear skin %d", rows[i], d, row.target)
		}
	}
	box, err := game.DB.ListEquipSkins(context.Background(), c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if uint32(len(box)) != goods.GroupLimit {
		t.Fatalf("there are %d gear skins in the box, wanted %d", len(box), goods.GroupLimit)
	}
	// the group's cap: the next row, never bought, is refused
	if r := buyInCruise(t, game, c.ID, rows[goods.GroupLimit]).GetResult(); r == 0 {
		t.Fatalf("the group's purchase %d had to be refused (cap %d)", goods.GroupLimit+1, goods.GroupLimit)
	}
	// and more than one at a time is not sold
	client := fakeClient(c.ID)
	if err := game.handleShopping(client, &protobuf.CS_16001{Id: proto.Uint32(first), Number: proto.Uint32(2)}); err != nil {
		t.Fatal(err)
	}
	if r := firstOne[*protobuf.SC_16002](t, client, 16002).GetResult(); r == 0 {
		t.Fatal("two at once had to be refused")
	}
}
