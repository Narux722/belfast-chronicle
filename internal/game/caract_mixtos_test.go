//go:build !core

package game

// Los archivos mixtos:
// lo que queda en el motor y lo que va a la capa, encendido y
// apagado. Están partidos, y "enabled" ya no apaga la parte del motor.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"testing"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// --- chapterstars.go: estrellas de tipo 3 a 6 (motor) y all_stars_on_win (capa)

func TestCaract_Mixtos_Estrellas(t *testing.T) {
	// un capítulo con una estrella de tipo 1 o 2 (las cuenta el juego)
	var id uint32
	var reglas [3][2]uint32
	var ids []uint32
	for k := range chapterStarRules() {
		ids = append(ids, k)
	}
	slices.Sort(ids)
	for _, k := range ids {
		r := chapterStarRules()[k]
		if chapterTemplates[k] == nil {
			continue
		}
		for _, regla := range r {
			if regla[0] == 1 || regla[0] == 2 {
				id, reglas = k, r
			}
		}
		if id != 0 {
			break
		}
	}
	if id == 0 {
		t.Fatal("ningún capítulo con una estrella de tipo 1 o 2")
	}
	t.Logf("capítulo %d: estrellas %v", id, reglas)
	estrellas := func(t *testing.T) [3]uint32 {
		t.Helper()
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, diaTienda)
		// sin enemigos en el mapa, una nave, sin flota (tipo 5 cumplido)
		session := &chapterSession{template: chapterTemplates[id], info: &protobuf.CURRENTCHAPTERINFO{InitShipCount: proto.Uint32(1)}}
		progress := &db.ChapterProgress{CommanderID: c.ID, ChapterID: id}
		if _, err := recordChapterStars(context.Background(), game.DB.Queries, c.ID, session, progress); err != nil {
			t.Fatal(err)
		}
		return [3]uint32{progress.KillBossCount, progress.KillEnemyCount, progress.TakeBoxCount}
	}
	t.Run("all_stars_on_win", func(t *testing.T) {
		conValor(t, &allStarsOnWin, true)
		got := estrellas(t)
		for i, regla := range reglas {
			if regla[0] != 0 && got[i] != starNeed(regla[0], regla[1]) {
				t.Errorf("estrella %d (tipo %d): %d, se esperaba %d", i+1, regla[0], got[i], starNeed(regla[0], regla[1]))
			}
		}
	})
	t.Run("sin_all_stars", func(t *testing.T) {
		conValor(t, &allStarsOnWin, false)
		got := estrellas(t)
		for i, regla := range reglas {
			want := uint32(0)
			if regla[0] >= starAllEnemies && regla[0] <= starFullCombo && (regla[0] != starMaxShips || regla[1] >= 1) {
				want = starNeed(regla[0], regla[1])
			}
			if got[i] != want {
				t.Errorf("estrella %d (tipo %d): %d, se esperaba %d", i+1, regla[0], got[i], want)
			}
		}
	})
}

// --- questprogress.go: contadores en vivo y progreso calculado (motor),
// manual_autocomplete (capa)

func overlayFilas(t *testing.T, tabla string) map[string]json.RawMessage {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(datosReales, "EN", "server", "overlay", tabla+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if rows, ok := m["rows"]; ok {
		m = nil
		if err := json.Unmarshal(rows, &m); err != nil {
			t.Fatal(err)
		}
	}
	for k := range m {
		if len(k) > 0 && k[0] == '_' {
			delete(m, k)
		}
	}
	return m
}

func TestCaract_Mixtos_Overlay(t *testing.T) {
	comprobar := func(t *testing.T) {
		t.Helper()
		filas := overlayFilas(t, "ship_data_template")
		if len(filas) == 0 {
			t.Fatal("overlay de ship_data_template vacío")
		}
		motor := tablaMotor(t, "ship_data_template")
		keys := make([]string, 0, len(filas))
		for k := range filas {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			var v any
			if err := json.Unmarshal(filas[k], &v); err != nil {
				t.Fatal(err)
			}
			if !igualNormal(motor[k], normalizar(v)) {
				t.Errorf("fila %s del overlay distinta en el motor", k)
			}
		}
		t.Logf("%d filas del overlay en ship_data_template", len(keys))
	}
	t.Run("con_reglas", comprobar)
	t.Run("sin_reglas", func(t *testing.T) {
		if !enProcesoAparte(t, map[string]*string{"table_overrides.json": ausente}) {
			return
		}
		comprobar(t)
	})
}
