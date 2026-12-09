//go:build !core

package game

// The local_npcloans.go layer.

import "testing"

// TestLocal_NPC_DropConverts: with npc_loans.json, a drop of the same ship
// makes the loaned one one's own and gives no other copy (and notifies
// SC_12010); off, it gives a second copy and the loaned one stays loaned.
func TestLocal_NPC_DropConverts(t *testing.T) {
	tc := func(t *testing.T, converts bool) {
		loanOfTest(t)
		game := newGame(t)
		c := newTestCommander(t, game.DB, dayShop)
		_, ship := loan(t, game, c.ID)
		tx, _ := inTx(t, game, c.ID, func(tx *Tx) error {
			return tx.grantDrops(configDrops([][]uint32{{dropTypeShip, 305171, 1}}))
		})
		ships := shipsOf(t, game, c.ID, 305171)
		if converts {
			if len(ships) != 1 || npcLoanOf(c.ID, ship.GetId()) != 0 || len(tx.pushesAfterReply) != 1 {
				t.Errorf("on: ships %d, mark %d, notices %d (one, without a mark, SC_12010)", len(ships), npcLoanOf(c.ID, ship.GetId()), len(tx.pushesAfterReply))
			}
			// owned, it enters the Archive
			if _, this := groupArchived(t, game, c.ID, shipGroup(305171)); !this {
				t.Error("on: the ship is owned now and its group did not enter the Archive")
			}
			return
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
	t.Run("off", func(t *testing.T) {
		if !inProcessApart(t, map[string]*string{"npc_loans.json": text(`{"enabled": false}`)}) {
			return
		}
		tc(t, false)
	})
}
