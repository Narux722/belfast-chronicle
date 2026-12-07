package game

// Misiones que cuenta el servidor.

import (
	"sort"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
)

// misionesM10 arma un comandante con las tres estrellas en un capítulo
// normal de la campaña y en uno difícil, y naves con Limit Break 1 y 3, y
// devuelve el progreso de 22018 (1026), 22031, 22044 y 22051 (1027).
func misionesM10(t *testing.T) [4]uint32 {
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	ctx := t.Context()
	var ids []uint32
	for id := range chapterStarRules() {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	var normal, dificil uint32
	for _, id := range ids {
		switch {
		case chapterQuotaRules()[id].mapType == mapTypeScenario && normal == 0:
			normal = id
		case chapterQuotaRules()[id].elite && dificil == 0:
			dificil = id
		}
	}
	if normal == 0 || dificil == 0 {
		t.Fatalf("sin capítulos normal (%d) y difícil (%d) con estrellas", normal, dificil)
	}
	for _, id := range []uint32{normal, dificil} {
		p := db.ChapterProgress{CommanderID: c.ID, ChapterID: id, Progress: 100, KillBossCount: 99, KillEnemyCount: 99, TakeBoxCount: 99, DefeatCount: 1, PassCount: 1}
		if err := game.DB.SaveChapterProgress(ctx, db.SaveChapterProgressParams(p)); err != nil {
			t.Fatal(err)
		}
	}
	enTx(t, game, c.ID, func(tx *Tx) error {
		for _, template := range []uint32{101172, 101174} { // Laffey LB1 y LB3
			if _, err := tx.AddShip(template); err != nil {
				return err
			}
		}
		return nil
	})
	state := newQuestState(ctx, game.DB.Queries, c.ID)
	var out [4]uint32
	for i, task := range []uint32{22018, 22031, 22044, 22051} {
		v, ok, err := state.progress(taskConfigs[task])
		if err != nil || !ok {
			t.Fatalf("misión %d: %v (%v)", task, err, ok)
		}
		out[i] = v
	}
	return out
}

// TestMotor_Misiones_EstrellasYLimitBreak: 1026 cuenta solo las estrellas de
// los mapas normales de la campaña ("Main Campaign stages"); 1027 cuenta las
// naves en la etapa de Limit Break que pide target_id (3, 4, 5 = etapas 1,
// 2, 3).
func TestMotor_Misiones_EstrellasYLimitBreak(t *testing.T) {
	oficial(t)
	got := misionesM10(t)
	if got != [4]uint32{3, 2, 1, 1} {
		t.Errorf("1026, 1027 x3: %v; el oficial cuenta [3 2 1 1] (estrellas de la campaña normal; LB1+, LB2+, LB3)", got)
	}
}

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
