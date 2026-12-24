package game

import (
	"testing"
	"time"
)

// TestEngine_Map_SmallFleetStar: where the second star asks for a small fleet,
// the escorts beaten don't go to its counter: a star the client gives on the
// withdrawal, and only to a fleet that small, isn't won by a login. Where it is
// theirs, they do.
func TestEngine_Map_SmallFleetStar(t *testing.T) {
	official(t)
	for kind, want := range map[uint32]uint32{starMaxShips: 0, starEscorts: 1} {
		stage := stageWith(t, func(id uint32) bool {
			return chapterStarRules()[id][1][0] == kind && len(chapterTemplates[id].enemies) > 0
		})
		fight := fightOn(t, stage, 1, time.Now())
		fight.beats(t, 0, attachEnemy, chapterTemplates[stage].enemies[0].id)
		progress, err := chapterProgress(t.Context(), fight.game.DB.Queries, fight.commander, stage)
		if err != nil {
			t.Fatal(err)
		}
		if progress.KillEnemyCount != want {
			t.Errorf("%d, second star of type %d: the counter at %d after an escort, %d was expected", stage, kind, progress.KillEnemyCount, want)
		}
		if kind == starMaxShips && chapterStarsAchieved(stage, progress) != 0 {
			t.Errorf("%d: a star with the map still to win", stage)
		}
	}
}
