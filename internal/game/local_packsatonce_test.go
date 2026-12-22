//go:build !core

package game

import (
	"context"
	"slices"
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestLocal_FreePacks_LevelByMail: the level boost pack brings its level in the
// mail, as the item the client raises the commander with when it claims it.
func TestLocal_FreePacks_LevelByMail(t *testing.T) {
	withShop(t, nil)
	tested := 0
	for id, pack := range payPacks {
		i := slices.IndexFunc(pack.Drops, func(drop [3]uint32) bool { return packageLevels()[drop[1]] != 0 })
		if i < 0 {
			continue
		}
		tested++
		if pack.Drops[i][0] != dropTypeVItem {
			t.Errorf("%d: its level comes as a drop of type %d", id, pack.Drops[i][0])
		}
		target := packageLevels()[pack.Drops[i][1]]
		game := newGame(t)
		c := newTestCommander(t, game.DB, dayShop)
		level := func() uint32 {
			row, err := game.DB.GetCommander(context.Background(), c.ID)
			if err != nil {
				t.Fatal(err)
			}
			return row.Level
		}
		before := level()
		buy(t, game, c.ID, id)
		if level() != before {
			t.Errorf("%d: the level went up behind the client's back", id)
		}
		reply := operateMail(t, game, c.ID, mailCmdAttachment)
		told := slices.ContainsFunc(reply.GetDropList(), func(drop *protobuf.DROPINFO) bool {
			return drop.GetType() == dropTypeVItem && packageLevels()[drop.GetId()] == target
		})
		if !told || level() != target {
			t.Errorf("%d: claimed, told %v and level %d, not %d", id, told, level(), target)
		}
	}
	if tested == 0 {
		t.Fatal("no pack raises the commander's level")
	}
}
