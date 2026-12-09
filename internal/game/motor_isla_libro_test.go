package game

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestMotor_Isla_LibroDePeces: un pez que la isla pescó (fish_sys.fish_weight)
// se puede desbloquear en el libro, como el cliente lo marca al cargar
// (IslandBookAgency.InitFishTypeData) y al terminar de pescar; antes el
// servidor pedía además la condición del libro y lo rechazaba.
func TestMotor_Isla_LibroDePeces(t *testing.T) {
	var bookID, fishID uint32
	for id, entry := range islandBook {
		if entry.Type == islandBookFish && entry.UnlockID != 0 && (bookID == 0 || id < bookID) {
			bookID, fishID = id, entry.UnlockID
		}
	}
	if bookID == 0 {
		t.Skip("el libro de la isla no tiene peces")
	}
	ctx := context.Background()
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, time.Now())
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
	desbloquear := func(id uint32) uint32 {
		t.Helper()
		client := clienteFalso(c.ID)
		if err := game.handleIslandBookUnlock(client, &protobuf.CS_21343{BookIds: []uint32{id}}); err != nil {
			t.Fatal(err)
		}
		return primero[*protobuf.SC_21344](t, client, 21344).GetResult()
	}
	if r := desbloquear(bookID); r != 0 {
		t.Errorf("el pez %d pescado (libro %d): result %d", fishID, bookID, r)
	}
	if r := desbloquear(bookID); r == 0 {
		t.Error("el mismo pez se desbloqueó dos veces")
	}
}
