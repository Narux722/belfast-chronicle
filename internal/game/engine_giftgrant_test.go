package game

// The Private Quarters gifts outside their shop: the back-office grants them
// and a mail can attach them, as the client takes them (Drop.AddItemCase,
// DROP_TYPE_DORM3D_GIFT).

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// giftsOwned are how many of a gift a commander has to give.
func giftsOwned(t *testing.T, game *Game, commanderID, gift uint32) uint32 {
	t.Helper()
	rows, err := game.DB.ListApartmentGifts(context.Background(), commanderID)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.GiftID == gift {
			return row.Number
		}
	}
	return 0
}

// TestEngine_Gifts_GrantedAndMailed: every gift of the table can be granted
// and attached to a mail, they add up, and an id that isn't one is refused.
func TestEngine_Gifts_GrantedAndMailed(t *testing.T) {
	const bouquet = 1021002 // Romantic's Bouquet, any shipgirl takes it
	game := newGame(t)
	cmd := newTestCommander(t, game.DB, time.Now()).ID
	if len(dorm3dGifts) == 0 {
		t.Fatal("no gift in dorm3d_gift")
	}
	for id := range dorm3dGifts {
		if !Storable(dropTypeDorm3dGift, id) {
			t.Errorf("gift %d can't be granted", id)
		}
	}

	grant := func(id, count uint32) error {
		_, err := game.Grant(context.Background(), cmd, []*protobuf.DROPINFO{{Type: proto.Uint32(dropTypeDorm3dGift), Id: proto.Uint32(id), Number: proto.Uint32(count)}})
		return err
	}
	if err := grant(bouquet, 5); err != nil {
		t.Fatal(err)
	}
	if got := giftsOwned(t, game, cmd, bouquet); got != 5 {
		t.Fatalf("%d bouquets after granting 5", got)
	}
	if err := grant(9, 1); err == nil {
		t.Error("an id that isn't a gift was granted")
	}

	mail := mailWith(t, game, cmd, "gifts", [3]uint32{dropTypeDorm3dGift, bouquet, 3})
	if reply := operateMail(t, game, cmd, mailCmdAttachment, mail); reply.GetResult() != 0 || len(reply.GetDropList()) != 1 {
		t.Fatalf("claim: result %d, drops %v", reply.GetResult(), reply.GetDropList())
	}
	if got := giftsOwned(t, game, cmd, bouquet); got != 8 {
		t.Errorf("%d bouquets after a mail of 3; want 8", got)
	}
}
