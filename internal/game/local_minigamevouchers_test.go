//go:build !core

package game

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

// TestLocal_MiniGameVouchersOfTheOpenShop: in the rotations that mix an
// event's runs, the minigame's seven rounds give 105 of the vouchers the open
// shop takes, whichever run the minigame is from, and the ones whose own list
// is another run's (60 and 72) show those too.
func TestLocal_MiniGameVouchersOfTheOpenShop(t *testing.T) {
	path, err := pathServer("event_rotation.json")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		rotation string
		hub      uint32
		voucher  [2]uint32
		game     uint32
	}{
		{"r05", 51, [2]uint32{1, 608}, 60}, // its rounds list the first run's (1:385)
		{"r06", 55, [2]uint32{1, 718}, 0},
		{"r08", 60, [2]uint32{8, 221006}, 72}, // its rounds list the second run's (1:449)
		{"r09", 64, [2]uint32{8, 221012}, 0},
		{"r12", 71, [2]uint32{1, 702}, 0},
		{"r14", 80, [2]uint32{8, 66142}, 0},
	} {
		t.Run(c.rotation, func(t *testing.T) {
			var rotation map[string]any
			if err := json.Unmarshal(raw, &rotation); err != nil {
				t.Fatal(err)
			}
			rotation["active"] = c.rotation
			rotation["activated_at"] = todayOfTheServer()
			delete(rotation, "resumed_at")
			fresh, err := json.Marshal(rotation)
			if err != nil {
				t.Fatal(err)
			}
			if !inProcessApart(t, map[string]*string{"event_rotation.json": text(string(fresh))}) {
				return
			}
			total := uint32(0)
			for n := range 7 {
				for _, drop := range roundDrops(t, c.hub, n, time.Now()) {
					if drop[0] == c.voucher[0] && drop[1] == c.voucher[1] {
						total += drop[2]
					}
				}
			}
			if total != 105 {
				t.Errorf("hub %d: %d of %v in seven rounds, expected 105", c.hub, total, c.voucher)
			}
			if c.game == 0 {
				return
			}
			shown := uint32(0)
			for _, drops := range miniGames[c.game].stages {
				if kind, id := placeholderDrop(drops[0], drops[1]); kind == c.voucher[0] && id == c.voucher[1] {
					shown += drops[2]
				}
			}
			if shown != 105 {
				t.Errorf("the game %d shows %d of %v", c.game, shown, c.voucher)
			}
		})
	}
}
