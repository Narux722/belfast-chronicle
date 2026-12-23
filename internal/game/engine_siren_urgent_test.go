package game

import (
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Siren_UrgentCommissions: a battle won in Operation Siren may offer
// an urgent commission, one lost or against a reinforcement fleet doesn't, and
// a delegated sector may once it is finished, one roll each.
func TestEngine_Siren_UrgentCommissions(t *testing.T) {
	official(t)
	before := urgentCommissionRoll
	var rolled []uint32
	urgentCommissionRoll = func(chance uint32) bool { rolled = append(rolled, chance); return true }
	t.Cleanup(func() { urgentCommissionRoll = before })
	template := zoneOfLevel(t, 60)
	difficulty := worldTemplates[template].Difficulty
	enemyOf := func(kind worldEnemyClass) uint32 {
		found := uint32(0)
		for id := range worldExpeditions {
			if _, known := expeditionTemplates[id]; known && worldEnemyKind(id, difficulty) == kind && worldExpeditions[id].BattleType == 0 && (found == 0 || id < found) {
				found = id
			}
		}
		if found == 0 {
			t.Fatalf("no enemy of kind %d", kind)
		}
		return found
	}
	for _, c := range []struct {
		name  string
		kind  worldEnemyClass
		score uint32
		want  []uint32
	}{
		{"a fleet beaten", worldEnemyFleet, scoreS, []uint32{25}},
		{"a fleet that wins", worldEnemyFleet, scoreC, nil},
		{"a reinforcement beaten", worldEnemyNothing, scoreS, nil},
	} {
		z := newSirenZone(t, template, enemyOf(c.kind), 100)
		rolled = nil
		z.fight(c.score, 5000)
		if !slices.Equal(rolled, c.want) {
			t.Errorf("%s: chances %v, want %v", c.name, rolled, c.want)
		}
		offered := slices.ContainsFunc(sentPackets(t, z.client), func(sent sentOne) bool { _, ok := sent.Msg.(*protobuf.SC_13011); return ok })
		if offered != (c.want != nil) {
			t.Errorf("%s: the client told of a commission: %v", c.name, offered)
		}
	}

	sector := uint32(0)
	for id := range worldAutoConfigs {
		if sector == 0 || id < sector {
			sector = id
		}
	}
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now())
	now := time.Now()
	rolled = nil
	inTx(t, game, commander.ID, func(tx *Tx) error {
		_, err := tx.endWorldChapterAuto([]db.ChapterAutoBattle{
			{ChapterID: sector, FinishAt: now.Unix() - 20}, {ChapterID: sector, FinishAt: now.Unix() - 10}, {ChapterID: sector, FinishAt: now.Unix() + 1000},
		}, now)
		return err
	})
	if !slices.Equal(rolled, []uint32{250, 250}) {
		t.Errorf("two sectors finished and one under way: chances %v", rolled)
	}
}
