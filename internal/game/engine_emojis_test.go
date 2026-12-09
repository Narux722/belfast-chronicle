package game

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestEngine_EmojisWon: a given chat sticker (drop 17) stays and SC_11602
// lists it, together with those of an owned skin (ship_skin_reward 701111:
// stickers 33 and 34); the same twice is not repeated.
func TestEngine_EmojisWon(t *testing.T) {
	if got := skinEmojis()[701111]; !slices.Equal(got, []uint32{33, 34}) {
		t.Fatalf("ship_skin_reward 701111: %v", got)
	}
	store := newBase(t)
	commander := newTestCommander(t, store, time.Now())
	ctx := context.Background()
	tx := newTx(ctx, store.Queries, commander.ID)
	drop := func() []*protobuf.DROPINFO {
		return []*protobuf.DROPINFO{{Type: proto.Uint32(dropTypeEmoji), Id: proto.Uint32(247), Number: proto.Uint32(1)}}
	}
	for range 2 {
		if err := tx.grantDrops(drop()); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.AddSkin(701111); err != nil {
		t.Fatal(err)
	}
	got, err := earnedEmojis(ctx, store.Queries, commander.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []uint32{33, 34, 247}) {
		t.Errorf("emojis won: %v", got)
	}
}
