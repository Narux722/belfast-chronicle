//go:build !core

package game

// The local_puzzleconnect.go layer.

import (
	"testing"
	"time"
)

// TestLocal_PuzzleConnect_Fragments: with puzzle_connect.json and the page
// open, the boss of a normal campaign stage from chapter 3 on gives 40 Energy
// Fragments (resource 441); chapter 2, a hard map, a common enemy or the page
// closed give nothing; off, neither.
func TestLocal_PuzzleConnect_Fragments(t *testing.T) {
	now := time.Now()
	normal3, normal2, hard := chapterTemplates[301], chapterTemplates[202], chapterTemplates[10301]
	if normal3 == nil || normal2 == nil || hard == nil {
		t.Fatal("stages 3-1, 2-2 or hard 3-1 (10301) are missing")
	}
	t.Run("on", func(t *testing.T) {
		if d := localPuzzleConnectFragments(normal3, true, now); len(d) != 0 {
			t.Errorf("page closed: %v", d)
		}
		openMissLala(t, 0)
		d := localPuzzleConnectFragments(normal3, true, now)
		if len(d) != 1 || d[0].GetType() != dropTypeResource || d[0].GetId() != 441 || d[0].GetNumber() != 40 {
			t.Errorf("3-1's boss: %v (40 of resource 441)", d)
		}
		for name, tc := range map[string]struct {
			template *chapterTemplate
			boss     bool
		}{"2-2": {normal2, true}, "hard 3-1": {hard, true}, "3-1 common": {normal3, false}} {
			if d := localPuzzleConnectFragments(tc.template, tc.boss, now); len(d) != 0 {
				t.Errorf("%s: %v", name, d)
			}
		}
	})
	t.Run("off", func(t *testing.T) {
		if !inProcessApart(t, map[string]*string{"puzzle_connect.json": text(`{"enabled": false, "fragments_per_stage": 40, "from_chapter": 3}`)}) {
			return
		}
		openMissLala(t, 0)
		if d := localPuzzleConnectFragments(normal3, true, now); len(d) != 0 {
			t.Errorf("off: %v", d)
		}
	})
}
