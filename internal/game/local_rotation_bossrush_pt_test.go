//go:build !core

package game

import (
	"encoding/json"
	"testing"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// TestEngine_BossRush_DoodlesOfLittleAcademy: Welcome to Little Academy's
// series (5402) pay the EN wiki's Colorful Doodles (Easy 40, Normal 140 + 25
// in coalition, Hard 360 + 60, SP 800) and do not deliver the items that can
// only drop.
func TestEngine_BossRush_DoodlesOfLittleAcademy(t *testing.T) {
	rows, err := gamedata.Table[struct {
		Pass  json.RawMessage `json:"pass_awards_display"`
		Extra json.RawMessage `json:"additional_awards_display"`
	}]("activity_series_enemy")
	if err != nil {
		t.Fatal(err)
	}
	for id, expected := range map[uint32][2]uint32{2001: {40, 0}, 2002: {140, 25}, 2003: {360, 60}, 2004: {800, 0}} {
		pass := bossRushAwards(rows[id].Pass, nil)
		if len(pass) != 1 || pass[0].GetId() != 421 || pass[0].GetNumber() != expected[0] {
			t.Errorf("series %d, rewards on passing: %v; %d Doodles alone were expected", id, pass, expected[0])
		}
		extra := bossRushAwards(rows[id].Extra, nil)
		if expected[1] == 0 && len(extra) != 0 || expected[1] != 0 && (len(extra) != 1 || extra[0].GetNumber() != expected[1]) {
			t.Errorf("series %d, coalition extra: %v; expected %d", id, extra, expected[1])
		}
	}
}
