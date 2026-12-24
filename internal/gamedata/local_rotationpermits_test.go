//go:build !core

package gamedata

import (
	"path/filepath"
	"testing"
)

// TestLocal_Rotation_PermitsLastAsTheirPage: with the data of the repo, the
// permits of r15's and r16's points last as long as the page that gives them.
func TestLocal_Rotation_PermitsLastAsTheirPage(t *testing.T) {
	t.Setenv("BELFAST_DATA", filepath.Join("..", "..", "data"))
	rules, err := permitRules("r00", []uint32{51144, 51217, 51211, 1})
	if err != nil {
		t.Fatal(err)
	}
	want := map[uint32]string{68702: `["act",51144]`, 68714: `["act",51217]`}
	if len(rules) != len(want) {
		t.Fatalf("%d rules, want %d: %+v", len(rules), len(want), rules)
	}
	for _, rule := range rules {
		if got := string(rule.Set["drop_arg"]); got != want[rule.IDs[0]] {
			t.Errorf("%d until %s, want %s", rule.IDs[0], got, want[rule.IDs[0]])
		}
		if got := string(rule.Set["display"]); got != `"Used for Handover for select standard stages. Removed after the event ends."` {
			t.Errorf("%d says %s", rule.IDs[0], got)
		}
	}
}
