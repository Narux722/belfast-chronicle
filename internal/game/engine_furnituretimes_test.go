package game

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Dorm_CommemorativeFurnitureKeepsItsDay: a medal tells at the login
// when it was got (FURNITUREINFO's get_time), and getting another one doesn't
// change it. A common piece tells nothing.
func TestEngine_Dorm_CommemorativeFurnitureKeepsItsDay(t *testing.T) {
	const medal, common = 106, 1 // Iron Blood Medal; the first of the table
	if furnitures[medal].GetTimeNote != 1 || furnitures[common].GetTimeNote == 1 {
		t.Fatalf("is_get_time_note: %d for %d and %d for %d", furnitures[medal].GetTimeNote, medal, furnitures[common].GetTimeNote, common)
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	give := func(id uint32) {
		t.Helper()
		inTx(t, game, c.ID, func(tx *Tx) error {
			return tx.grantDrops([]*protobuf.DROPINFO{{Type: proto.Uint32(dropTypeFurniture), Id: proto.Uint32(id), Number: proto.Uint32(1)}})
		})
	}
	told := func(id uint32) uint32 {
		t.Helper()
		dorm, err := game.dorm(context.Background(), game.DB.Queries, c, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, one := range dorm.GetFurnitureIdList() {
			if one.GetId() == id {
				return one.GetGetTime()
			}
		}
		t.Fatalf("furniture %d isn't in SC_19001", id)
		return 0
	}
	before := uint32(time.Now().Unix())
	give(medal)
	give(common)
	got := told(medal)
	if after := uint32(time.Now().Unix()); got < before || got > after {
		t.Fatalf("the medal was got at %d, SC_19001 says %d", before, got)
	}
	if other := told(common); other != 0 {
		t.Errorf("a common piece has a time: %d", other)
	}
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.noteFurnitureTime(medal, time.Now().Add(48*time.Hour)) })
	give(medal)
	if again := told(medal); again != got {
		t.Errorf("another medal moved its day from %d to %d", got, again)
	}
}
