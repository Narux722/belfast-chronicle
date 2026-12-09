package game

import (
	"context"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestEngine_HandoverBossRush: a won series leaves its record (the
// settlement answers it in number[1]); the type 4 Handover is refused with
// the activity closed; a finished sortie with a permit gives the series'
// proficiency and the rewards for passing it.
func TestEngine_HandoverBossRush(t *testing.T) {
	config, ok := autoConfigFor(chapterAutoRush, 7001)
	if !ok || config.LinkID != 51402 || config.OilLimit != 8 || config.ClassExp != 50 {
		t.Fatalf("activity_series_enemy_auto 7001: %+v (%v)", config, ok)
	}
	store := newBase(t)
	commander := newTestCommander(t, store, time.Now())
	ctx := context.Background()
	now := time.Now()
	tx := newTx(ctx, store.Queries, commander.ID)
	if err := tx.recordBossRushAuto(7001, now.Add(-90*time.Second), now); err != nil {
		t.Fatal(err)
	}
	if got := takeBossRushRecord(commander.ID); len(got) != 1 || got[0] < 90 || got[0] > 91 {
		t.Errorf("the settlement's number: %v", got)
	}
	record, err := store.Queries.GetChapterAutoRecord(ctx, db.GetChapterAutoRecordParams{CommanderID: commander.ID, Type: chapterAutoRush, ChapterID: 7001})
	if err != nil || record < 90 {
		t.Errorf("record saved: %d, %v", record, err)
	}
	if _, open := openActivity(51402, now); !open {
		_, err := tx.startChapterAuto(&protobuf.CS_13012{Type: proto.Uint32(chapterAutoRush), Id: proto.Uint32(7001), Num: proto.Uint32(1), TicketNum: proto.Uint32(0)}, now)
		if !refused(err) {
			t.Errorf("Handover with the activity closed: %v", err)
		}
	}
	if err := store.Queries.AddChapterAutoBattle(ctx, db.AddChapterAutoBattleParams{
		CommanderID: commander.ID, Seq: 0, Type: chapterAutoRush, ChapterID: 7001,
		FinishAt: now.Add(-time.Minute).Unix(), Seconds: 60, TicketExpireAt: now.Add(time.Hour).Unix(),
	}); err != nil {
		t.Fatal(err)
	}
	reply, err := tx.endChapterAuto(now, 1)
	if err != nil {
		t.Fatal(err)
	}
	if reply.GetClassExp() != 50 {
		t.Errorf("proficiency: %d", reply.GetClassExp())
	}
	if tables := bossRushTablesOrLog(); tables != nil {
		if series, ok := tables.series[7001]; ok && len(bossRushAwards(series.PassAwards, nil)) > 0 && len(reply.GetDropList()) == 0 {
			t.Errorf("the sortie with a permit did not give the series' rewards")
		}
	}
}
