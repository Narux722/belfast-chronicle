//go:build !core

package game

// The local_npcloans.go layer.

import (
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestLocal_NPC_DropConverts: with npc_loans.json, a drop of the same ship
// makes the loaned one one's own and gives no other copy, and the prize is
// answered as the client's unlock of that ship (DROP_TYPE_OPERATION), which
// also enters it in its Archive: a SC_12010 left it out, and marked as lent,
// until the next login. Off, it gives a second copy and the loaned one stays
// loaned.
func TestLocal_NPC_DropConverts(t *testing.T) {
	tc := func(t *testing.T, converts bool) {
		loanOfTest(t)
		game := newGame(t)
		c := newTestCommander(t, game.DB, dayShop)
		_, ship := loan(t, game, c.ID)
		drops := configDrops([][]uint32{{dropTypeShip, 305171, 1}})
		tx, _ := inTx(t, game, c.ID, func(tx *Tx) error { return tx.grantDrops(drops) })
		answered := [3]uint32{drops[0].GetType(), drops[0].GetId(), drops[0].GetNumber()}
		ships := shipsOf(t, game, c.ID, 305171)
		if converts {
			if len(ships) != 1 || npcLoanOf(c.ID, ship.GetId()) != 0 || len(tx.pushesAfterReply) != 0 || len(tx.newShips) != 0 {
				t.Errorf("on: ships %d, mark %d, notices %d, new ships %d (one, without a mark, and nothing besides the prize)", len(ships), npcLoanOf(c.ID, ship.GetId()), len(tx.pushesAfterReply), len(tx.newShips))
			}
			if want := [3]uint32{10, 3, ship.GetId()}; answered != want {
				t.Errorf("on: the prize is answered as %v, the client's unlock of the lent ship is %v", answered, want)
			}
			// owned, it enters the Archive
			if _, this := groupArchived(t, game, c.ID, shipGroup(305171)); !this {
				t.Error("on: the ship is owned now and its group did not enter the Archive")
			}
			return
		}
		if want := [3]uint32{dropTypeShip, 305171, 1}; answered != want {
			t.Errorf("off: the prize is answered as %v, not %v", answered, want)
		}
		if len(ships) != 2 || npcLoanOf(c.ID, ship.GetId()) != 50832 {
			t.Errorf("off: ships %d, mark %d (two, the loaned one stays marked)", len(ships), npcLoanOf(c.ID, ship.GetId()))
		}
		// the second copy is owned: the group enters the Archive through it
		if _, this := groupArchived(t, game, c.ID, shipGroup(305171)); !this {
			t.Error("off: the owned copy did not enter the Archive")
		}
	}
	t.Run("on", func(t *testing.T) { tc(t, true) })
	t.Run("several copies", func(t *testing.T) {
		loanOfTest(t)
		game := newGame(t)
		c := newTestCommander(t, game.DB, dayShop)
		_, ship := loan(t, game, c.ID)
		// two in one prize: two ordinary copies, and the loan goes on
		drops := configDrops([][]uint32{{dropTypeShip, 305171, 2}})
		inTx(t, game, c.ID, func(tx *Tx) error { return tx.grantDrops(drops) })
		if n := len(shipsOf(t, game, c.ID, 305171)); n != 3 || npcLoanOf(c.ID, ship.GetId()) != 50832 || drops[0].GetType() != dropTypeShip || drops[0].GetNumber() != 2 {
			t.Errorf("a prize of two copies: %d ships, mark %d, answered %v; the lent one and two copies were expected", n, npcLoanOf(c.ID, ship.GetId()), drops[0])
		}
		// one and one: the first unlocks the lent ship, the second is a copy
		drops = append(configDrops([][]uint32{{dropTypeShip, 305171, 1}}), configDrops([][]uint32{{dropTypeShip, 305171, 1}})...)
		tx, _ := inTx(t, game, c.ID, func(tx *Tx) error { return tx.grantDrops(drops) })
		if n := len(shipsOf(t, game, c.ID, 305171)); n != 4 || npcLoanOf(c.ID, ship.GetId()) != 0 || len(tx.newShips) != 1 {
			t.Errorf("one and one: %d ships, mark %d, %d new; the lent one unlocked and one new copy were expected", n, npcLoanOf(c.ID, ship.GetId()), len(tx.newShips))
		}
		// a mail's drops are merged once given: the ship an operation names isn't an amount
		merged := mergeDrops([]*protobuf.DROPINFO{dropInfo(10, 3, 7), dropInfo(10, 3, 9)})
		if len(merged) != 2 || merged[0].GetNumber() != 7 || merged[1].GetNumber() != 9 {
			t.Errorf("two unlocked ships merged into %v", merged)
		}
	})
	t.Run("off", func(t *testing.T) {
		if !inProcessApart(t, map[string]*string{"npc_loans.json": text(`{"enabled": false}`)}) {
			return
		}
		tc(t, false)
	})
}
