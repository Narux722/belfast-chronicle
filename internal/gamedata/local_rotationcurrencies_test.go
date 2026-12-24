//go:build !core

package gamedata

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

// TestLocal_Rotation_MissionsPayWhatIsRead: the missions of r03 and r05 that paid a
// voucher no row in the shop names today, one of them by its item, pay the one the game
// counts, and the ones of Divergent Chessboard the points its page and its shop count,
// 5400 in all.
func TestLocal_Rotation_MissionsPayWhatIsRead(t *testing.T) {
	t.Setenv("BELFAST_DATA", filepath.Join("..", "..", "data"))
	config, _, ok, err := ReadRotation()
	if err != nil || !ok {
		t.Skip("no rotations in this data", err)
	}
	outfits, err := shopOutfits()
	if err != nil {
		t.Fatal(err)
	}
	ticket := outfits[newestRental(outfits)].Ticket
	raw, err := tableWithRuns("activity_template")
	if err != nil {
		t.Fatal(err)
	}
	activities, err := rows[map[string]json.RawMessage](raw)
	if err != nil {
		t.Fatal(err)
	}
	pays := func(rotation string) map[uint32][][]int {
		t.Helper()
		entry, found := config.Find(rotation)
		if !found {
			t.Fatalf("no rotation %s", rotation)
		}
		var open []uint32
		for _, event := range entry.Events {
			open = append(open, event.Activities...)
		}
		rules, err := currencyTaskRules(rotation, open, activities, ticket)
		if err != nil {
			t.Fatal(err)
		}
		paid := map[uint32][][]int{}
		for _, rule := range rules {
			var awards [][]int
			if err := json.Unmarshal(rule.Set["award_display"], &awards); err != nil {
				t.Fatal(err)
			}
			paid[rule.IDs[0]] = awards
		}
		return paid
	}
	for _, test := range []struct {
		rotation string
		task     uint32
		amount   int
	}{{"r03", 17814, 2}, {"r05", 18824, 3}} {
		if got := pays(test.rotation)[test.task]; len(got) != 1 || len(got[0]) != 3 || got[0][0] != dropKindResource || got[0][1] != int(ticket) || got[0][2] != test.amount {
			t.Errorf("%s: the mission %d pays %v, want %d of %d", test.rotation, test.task, got, test.amount, ticket)
		}
	}
	points := 0
	for task, awards := range pays("h01") {
		for _, award := range awards {
			switch {
			case award[0] == dropKindResource && award[1] == 950:
				points += award[2]
			case award[0] == dropKindResource && award[1] == 110:
				t.Errorf("the mission %d still pays %v", task, award)
			}
		}
	}
	if points != 5400 {
		t.Errorf("Divergent Chessboard's missions pay %d points, want 5400", points)
	}
}
