//go:build !core

package game

import (
	"testing"
	"time"
)

// TestLocal_EventPT_OfItsEvent: in a rotation the maps of an event that name no PT give
// the one of a page of the same event, not of the page with the nearest number, and
// none when the event has no page.
func TestLocal_EventPT_OfItsEvent(t *testing.T) {
	for name, tc := range map[string]struct {
		maps uint32
		want map[uint32]uint32 // by map activity, the resource
	}{
		"Upon the Shimmering Blue": {4104, map[uint32]uint32{4104: 212}},
		"Tower of Transcendence":   {4191, map[uint32]uint32{4191: 232}},
		"Glorious Battle":          {30171, map[uint32]uint32{30171: 0, 30152: 0, 30246: 0}},
	} {
		t.Run(name, func(t *testing.T) {
			if rotationWith(t, tc.maps) == "" && !isChild {
				t.Skip("no rotation has it")
			}
			if !withRotationOf(t, tc.maps, todayOfTheServer()) {
				return
			}
			now := time.Now()
			for maps, want := range tc.want {
				if _, open := openActivity(maps, now); !open {
					t.Errorf("%d isn't open", maps)
				}
				if got := activityPT(maps, now); got.id != want {
					t.Errorf("the maps of %d give the PT %d, want %d", maps, got.id, want)
				}
			}
		})
	}
}
