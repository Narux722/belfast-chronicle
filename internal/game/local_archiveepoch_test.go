//go:build !core

package game

import (
	"testing"
	"time"
)

// TestLocal_Archives_OfTheRotationsTime: with the test data's rotation
// active, a War Archives entry added after its period starts is closed and
// one archived long before is open.
func TestLocal_Archives_OfTheRotationsTime(t *testing.T) {
	stages := map[uint32]uint32{}
	for chapter := range remasterChapters {
		if _, closed := remasterWindows[chapter]; closed {
			stages[1]++
		} else {
			stages[0]++
		}
	}
	if stages[1] == 0 && stages[0] > 0 {
		t.Skip("the active rotation is later than every archive: nothing to close")
	}
	if stages[1] == 0 || stages[0] == 0 {
		t.Fatalf("archive stages open %d, closed %d: expected some of each", stages[0], stages[1])
	}
	now := time.Now()
	open, closed := 0, 0
	for chapter := range remasterChapters {
		if remasterChapterOpen(chapter, now) {
			open++
		} else {
			closed++
		}
	}
	if open != int(stages[0]) || closed != int(stages[1]) {
		t.Errorf("open %d closed %d, windows say %d and %d", open, closed, stages[0], stages[1])
	}
}
