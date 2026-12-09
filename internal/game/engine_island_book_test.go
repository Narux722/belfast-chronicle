package game

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Island_BookOfFish: a fish the island caught
// (fish_sys.fish_weight) can be unlocked in the book, as the client marks it
// on loading (IslandBookAgency.InitFishTypeData) and on finishing fishing;
// before, the server also asked for the book's condition and refused it.
func TestEngine_Island_BookOfFish(t *testing.T) {
	var bookID, fishID uint32
	for id, entry := range islandBook {
		if entry.Type == islandBookFish && entry.UnlockID != 0 && (bookID == 0 || id < bookID) {
			bookID, fishID = id, entry.UnlockID
		}
	}
	if bookID == 0 {
		t.Skip("the island's book has no fish")
	}
	ctx := context.Background()
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	tx := newTx(ctx, game.DB.Queries, c.ID)
	state, err := tx.island()
	if err != nil {
		t.Fatal(err)
	}
	if state.private().FishSys == nil {
		state.private().FishSys = &protobuf.PB_FISH_SYS{}
	}
	state.private().FishSys.FishWeight = append(state.private().FishSys.FishWeight, &protobuf.PB_FISH_WEIGHT{FishId: proto.Uint32(fishID), MinWeight: proto.Uint32(100), MaxWeight: proto.Uint32(100), GoldState: proto.Uint32(0)})
	if err := saveIsland(ctx, game.DB.Queries, state); err != nil {
		t.Fatal(err)
	}
	unlock := func(id uint32) uint32 {
		t.Helper()
		client := fakeClient(c.ID)
		if err := game.handleIslandBookUnlock(client, &protobuf.CS_21343{BookIds: []uint32{id}}); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_21344](t, client, 21344).GetResult()
	}
	if r := unlock(bookID); r != 0 {
		t.Errorf("caught fish %d (book %d): result %d", fishID, bookID, r)
	}
	if r := unlock(bookID); r == 0 {
		t.Error("the same fish was unlocked twice")
	}
}
