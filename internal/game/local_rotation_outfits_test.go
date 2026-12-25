//go:build !core

package game

// The outfits of a rotation, as the server sells and rents them.

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// rentedOutfits are the rows for rent the shop has now: in time and with dates,
// what the game's page of limited outfits lists.
func rentedOutfits(now time.Time) []uint32 {
	var ids []uint32
	for id, goods := range shopTemplate {
		if goods.Genre == genreSkinShopTimeLimit && goods.Time.Open(now) && !goods.Time.Always {
			ids = append(ids, id)
		}
	}
	return ids
}

// rentWithItsVouchers claims a task of the rotation that gives rental vouchers
// and rents an outfit with one of them.
func rentWithItsVouchers(t *testing.T, task uint32, outfits int) {
	t.Helper()
	now := time.Now()
	rented := rentedOutfits(now)
	if len(rented) != outfits {
		t.Fatalf("%d outfits for rent (%d): %v", len(rented), outfits, rented)
	}
	for _, id := range rented {
		if _, known := shipSkins[shopTemplate[id].target]; !known {
			t.Errorf("%d rents the skin %d, which doesn't exist", id, shopTemplate[id].target)
		}
	}
	goods := shopTemplate[rented[0]]
	game := newGame(t)
	c := newTestCommander(t, game.DB, now)
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.grantDrops(configDrops(taskConfigs[task].awards)) })
	client := fakeClient(c.ID)
	if err := game.handleShopping(client, &protobuf.CS_16001{Id: proto.Uint32(rented[0]), Number: proto.Uint32(1)}); err != nil {
		t.Fatal(err)
	}
	if r := firstOne[*protobuf.SC_16002](t, client, 16002).GetResult(); r != 0 {
		t.Fatalf("renting %d with the vouchers of task %d: result %d", rented[0], task, r)
	}
	owned, err := ownedSkins(context.Background(), game.DB.Queries, c.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	if end := owned[goods.target]; end < now.Add(47*time.Hour).Unix() || end > now.Add(49*time.Hour).Unix() {
		t.Errorf("the outfit %d until %v", goods.target, time.Unix(end, 0))
	}
}

// TestLocal_Rotation_RentsOutfits_Current: "To You, My Hero" rents its six
// outfits, three from its start and three from December 24, with the vouchers of
// its two log-in tasks.
func TestLocal_Rotation_RentsOutfits_Current(t *testing.T) {
	if !withRotationActive(t, rotationWith(t, 51701)) {
		return
	}
	rentWithItsVouchers(t, 29215, 6)
	rentWithItsVouchers(t, 29216, 6)
}

// TestLocal_Rotation_SellsOutfits: the outfits of "To You, My Hero" have dates,
// the ones no event of the rotation came with have none, and both can be bought.
func TestLocal_Rotation_SellsOutfits(t *testing.T) {
	if !withRotationActive(t, rotationWith(t, 51701)) {
		return
	}
	now := time.Now()
	game := newGame(t)
	c := newTestCommander(t, game.DB, now)
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddResource(ResourceFreeGem, 50000) })
	buy := func(id uint32, always bool) {
		t.Helper()
		if goods := shopTemplate[id]; goods.Time.Always != always {
			t.Errorf("%d: always %t", id, goods.Time.Always)
		}
		client := fakeClient(c.ID)
		if err := game.handleShopping(client, &protobuf.CS_16001{Id: proto.Uint32(id), Number: proto.Uint32(1)}); err != nil {
			t.Fatal(err)
		}
		if r := firstOne[*protobuf.SC_16002](t, client, 16002).GetResult(); r != 0 {
			t.Errorf("buying %d: result %d", id, r)
		}
	}
	for id := uint32(71431); id <= 71437; id++ {
		buy(id, false)
	}
	buy(71430, true) // the event before's
	buy(70001, true)
}

// TestLocal_Rotation_RentsOutfits_Past: a rotation of the past rents the ones of
// its time, and the vouchers its events gave then are the ones the game counts
// now.
func TestLocal_Rotation_RentsOutfits_Past(t *testing.T) {
	if !withRotationActive(t, rotationWith(t, 5688)) {
		return
	}
	rentWithItsVouchers(t, 20894, 33) // the ones the client dates in its period
}
