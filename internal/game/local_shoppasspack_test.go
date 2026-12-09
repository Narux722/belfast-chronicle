//go:build !core

package game

import (
	"slices"
	"testing"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// TestLocal_Shop_PackOfPassOfTheRotation: the pack that unlocks the paid line
// of a pass the rotation opens is sold even if its date falls outside the
// rotation's period; those of other passes, no.
func TestLocal_Shop_PackOfPassOfTheRotation(t *testing.T) {
	rotation := gamedata.RotationEntry{ID: "h04", Events: []gamedata.RotationEvent{
		{Name: "a", Activities: []uint32{4747, 7001}},
		{Name: "b", Activities: []uint32{30321}},
	}}
	packs := map[uint32]passPack{1000: {activity: 7001}, 1005: {activity: 7006}, 1016: {activity: 7017}}
	if got := rotationPassPacks(rotation, packs); !slices.Equal(got, []uint32{1000}) {
		t.Fatalf("packs of the rotation's passes: %v, wanted [1000]", got)
	}
	if got := rotationPassPacks(gamedata.RotationEntry{}, packs); len(got) != 0 {
		t.Fatalf("without activities there are no packs: %v", got)
	}
}
