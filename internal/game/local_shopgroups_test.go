//go:build !core

package game

import "testing"

// TestLocal_ShopScheme_GroupSold: a battle UI sells one of its packs and a
// ship its whole pack or its two halves, as the client hides them.
func TestLocal_ShopScheme_GroupSold(t *testing.T) {
	rows := map[uint32]payRow{
		10: {LimitType: 5, LimitGroup: 1}, 11: {LimitType: 5, LimitGroup: 1, LimitArg: 1}, 12: {LimitType: 5, LimitGroup: 1, LimitArg: 1},
		21: {LimitType: 5, LimitGroup: 2, LimitArg: 1},
		31: {LimitType: 3, LimitGroup: 1, LimitArg: 1}, 32: {LimitType: 3, LimitGroup: 1, LimitArg: 2}, 33: {LimitType: 3, LimitGroup: 1, LimitArg: 3},
		41: {LimitType: 0},
	}
	for _, c := range []struct {
		name   string
		bought []uint32
		id     uint32
		want   bool
	}{
		{"nothing bought", nil, 12, false},
		{"the same battle UI pack", []uint32{12}, 12, true},
		{"the other pack of the battle UI", []uint32{12}, 11, true},
		{"another battle UI", []uint32{12}, 21, false},
		{"the second half", []uint32{32}, 33, false},
		{"a half again", []uint32{32}, 32, true},
		{"the whole after a half", []uint32{32}, 31, true},
		{"a half after the whole", []uint32{31}, 33, true},
		{"a ship's pack with the same group as a battle UI", []uint32{12}, 31, false},
		{"a pack with no group", []uint32{41}, 41, false},
	} {
		counts := map[uint32]uint32{}
		for _, id := range c.bought {
			counts[id]++
		}
		if got := groupSold(rows, counts, c.id); got != c.want {
			t.Errorf("%s: sold %v, want %v", c.name, got, c.want)
		}
	}
}
