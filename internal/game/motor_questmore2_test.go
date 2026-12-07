package game

// Las misiones de las rotaciones que quedaban en 0 (el campamento de
// Uncharted Summer, Reverse Pac-Man, equipo y vueltas de h04, la tarea oculta
// de una lista 18) y las Shinobi Teachings que quedaron en la bolsa.

import (
	"context"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
)

// TestMotor_EquipoYVueltas: "Upgrade the Goldburn equipment to +10" (1060,
// 18982: plantillas +10 a +13) es tener esa pieza; "Complete 5 laps in
// Yume's Journey" (109, 18984), las vueltas del tablero abierto.
func TestMotor_EquipoYVueltas(t *testing.T) {
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, time.Now())
	enTx(t, game, c.ID, func(tx *Tx) error { return tx.AddEquipment(89409, 1) }) // +9
	if got := progresoDe(t, game, c.ID, 18982); got != 0 {
		t.Errorf("18982 con Goldburn +9: %d", got)
	}
	enTx(t, game, c.ID, func(tx *Tx) error { return tx.AddEquipment(89410, 1) }) // +10
	if got := progresoDe(t, game, c.ID, 18982); got != 1 {
		t.Errorf("18982 con Goldburn +10: %d, se esperaba 1", got)
	}
	tablero := abrirActividad(t, 4933, activityTypeMonopoly)
	if got := progresoDe(t, game, c.ID, 18984); got != 0 {
		t.Errorf("18984 con el tablero recién abierto: %d", got)
	}
	if err := game.DB.SaveActivity(context.Background(), db.SaveActivityParams{CommanderID: c.ID, ActivityID: tablero.ID, Data1List: []uint32{0, 12, 6}}); err != nil {
		t.Fatal(err)
	}
	if got := progresoDe(t, game, c.ID, 18984); got != 5 {
		t.Errorf("18984 en la vuelta 6 (cinco completas): %d, se esperaba 5", got)
	}
}

