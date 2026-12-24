//go:build !core

package game

// What the game lists of the engine's puzzleconnect.go.

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"
)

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
	closeTestActivity(t, 5679) // the event's own page pays the same resource, in r10
	paid := campaignFragments(stage, true, now)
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
