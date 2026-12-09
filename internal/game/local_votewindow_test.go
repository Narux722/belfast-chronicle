//go:build !core

package game

// The voting round in the rotation's window (layer,
// gamedata/local_rotation.go).

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

// TestLocal_Rotation_VoteInItsWindow: with r11 active since today, round 41
// of its voting (1094) votes and shows in the rotation's window (its official
// time_vote is from December 2025, and VoteGroup:GetStage counted it as
// closed); the time_vote stays as [start, end], the form the voting screens
// index.
func TestLocal_Rotation_VoteInItsWindow(t *testing.T) {
	path, err := pathServer("event_rotation.json")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var rotation map[string]any
	if err := json.Unmarshal(raw, &rotation); err != nil {
		t.Fatal(err)
	}
	rot := rotationWith(t, 1094) // the voting's (r11 in the old numbering)
	if rot == "" {
		t.Skip("no rotation opens 1094")
	}
	rotation["active"] = rot
	rotation["activated_at"] = todayOfTheServer()
	fresh, err := json.Marshal(rotation)
	if err != nil {
		t.Fatal(err)
	}
	if !inProcessApart(t, map[string]*string{"event_rotation.json": text(string(fresh))}) {
		return
	}
	now := time.Now()
	if _, open := openActivity(1094, now); !open {
		t.Fatalf("1094 is not open with %s", rot)
	}
	round := voteRounds()[41]
	if !round.TimeVote.Open(now) || round.TimeVote.Always {
		t.Errorf("round 41: time_vote %+v, it must cover today as [start, end]", round.TimeVote)
	}
}
