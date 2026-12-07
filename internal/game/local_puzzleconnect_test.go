//go:build !core

package game

// La capa local_puzzleconnect.go.

import (
	"testing"
	"time"
)

// TestLocal_PuzzleConnect_Fragmentos: con puzzle_connect.json y la página
// abierta, el jefe de una etapa normal de la campaña desde el capítulo 3 da
// 40 Energy Fragments (recurso 441); el capítulo 2, un mapa difícil, un
// enemigo común o la página cerrada no dan nada; apagada, tampoco.
func TestLocal_PuzzleConnect_Fragmentos(t *testing.T) {
	ahora := time.Now()
	normal3, normal2, dificil := chapterTemplates[301], chapterTemplates[202], chapterTemplates[10301]
	if normal3 == nil || normal2 == nil || dificil == nil {
		t.Fatal("faltan las etapas 3-1, 2-2 o la 3-1 difícil (10301)")
	}
	t.Run("prendida", func(t *testing.T) {
		if d := localPuzzleConnectFragments(normal3, true, ahora); len(d) != 0 {
			t.Errorf("página cerrada: %v", d)
		}
		abrirMissLala(t, 0)
		d := localPuzzleConnectFragments(normal3, true, ahora)
		if len(d) != 1 || d[0].GetType() != dropTypeResource || d[0].GetId() != 441 || d[0].GetNumber() != 40 {
			t.Errorf("jefe de 3-1: %v (40 del recurso 441)", d)
		}
		for nombre, caso := range map[string]struct {
			template *chapterTemplate
			boss     bool
		}{"2-2": {normal2, true}, "3-1 difícil": {dificil, true}, "común de 3-1": {normal3, false}} {
			if d := localPuzzleConnectFragments(caso.template, caso.boss, ahora); len(d) != 0 {
				t.Errorf("%s: %v", nombre, d)
			}
		}
	})
	t.Run("apagada", func(t *testing.T) {
		if !enProcesoAparte(t, map[string]*string{"puzzle_connect.json": texto(`{"enabled": false, "fragments_per_stage": 40, "from_chapter": 3}`)}) {
			return
		}
		abrirMissLala(t, 0)
		if d := localPuzzleConnectFragments(normal3, true, ahora); len(d) != 0 {
			t.Errorf("apagada: %v", d)
		}
	})
}
