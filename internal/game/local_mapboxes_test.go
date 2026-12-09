//go:build !core

package game

import (
	"testing"
)

// TestLocal_Map_WithoutBoxes: with map_boxes.json off no box appears.
func TestLocal_Map_WithoutBoxes(t *testing.T) {
	if !inProcessApart(t, map[string]*string{"map_boxes.json": text(`{"enabled": false}`)}) {
		return
	}
	for _, cell := range newChapter(chapterTemplates[102], sortieFleets{}, 0).GetCellList() {
		if cell.GetItemType() == attachBox {
			t.Fatalf("box at %v with the option off", cell.GetPos())
		}
	}
}

// TestLocal_Map_BoxesOfLayer: with map_boxes.json as it comes, the boxes the
// layer picks come from their cell's list or their stage's, are of a type
// the engine opens and the chests give their own (300 gold for Supply Chest
// 3, a gear pack for Gear Chest 102).
func TestLocal_Map_BoxesOfLayer(t *testing.T) {
	boxesByWave(t)
	openBoxes(t)
}
