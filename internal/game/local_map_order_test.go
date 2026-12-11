//go:build !core

package game

import (
	"slices"
	"testing"
)

// TestLocal_MapOrder_FinishedPages: after a claim, the finished pages of
// the task are updated in id order.
func TestLocal_MapOrder_FinishedPages(t *testing.T) {
	pages := finishedPagesOf()
	if len(pages) == 0 {
		t.Fatal("no task lists or task pools")
	}
	for task, ids := range pages {
		if !slices.IsSorted(ids) {
			t.Errorf("task %d: %v", task, ids)
		}
	}
}
