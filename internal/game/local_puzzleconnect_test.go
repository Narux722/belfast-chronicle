//go:build !core

package game

// The local_puzzleconnect.go layer.

import (
	"fmt"
	"strconv"
	"strings"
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
		closeTestActivity(t, 5691) // the data's rotation may have it open (r08)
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

// TestLocal_PuzzleConnect_GameSeesFragments: what a campaign boss pays while
// the page runs is what the game lists before the battle
// (expedition_activity_template pt_drop_display, with the page's activity).
func TestLocal_PuzzleConnect_GameSeesFragments(t *testing.T) {
	now := time.Now()
	stage := chapterTemplates[301]
	if stage == nil || len(stage.bosses) == 0 {
		t.Fatal("stage 3-1 without a boss")
	}
	page := openMissLala(t, 0)
	closeTestActivity(t, 5679) // the event's own page pays the same resource, in r08
	paid := localPuzzleConnectFragments(stage, true, now)
	if len(paid) == 0 {
		t.Fatal("3-1's boss pays no fragments")
	}
	rows := map[string]any{}
	clientEventPT(func(table, key, field string, value any) {
		if table == "expedition_activity_template" && field == "pt_drop_display" {
			rows[key] = value
		}
	}, now)
	shown := fmt.Sprint(rows[strconv.FormatUint(uint64(stage.bosses[0]), 10)])
	for _, drop := range paid {
		want := fmt.Sprint([]uint32{page.ID, drop.GetType(), drop.GetId(), drop.GetNumber()})
		if !strings.Contains(shown, want) {
			t.Errorf("the boss pays %v, the game lists %s", want, shown)
		}
	}
}
