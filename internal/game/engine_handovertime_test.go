package game

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Handover_RecordLeavesTheVolleysOut: a sortie of 300 seconds whose
// first battle took 100 with 60 on its clock, and whose second took 40 with 80,
// the game sped up, sets a record of 260: the 40 of the main fleet's volleys and
// the loading are left out, and nothing is added. The next sortie starts over.
func TestEngine_Handover_RecordLeavesTheVolleysOut(t *testing.T) {
	game, cid, _ := sortieOfTest(t, 201, []uint32{101171, 102051}, 0)
	session, err := loadChapter(context.Background(), game.DB.Queries, cid)
	if err != nil || session == nil {
		t.Fatalf("no sortie: %v", err)
	}
	start := time.Unix(int64(session.info.GetStartTime()), 0)
	at := func(seconds int) time.Time { return start.Add(time.Duration(seconds) * time.Second) }
	record := func(seconds int) (got uint32) {
		inTx(t, game, cid, func(tx *Tx) (err error) {
			got, err = recordChapterAuto(tx, session, at(seconds))
			return err
		})
		return got
	}
	inTx(t, game, cid, func(tx *Tx) error {
		for _, battle := range []struct {
			begins, ends int
			clock        uint32
		}{{20, 120, 60}, {150, 190, 80}} {
			if err := tx.handoverBattleBegins(session, at(battle.begins)); err != nil {
				return err
			}
			if err := tx.handoverBattleEnds(session, battle.clock, at(battle.ends)); err != nil {
				return err
			}
		}
		return nil
	})
	if got := record(300); got != 260 {
		t.Errorf("the sortie's record is %d seconds, 260 was expected", got)
	}
	session.info.StartTime = proto.Uint32(uint32(start.Unix()) + 1000)
	if got := record(1200); got != 200 {
		t.Errorf("the next sortie's is %d, 200 was expected: what the first left out isn't its", got)
	}
}

// TestEngine_Handover_BattlesTellTheirTime: a battle of the campaign started and
// ended by the game's requests leaves out what it took over its clock.
func TestEngine_Handover_BattlesTellTheirTime(t *testing.T) {
	ctx := context.Background()
	game, cid, fleet := sortieOfTest(t, 201, []uint32{101171, 102051}, 0)
	session, err := loadChapter(ctx, game.DB.Queries, cid)
	if err != nil || session == nil {
		t.Fatalf("no sortie: %v", err)
	}
	var target *protobuf.CHAPTERCELLINFO_P13
	for _, cell := range session.info.CellList {
		if isEnemyCell(cell) {
			target = cell
			break
		}
	}
	if target == nil {
		t.Fatal("2-1 without enemies")
	}
	session.info.MainGroupList[0].Pos = cellPos(target.GetPos().GetRow(), target.GetPos().GetColumn())
	if err := session.save(ctx, game.DB.Queries, cid); err != nil {
		t.Fatal(err)
	}
	client := fakeClient(cid)
	if err := game.handleBeginStage(client, &protobuf.CS_40001{System: proto.Uint32(systemScenario), Data: target.ItemId, ShipIdList: fleet}); err != nil {
		t.Fatal(err)
	}
	if got := firstOne[*protobuf.SC_40002](t, client, 40002).GetResult(); got != 0 {
		t.Fatalf("the battle doesn't start: %d", got)
	}
	// it began 90 seconds ago
	if err := game.DB.SetActivityKeyValue(ctx, cid, handoverStore, handoverList, handoverBegan, uint32(time.Now().Unix()-90)); err != nil {
		t.Fatal(err)
	}
	var stats []*protobuf.STATISTICSINFO
	for _, id := range fleet {
		stats = append(stats, &protobuf.STATISTICSINFO{ShipId: proto.Uint32(id), HpRest: proto.Uint32(fullHP)})
	}
	client = fakeClient(cid)
	if err := game.handleFinishStage(client, &protobuf.CS_40003{System: proto.Uint32(systemScenario), Data: target.ItemId, Score: proto.Uint32(scoreS), Statistics: stats, TotalTime: proto.Uint32(50)}); err != nil {
		t.Fatal(err)
	}
	if got := firstOne[*protobuf.SC_40004](t, client, 40004).GetResult(); got != 0 {
		t.Fatalf("the battle doesn't end: %d", got)
	}
	inTx(t, game, cid, func(tx *Tx) error {
		left, err := tx.handoverLeftOut(session)
		if left < 40 || left > 45 {
			t.Errorf("90 seconds with 50 on the clock leave %d out, 40 were expected", left)
		}
		return err
	})
}
