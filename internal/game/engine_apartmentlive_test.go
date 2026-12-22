package game

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Apartment_FirstGiftReachesTheClient: opening Sirius's room gives
// her level 1 gift, which the answer has no place for: SC_28000 brings it, with
// nothing else but the energy spent (its handler sets what it names).
func TestEngine_Apartment_FirstGiftReachesTheClient(t *testing.T) {
	official(t)
	const siriusRoom, bunnyPlushie = 1, 1021001
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	client := fakeClient(c.ID)
	if err := game.handleApartmentRoomUnlock(client, &protobuf.CS_28001{RoomId: proto.Uint32(siriusRoom)}); err != nil {
		t.Fatal(err)
	}
	if reply := firstOne[*protobuf.SC_28002](t, client, 28002); reply.GetResult() != 0 {
		t.Fatalf("room not opened: result %d", reply.GetResult())
	}
	told := firstOne[*protobuf.SC_28000](t, client, 28000)
	kept, err := game.DB.ListApartmentGifts(context.Background(), c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(kept) != 1 || kept[0].GiftID != bunnyPlushie || kept[0].Number != 1 {
		t.Fatalf("kept %v, want 1 of %d", kept, bunnyPlushie)
	}
	if gifts := told.GetGifts(); len(gifts) != 1 || gifts[0].GetGiftId() != bunnyPlushie || gifts[0].GetNumber() != 1 || told.GetDailyVigorMax() != 0 {
		t.Fatalf("told %v", told)
	}
	if len(told.GetShips())+len(told.GetRooms())+len(told.GetIns()) != 0 {
		t.Fatalf("more than the gift was sent: %v", told)
	}

	// asked again, and at the next login: still that one
	again := fakeClient(c.ID)
	if err := game.handleApartmentRoomUnlock(again, &protobuf.CS_28001{RoomId: proto.Uint32(siriusRoom)}); err != nil {
		t.Fatal(err)
	}
	if reply := firstOne[*protobuf.SC_28002](t, again, 28002); reply.GetResult() == 0 {
		t.Fatal("the room was opened twice")
	}
	if ids := idsSent(t, again); len(ids) != 1 {
		t.Fatalf("a refused room sent %v", ids)
	}
	login, err := apartmentLogin(context.Background(), game.DB.Queries, c.ID, serverNow())
	if err != nil {
		t.Fatal(err)
	}
	if gifts := login.GetGifts(); len(gifts) != 1 || gifts[0].GetGiftId() != bunnyPlushie || gifts[0].GetNumber() != 1 {
		t.Fatalf("at the next login: %v", gifts)
	}
}

// TestEngine_Apartment_EnergyBackAtMidnight: with the game open at midnight,
// the energy spent the day before comes back in the client too.
func TestEngine_Apartment_EnergyBackAtMidnight(t *testing.T) {
	official(t)
	game := newGame(t)
	now := time.Now()
	c := newTestCommander(t, game.DB, now)
	midnight := nextDay(now)

	rested := fakeClient(c.ID)
	if err := game.newDay(rested, midnight); err != nil {
		t.Fatal(err)
	}
	for _, id := range idsSent(t, rested) {
		if id == 28000 {
			t.Fatal("SC_28000 to who spent no energy")
		}
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		return (&apartmentState{commanderID: c.ID, vigorUsed: 3, day: uint32(startOfDay(now).Unix())}).saveVigor(tx)
	})
	client := fakeClient(c.ID)
	if err := game.newDay(client, midnight); err != nil {
		t.Fatal(err)
	}
	told := firstOne[*protobuf.SC_28000](t, client, 28000)
	state, err := loadApartment(context.Background(), game.DB.Queries, c.ID, midnight)
	if err != nil {
		t.Fatal(err)
	}
	if told.DailyVigorMax == nil || told.GetDailyVigorMax() != state.vigorUsed || state.vigorUsed != 0 {
		t.Fatalf("told %d spent, the server counts %d", told.GetDailyVigorMax(), state.vigorUsed)
	}
}
