//go:build !core

package game

import (
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// TestLocal_MetaSeason_StaysOpen: META Showdown's last season of this client
// stays open past the day the client closes it, in the game's tables too:
// without one the game closes META Showdown, the Dossier with it. With the
// redesign, its rotation starts at that day as before.
func TestLocal_MetaSeason_StaysOpen(t *testing.T) {
	last := uint32(0)
	for id, boss := range worldBossTemplates {
		if !boss.State.Always {
			last = max(last, id)
		}
	}
	end := worldBossSeasons[last].End
	if end.IsZero() || !worldBossTemplates[last].State.Open(end.AddDate(3, 0, 0)) {
		t.Fatalf("the last season, %d, ends on %v (%v for the client): with a later one of the client, the rule goes", last, worldBossTemplates[last].State.End, end)
	}
	rotation, ok := worldBossRotation()
	if !ok || rotation.epoch != end.Unix()+1 {
		t.Errorf("the rotation starts at %v, expected the official end, %v", time.Unix(rotation.epoch, 0), end)
	}
	inSeason, after := end.AddDate(0, -1, 0), time.Unix(rotation.epoch+rotation.period+3600, 0)
	if got := currentWorldBoss(inSeason); got != last {
		t.Errorf("a month before the end the boss is %d, expected %d", got, last)
	}
	if got := currentWorldBoss(after); got != rotation.order[1] {
		t.Errorf("in the rotation's second turn the boss is %d, expected %d", got, rotation.order[1])
	}

	turnOffWorldBoss(t)
	for _, day := range []time.Time{inSeason, after, end.AddDate(3, 0, 0)} {
		if got := currentWorldBoss(day); got != last {
			t.Errorf("without the redesign, on %s the boss is %d, expected %d", day.Format(time.DateOnly), got, last)
		}
	}
	diff, rows, err := gamedata.ClientDiffRows()
	if err != nil {
		t.Fatal(err)
	}
	if len(diff["world_joint_boss_template"].Rules) == 0 || len(rows["world_joint_boss_template"]) == 0 {
		t.Error("the game doesn't get the season's new end")
	}
}
