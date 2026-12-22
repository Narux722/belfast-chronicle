//go:build !core

package game

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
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

// TestLocal_FreePacks_Skin: the skin of a pack is the commander's with the
// purchase the client is told of, which adds it itself, and doesn't wait in a
// mail too. A pack that comes another way tells of no purchase, which the
// client would count and the server doesn't: the skin is in its mail.
func TestLocal_FreePacks_Skin(t *testing.T) {
	config, err := extraPacks()
	if err != nil {
		t.Fatal(err)
	}
	tested, asked := 0, 0
	for id, pack := range payPacks {
		i := slices.IndexFunc(pack.Drops, func(drop [3]uint32) bool { return drop[0] == dropTypeSkin })
		if i < 0 {
			continue
		}
		tested++
		skin := pack.Drops[i][1]
		has := func(game *Game, commanderID uint32) bool {
			t.Helper()
			owned, err := ownedSkins(context.Background(), game.DB.Queries, commanderID, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			end, ok := owned[skin]
			return ok && end == 0
		}

		withShop(t, &shopSchemeState{rows: map[uint32]payRow{id: {LimitType: 2, LimitArg: 1}}, pay: []uint32{id}})
		game := newGame(t)
		c := newTestCommander(t, game.DB, dayShop)
		before := mailbox(t, game, c.ID)
		_, sent := buy(t, game, c.ID, id)
		if _, told := find[*protobuf.SC_11503](sent, 11503); !told || !has(game, c.ID) || mailbox(t, game, c.ID) != before {
			t.Errorf("%d, sold by the shop: told %v, the skin %v, %d mails more", id, told, has(game, c.ID), mailbox(t, game, c.ID)-before)
		}
		if _, sent = buy(t, game, c.ID, id); len(sent) != 1 || mailbox(t, game, c.ID) != before {
			t.Errorf("%d: bought again past its limit: sent %v", id, sent)
		}

		withShop(t, nil)
		ways := map[string]func(game *Game, commanderID uint32) bool{"without the shop": func(game *Game, commanderID uint32) bool {
			_, sent := buy(t, game, commanderID, id)
			_, told := find[*protobuf.SC_11503](sent, 11503)
			return told
		}}
		if slices.Contains(config.Pay, id) {
			asked++
			ways["asked for in the chat"] = func(game *Game, commanderID uint32) bool {
				tx, _ := inTx(t, game, commanderID, func(tx *Tx) error {
					_, err := tx.claimExtraPack(id)
					return err
				})
				return slices.ContainsFunc(tx.pushes, func(push proto.Message) bool {
					_, ok := push.(*protobuf.SC_11503)
					return ok
				})
			}
		}
		for name, get := range ways {
			game := newGame(t)
			c := newTestCommander(t, game.DB, dayShop)
			for range 2 { // as many times as one likes, as before
				before := mailbox(t, game, c.ID)
				if get(game, c.ID) || mailbox(t, game, c.ID) != before+1 {
					t.Errorf("%d, %s: told of a purchase, or without its mail", id, name)
				}
			}
			if has(game, c.ID) {
				t.Errorf("%d, %s: the skin is there before its mail is claimed", id, name)
			}
			reply := operateMail(t, game, c.ID, mailCmdAttachment)
			if !has(game, c.ID) || !slices.ContainsFunc(reply.GetDropList(), func(drop *protobuf.DROPINFO) bool { return drop.GetType() == dropTypeSkin && drop.GetId() == skin }) {
				t.Errorf("%d, %s: claimed: %v", id, name, reply)
			}
		}
	}
	if tested == 0 || asked == 0 {
		t.Fatalf("%d packs with a skin tested, %d of them in the chat", tested, asked)
	}
}
