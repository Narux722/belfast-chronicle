package game

import (
	"context"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestMotor_StickersEnElAlbum: un sticker dado (el ítem virtual 65501,
// "Sticker: Rumey", album_config {2, 571101}) queda guardado, le llega al
// cliente como su medalla (tipo 33) y el login lo lista en
// SC_11003.activity_medals; los 204 stickers del cliente se reconocen.
func TestMotor_StickersEnElAlbum(t *testing.T) {
	if got := len(stickerMedals()); got < 200 || len(stickerGroups()) != got {
		t.Fatalf("stickers reconocidos: %d (grupos %d)", got, len(stickerGroups()))
	}
	if stickerMedals()[65501] != 571101 {
		t.Fatalf("65501 -> %d", stickerMedals()[65501])
	}
	store := nuevaBase(t)
	commander := nuevoComandante(t, store, time.Now())
	ctx := context.Background()
	tx := newTx(ctx, store.Queries, commander.ID)
	drop := &protobuf.DROPINFO{Type: proto.Uint32(dropTypeVItem), Id: proto.Uint32(65501), Number: proto.Uint32(1)}
	if err := tx.grantDrops([]*protobuf.DROPINFO{drop}); err != nil {
		t.Fatal(err)
	}
	if drop.GetType() != dropTypeActivityMedal || drop.GetId() != 571101 {
		t.Errorf("el cliente recibe %d/%d, se esperaba la medalla 33/571101", drop.GetType(), drop.GetId())
	}
	list, err := activityMedals(ctx, store.Queries, commander.ID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].GetKey() != 571101 || list[0].GetValue() == 0 {
		t.Errorf("activity_medals: %v", list)
	}
}
