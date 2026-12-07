package game

import (
	"context"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestMotor_TraspasoBossRush: una serie ganada deja su récord (la
// liquidación lo responde en number[1]); el Traspaso de tipo 4 se rechaza con
// la actividad cerrada; una salida con permiso terminada da la proficiencia
// de la serie y los premios de pasarla.
func TestMotor_TraspasoBossRush(t *testing.T) {
	config, ok := autoConfigFor(chapterAutoRush, 7001)
	if !ok || config.LinkID != 51402 || config.OilLimit != 8 || config.ClassExp != 50 {
		t.Fatalf("activity_series_enemy_auto 7001: %+v (%v)", config, ok)
	}
	store := nuevaBase(t)
	commander := nuevoComandante(t, store, time.Now())
	ctx := context.Background()
	ahora := time.Now()
	tx := newTx(ctx, store.Queries, commander.ID)
	if err := tx.recordBossRushAuto(7001, ahora.Add(-90*time.Second), ahora); err != nil {
		t.Fatal(err)
	}
	if got := takeBossRushRecord(commander.ID); len(got) != 1 || got[0] < 90 || got[0] > 91 {
		t.Errorf("number de la liquidación: %v", got)
	}
	record, err := store.Queries.GetChapterAutoRecord(ctx, db.GetChapterAutoRecordParams{CommanderID: commander.ID, Type: chapterAutoRush, ChapterID: 7001})
	if err != nil || record < 90 {
		t.Errorf("récord guardado: %d, %v", record, err)
	}
	if _, open := openActivity(51402, ahora); !open {
		_, err := tx.startChapterAuto(&protobuf.CS_13012{Type: proto.Uint32(chapterAutoRush), Id: proto.Uint32(7001), Num: proto.Uint32(1), TicketNum: proto.Uint32(0)}, ahora)
		if !refused(err) {
			t.Errorf("Traspaso con la actividad cerrada: %v", err)
		}
	}
	if err := store.Queries.AddChapterAutoBattle(ctx, db.AddChapterAutoBattleParams{
		CommanderID: commander.ID, Seq: 0, Type: chapterAutoRush, ChapterID: 7001,
		FinishAt: ahora.Add(-time.Minute).Unix(), Seconds: 60, TicketExpireAt: ahora.Add(time.Hour).Unix(),
	}); err != nil {
		t.Fatal(err)
	}
	reply, err := tx.endChapterAuto(ahora, 1)
	if err != nil {
		t.Fatal(err)
	}
	if reply.GetClassExp() != 50 {
		t.Errorf("proficiencia: %d", reply.GetClassExp())
	}
	if tables := bossRushTablesOrLog(); tables != nil {
		if series, ok := tables.series[7001]; ok && len(bossRushAwards(series.PassAwards, nil)) > 0 && len(reply.GetDropList()) == 0 {
			t.Errorf("la salida con permiso no dio los premios de la serie")
		}
	}
}
