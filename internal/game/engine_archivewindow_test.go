package game

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// TestEngine_Archives_ClosedEntry: an archive stage whose entry has a
// window that isn't open (re_map_template.time "stop") can't be sortied,
// one whose entry has no window always can.
func TestEngine_Archives_ClosedEntry(t *testing.T) {
	saved := remasterWindows
	t.Cleanup(func() { remasterWindows = saved })
	var stop gamedata.Window
	if err := json.Unmarshal([]byte(`"stop"`), &stop); err != nil {
		t.Fatal(err)
	}
	remasterWindows = map[uint32]gamedata.Window{1: stop}
	now := time.Now()
	if remasterChapterOpen(1, now) {
		t.Error("a stage of a closed archive is open")
	}
	if !remasterChapterOpen(2, now) {
		t.Error("a stage of an archive without a window is closed")
	}
}
