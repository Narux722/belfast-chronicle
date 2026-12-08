//go:build !core

package game

// La capa local_npcloans.go.

import "testing"

// TestLocal_NPC_DropConvierte: con npc_loans.json,
// un drop de la misma nave hace propia la prestada y no da
// otra copia (y avisa SC_12010); apagada, da una segunda copia y la
// prestada sigue siéndolo.
func TestLocal_NPC_DropConvierte(t *testing.T) {
	caso := func(t *testing.T, convierte bool) {
		prestamoDePrueba(t)
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, diaTienda)
		_, nave := prestar(t, game, c.ID)
		tx, _ := enTx(t, game, c.ID, func(tx *Tx) error {
			return tx.grantDrops(configDrops([][]uint32{{dropTypeShip, 305171, 1}}))
		})
		ships := navesDe(t, game, c.ID, 305171)
		if convierte {
			if len(ships) != 1 || npcLoanOf(c.ID, nave.GetId()) != 0 || len(tx.pushesAfterReply) != 1 {
				t.Errorf("prendida: naves %d, marca %d, avisos %d (una, sin marca, SC_12010)", len(ships), npcLoanOf(c.ID, nave.GetId()), len(tx.pushesAfterReply))
			}
			// propia, entra al Archivo
			if _, esta := grupoArchivado(t, game, c.ID, shipGroup(305171)); !esta {
				t.Error("prendida: la nave ya es propia y su grupo no entró al Archivo")
			}
			return
		}
		if len(ships) != 2 || npcLoanOf(c.ID, nave.GetId()) != 50832 {
			t.Errorf("apagada: naves %d, marca %d (dos, la prestada sigue marcada)", len(ships), npcLoanOf(c.ID, nave.GetId()))
		}
		// la segunda copia es propia: el grupo entra al Archivo por ella
		if _, esta := grupoArchivado(t, game, c.ID, shipGroup(305171)); !esta {
			t.Error("apagada: la copia propia no entró al Archivo")
		}
	}
	t.Run("prendida", func(t *testing.T) { caso(t, true) })
	t.Run("apagada", func(t *testing.T) {
		if !enProcesoAparte(t, map[string]*string{"npc_loans.json": texto(`{"enabled": false}`)}) {
			return
		}
		caso(t, false)
	})
}
