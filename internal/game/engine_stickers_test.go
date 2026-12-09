package game

import (
	"context"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestEngine_StickersInAlbum: a given sticker (virtual item 65501, "Sticker:
// Rumey", album_config {2, 571101}) stays saved, reaches the client as its
// medal (type 33) and the login lists it in SC_11003.activity_medals; the
// client's 204 stickers are recognized.
func TestEngine_StickersInAlbum(t *testing.T) {
	if got := len(stickerMedals()); got < 200 || len(stickerGroups()) != got {
		t.Fatalf("stickers recognized: %d (groups %d)", got, len(stickerGroups()))
	}
	if stickerMedals()[65501] != 571101 {
		t.Fatalf("65501 -> %d", stickerMedals()[65501])
	}
	store := newBase(t)
	commander := newTestCommander(t, store, time.Now())
	ctx := context.Background()
	tx := newTx(ctx, store.Queries, commander.ID)
	drop := &protobuf.DROPINFO{Type: proto.Uint32(dropTypeVItem), Id: proto.Uint32(65501), Number: proto.Uint32(1)}
	if err := tx.grantDrops([]*protobuf.DROPINFO{drop}); err != nil {
		t.Fatal(err)
	}
	if drop.GetType() != dropTypeActivityMedal || drop.GetId() != 571101 {
		t.Errorf("the client receives %d/%d, medal 33/571101 was expected", drop.GetType(), drop.GetId())
	}
	list, err := activityMedals(ctx, store.Queries, commander.ID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].GetKey() != 571101 || list[0].GetValue() == 0 {
		t.Errorf("activity_medals: %v", list)
	}
}
