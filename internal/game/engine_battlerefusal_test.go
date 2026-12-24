package game

import (
	"context"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Battle_RefusalSaysWhy: the reasons a campaign battle is refused
// for, and a battle's end sent twice: the first is settled, the second refused
// as beaten already, without taking or giving anything more.
func TestEngine_Battle_RefusalSaysWhy(t *testing.T) {
	ctx := context.Background()
	game, cid, fleet := sortieOfTest(t, 102, []uint32{101171, 102051}, 0)
	why := func(id uint32) string {
		t.Helper()
		session, err := loadChapter(ctx, game.DB.Queries, cid)
		if err != nil {
			t.Fatal(err)
		}
		if err := session.battleRefusal(id, fleet); err != nil {
			return err.Error()
		}
		return ""
	}
	session, _ := loadChapter(ctx, game.DB.Queries, cid)
	var target *protobuf.CHAPTERCELLINFO_P13
	for _, cell := range session.info.CellList {
		if isEnemyCell(cell) {
			target = cell
			break
		}
	}
	if target == nil {
		t.Fatal("1-2 without enemies")
	}
	if got := why(target.GetItemId()); !strings.HasSuffix(got, "no enemy there") {
		t.Errorf("away from the enemy: %q", got)
	}
	session.info.MainGroupList[0].Pos = cellPos(target.GetPos().GetRow(), target.GetPos().GetColumn())
	if err := session.save(ctx, game.DB.Queries, cid); err != nil {
		t.Fatal(err)
	}
	if got := why(target.GetItemId()); got != "" {
		t.Errorf("on its cell: %q", got)
	}
	if got := why(1); !strings.Contains(got, "the enemy there is") {
		t.Errorf("against another: %q", got)
	}
	var stats []*protobuf.STATISTICSINFO
	for _, id := range fleet {
		stats = append(stats, &protobuf.STATISTICSINFO{ShipId: proto.Uint32(id), HpRest: proto.Uint32(fullHP)})
	}
	finish := func() uint32 {
		t.Helper()
		client := fakeClient(cid)
		if err := game.handleFinishStage(client, &protobuf.CS_40003{System: proto.Uint32(systemScenario), Data: target.ItemId, Score: proto.Uint32(scoreS), Statistics: stats}); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_40004](t, client, 40004).GetResult()
	}
	if got := finish(); got != 0 {
		t.Fatalf("the battle's end: result %d", got)
	}
	gold := func() uint32 {
		resources, err := resourceMap(ctx, game.DB.Queries, cid)
		if err != nil {
			t.Fatal(err)
		}
		return resources[ResourceGold]
	}
	before := gold()
	if got := why(target.GetItemId()); !strings.HasSuffix(got, "beaten already") {
		t.Errorf("after winning: %q", got)
	}
	if got := finish(); got != resultFailed {
		t.Errorf("the same end again: result %d", got)
	}
	if after := gold(); after != before {
		t.Errorf("the same end again: coins %d to %d", before, after)
	}
	var none *chapterSession
	if err := none.battleRefusal(1, nil); err == nil || err.Error() != "no sortie" {
		t.Errorf("without a sortie: %v", err)
	}
}
