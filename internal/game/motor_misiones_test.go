package game

// Misiones que cuenta el servidor.

import (
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
)

// TestMotor_Misiones_AlAzarPorDia: el motor da una misión al azar por día
// (wiki EN, débil).
func TestMotor_Misiones_AlAzarPorDia(t *testing.T) {
	oficial(t)
	if got := randomDailyPerDayExt(randomDailyPerDay); got != 1 {
		t.Errorf("%d por día, el motor da 1", got)
	}
}

// TestMotor_Misiones_ActividadPropia: las misiones de una actividad de
// misiones que el comandante corre a su tiempo (una permanente o la de un
// Capsule Rerun elegido, commanderActivities) entran en la lista como las de
// las abiertas por la tabla.
func TestMotor_Misiones_ActividadPropia(t *testing.T) {
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	ctx := t.Context()
	now := time.Now()
	var cerrada activityConfig
	for _, config := range taskActivities {
		if !config.Time.Open(now) && len(activityTaskIDs(config, now)) > 0 {
			cerrada = config
			break
		}
	}
	if cerrada.ID == 0 {
		t.Fatal("ninguna actividad de misiones cerrada con misiones")
	}
	tiene := func() bool {
		acts, err := commanderTaskActivities(ctx, game.DB.Queries, c.ID, now)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range acts {
			if a.id == cerrada.ID {
				return true
			}
		}
		return false
	}
	if tiene() {
		t.Fatalf("la actividad %d cerrada ya está en la lista", cerrada.ID)
	}
	if err := game.DB.StartPermanentActivity(ctx, db.StartPermanentActivityParams{CommanderID: c.ID, ActivityID: cerrada.ID}); err != nil {
		t.Fatal(err)
	}
	if !tiene() {
		t.Errorf("la actividad %d que el comandante corre no está en la lista", cerrada.ID)
	}
}
