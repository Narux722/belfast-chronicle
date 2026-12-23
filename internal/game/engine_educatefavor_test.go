package game

import (
	"context"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Educate_FavorExp: each of TB's favor levels takes the favor_exp of
// the level left, as EducateChar:UpgradeFavor does in the client, and keeps the
// rest; under it the level-up is refused.
func TestEngine_Educate_FavorExp(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()
	client := fakeClient(c.ID)
	const extra = 30
	for level := uint32(1); level < educateTB.FavorLevel; level++ {
		need := educateTB.FavorExp[level-1]
		for exp, want := range map[uint32][2]uint32{need + extra: {level + 1, extra}, need - 1: {level, need - 1}} {
			state := newEducateGame(nil)
			state.FavorLv, state.FavorExp = level, exp
			if err := saveEducate(ctx, game.DB.Queries, c.ID, state); err != nil {
				t.Fatal(err)
			}
			if err := game.handleEducateUpgradeFavor(client, &protobuf.CS_27006{}); err != nil {
				t.Fatal(err)
			}
			got, err := loadEducate(ctx, game.DB.Queries, c.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got.FavorLv != want[0] || got.FavorExp != want[1] {
				t.Errorf("level %d with %d exp: level %d with %d, expected %d with %d", level, exp, got.FavorLv, got.FavorExp, want[0], want[1])
			}
		}
	}
}
