package game

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestMotor_EmojisGanados: un sticker de chat dado (drop 17) queda y
// SC_11602 lo lista, junto con los de una skin que se tiene
// (ship_skin_reward 701111: los stickers 33 y 34); dos veces el mismo no se
// repite.
func TestMotor_EmojisGanados(t *testing.T) {
	if got := skinEmojis()[701111]; !slices.Equal(got, []uint32{33, 34}) {
		t.Fatalf("ship_skin_reward 701111: %v", got)
	}
	store := nuevaBase(t)
	commander := nuevoComandante(t, store, time.Now())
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
		t.Errorf("emojis ganados: %v", got)
	}
}
