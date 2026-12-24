package game

import (
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
)

// TestEngine_Handover_EventPoints: a sortie handed over with a permit gives the event's
// currency too, the boss's and the ones of the battles it stands for.
func TestEngine_Handover_EventPoints(t *testing.T) {
	official(t)
	now := time.Now()
	stage, boss := uint32(0), uint32(0)
	var entry []uint32
	for id, config := range chapterAutoConfigs {
		ids := gamedata.IDs(config.Boss)
		if len(ids) == 0 || !expeditionTemplates[ids[0]].isBoss() || chapterTemplates[id] == nil || len(eventPTTables()[ids[0]]) != 1 || stage != 0 && id > stage {
			continue
		}
		stage, boss, entry = id, ids[0], eventPTTables()[ids[0]][0]
	}
	if stage == 0 {
		t.Skip("no stage of an event with a handover in these tables")
	}
	open := activityConfigs[entry[0]]
	open.ID, open.Time = entry[0], gamedata.Window{Always: true}
	old, existed := activityConfigs[entry[0]]
	activityConfigs[entry[0]] = open
	t.Cleanup(func() {
		if activityConfigs[entry[0]] = old; !existed {
			delete(activityConfigs, entry[0])
		}
	})
	want := eventPTBattleDrops(chapterTemplates[stage], boss, true, now)
	if len(want) != 1 {
		t.Fatalf("the boss of %d gives %v", stage, want)
	}
	game := newGame(t)
	commander := newTestCommander(t, game.DB, now).ID
	inTx(t, game, commander, func(tx *Tx) error {
		if err := tx.AddChapterAutoBattle(tx.ctx, db.AddChapterAutoBattleParams{
			CommanderID: commander, Type: chapterAutoCampaign, ChapterID: stage,
			FinishAt: now.Add(-time.Minute).Unix(), Seconds: 60, TicketExpireAt: now.Add(time.Hour).Unix(),
		}); err != nil {
			return err
		}
		reply, err := tx.endChapterAuto(now, 1)
		if err != nil {
			return err
		}
		for _, drop := range reply.GetDropList() {
			if drop.GetType() == want[0].GetType() && drop.GetId() == want[0].GetId() && drop.GetNumber() >= want[0].GetNumber() {
				return nil
			}
		}
		t.Errorf("the handover of %d gives %v, without the %v of its boss", stage, reply.GetDropList(), want[0])
		return nil
	})
}
