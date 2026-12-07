package game

// Las tareas de los marcos 87 (task_level, task_ship).

import (
	"context"
	"testing"
)

// TestOraculo_Marcos_LimiteCompleto: "Fully Limit Break" (task_ship 2) se
// cumple con una nave del grupo en su estrella máxima (Ship:isMaxStar), en el
// Archivo; con menos, no.
func TestOraculo_Marcos_LimiteCompleto(t *testing.T) {
	tarea := frameTask{id: 7, group: 10117, kind: frameTaskShipLimitBroken, target: 1}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	progreso := func() uint32 {
		t.Helper()
		estado, err := loadFrameProgress(context.Background(), game.DB.Queries, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		p, _ := estado.of(1, tarea)
		return p
	}
	enTx(t, game, c.ID, func(tx *Tx) error {
		_, err := tx.AddShip(101173) // estrella 4 de 5
		return err
	})
	if p := progreso(); p != 0 {
		t.Errorf("con la nave en 4 estrellas de 5: %d (0)", p)
	}
	enTx(t, game, c.ID, func(tx *Tx) error {
		_, err := tx.AddShip(101174) // 5 de 5
		return err
	})
	if p := progreso(); p != 1 {
		t.Errorf("con la nave en su estrella máxima: %d (1)", p)
	}
	obtener := frameTask{id: 8, group: 10117, kind: frameTaskShipObtain, target: 1}
	estado, _ := loadFrameProgress(context.Background(), game.DB.Queries, c.ID)
	if p, _ := estado.of(1, obtener); p != 1 {
		t.Errorf("Obtain con la nave en el Archivo: %d (1)", p)
	}
}

// TestOraculo_Marcos_Limite: el límite que pide task_level ("Limit Break 1",
// "Limit Break 2", "max Limit Break"; 0 ninguno), en estrellas sobre la
// primera plantilla del grupo.
func TestOraculo_Marcos_Limite(t *testing.T) {
	// 101171-101174: estrellas 2 a 5 de 5
	casos := []struct {
		plantilla, limite uint32
		cumple            bool
	}{
		{101171, 0, true}, {101171, 1, false}, {101172, 1, true}, {101172, 2, false},
		{101173, 2, true}, {101173, 3, false}, {101174, 3, true}, {101174, 1, true},
	}
	for _, caso := range casos {
		if got := frameLimitBroken(caso.plantilla, caso.limite); got != caso.cumple {
			t.Errorf("%d con límite %d: %v (%v)", caso.plantilla, caso.limite, got, caso.cumple)
		}
	}
}

