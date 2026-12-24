//go:build !core

package game

import (
	"testing"
	"time"
)

// TestLocal_Monopoly_GrandPrixBoard: Manjuu Grand Prix Season 3's board (5460 of
// r12, config 8) was not in monopoly.json and its cells had no event: it
// rolled but gave nothing. Its events 601-625 are r19's (the same stories)
// and give the same.
func TestLocal_Monopoly_GrandPrixBoard(t *testing.T) {
	for icon, rank := range map[string][2]uint32{"icon_2": {601, 603}, "icon_5": {604, 606}, "icon_4": {607, 622}, "icon_1": {623, 625}, "icon_3": {601, 625}} {
		for range 20 {
			if e := localMonopolyEvent(8, icon); e < rank[0] || e > rank[1] {
				t.Fatalf("cell %s of board 8: event %d, expected %d-%d", icon, e, rank[0], rank[1])
			}
		}
	}
	for drop, expected := range map[uint32][3]uint32{902792: {1, 1, 100}, 902799: {2, 15008, 10}, 902814: {2, 15003, 1}} {
		got := localMonopolyDrops(drop)
		if len(got) != 1 || got[0].GetType() != expected[0] || got[0].GetId() != expected[1] || got[0].GetNumber() != expected[2] {
			t.Errorf("drop %d: %v, expected %v", drop, got, expected)
		}
	}
}

// TestEngine_Monopoly_LapsInOrder: the 2024 page (5460,
// MonopolyCar2024Page) claims its three lap rewards in order, with arg1 =
// claimed + 1; r19's (51111) keeps MONOPOLY_AWARD_LIST's laps.
func TestEngine_Monopoly_LapsInOrder(t *testing.T) {
	if !monopolyLapsInOrder()[5460] || monopolyLapsInOrder()[51111] {
		t.Fatalf("pages in order: %v", monopolyLapsInOrder())
	}
	tables, err := monopolyTables()
	if err != nil {
		t.Fatal(err)
	}
	row := tables.configs[8]
	for n, expected := range [][]uint32{{1, 1, 2000}, {1, 2, 200}, {5, 282, 1}} {
		got, ok := row.lapAwardAt(uint32(n+1), uint32(n))
		if !ok || len(got) != 3 || got[0] != expected[0] || got[1] != expected[1] || got[2] != expected[2] {
			t.Errorf("reward %d: %v %v", n+1, got, ok)
		}
	}
	if _, ok := row.lapAwardAt(3, 0); ok {
		t.Error("claimed the third without the previous ones")
	}
	if _, ok := row.lapAwardAt(4, 3); ok {
		t.Error("there is a fourth reward")
	}
}

// TestLocal_Monopoly_CapOfDays: with max_days 14, board 8's rolls count at
// most 14 days: data1 does not stay earlier than 13 days back; a newer start
// stays the same. Every board has its cap: a rotation keeps them open for months.
func TestLocal_Monopoly_CapOfDays(t *testing.T) {
	now := time.Now()
	old := uint32(now.AddDate(0, 0, -60).Unix())
	got := localMonopolyRollStart(8, old, now)
	days := (now.Unix() - int64(got) + 86399) / 86400
	if days != 14 {
		t.Errorf("board 8 started 60 days ago: %d days of rolls, expected 14", days)
	}
	fresh := uint32(now.AddDate(0, 0, -3).Unix())
	if got := localMonopolyRollStart(8, fresh, now); got != fresh {
		t.Errorf("a start 3 days ago moved to %d", got)
	}
	for board := uint32(1); board <= 9; board++ {
		if localMonopolyRollStart(board, old, now) == old {
			t.Errorf("board %d counts the rolls of 60 days", board)
		}
	}
}

// TestLocal_Monopoly_WithoutNegativeRolls: board 8 (5460, r12) played before
// the 14-day cap had 51 rolls used and the page gave 42 - 51 = -9; now 0 are
// left, and with the used ones inside the cap nothing changes.
func TestLocal_Monopoly_WithoutNegativeRolls(t *testing.T) {
	now := time.Now()
	config := activityConfig{ID: 5460, ConfigID: 8}
	for _, tc := range []struct{ usedN, stay uint32 }{{51, 0}, {40, 2}} {
		s := monopolyState{}
		s.Data1 = uint32(now.AddDate(0, 0, -60).Unix())
		s.Data1List = []uint32{0, tc.usedN}
		s.normalize(config)
		tables, err := monopolyTables()
		if err != nil {
			t.Fatal(err)
		}
		if got := s.rollsLeft(tables.configs[8], now); got != int64(tc.stay) {
			t.Errorf("%d used: %d left, expected %d", tc.usedN, got, tc.stay)
		}
	}
}

// TestLocal_Monopoly_BoardR01: Akashi's Gratitude's board (4538 of r07,
// config 7) was not in monopoly.json either. Its cells give what their
// stories say.
func TestLocal_Monopoly_BoardR01(t *testing.T) {
	for icon, rank := range map[string][2]uint32{"icon_2": {504, 506}, "icon_5": {508, 510}, "icon_1": {511, 526}, "icon_6": {529, 531}} {
		for range 20 {
			if e := localMonopolyEvent(7, icon); e < rank[0] || e > rank[1] {
				t.Fatalf("cell %s of board 7: event %d, expected %d-%d", icon, e, rank[0], rank[1])
			}
		}
	}
	for drop, expected := range map[uint32][3]uint32{98219: {1, 1, 100}, 98228: {2, 15008, 150}, 98241: {2, 15003, 1}} {
		got := localMonopolyDrops(drop)
		if len(got) != 1 || got[0].GetType() != expected[0] || got[0].GetId() != expected[1] || got[0].GetNumber() != expected[2] {
			t.Errorf("drop %d: %v, expected %v", drop, got, expected)
		}
	}
}
