package game

import (
	"context"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestOracle_ExtraStage_Score: the client's getExtraChapterSocre, run on these
// seconds and powers with the config_data every ranking has and with the one
// of Skynexus Tower Core (50059).
func TestOracle_ExtraStage_Score(t *testing.T) {
	usual, skynexus := []float64{1, 5000, 50, 0.36, 0.6, 10}, []float64{1, 5000, 10, 0.36, 0.58, 10}
	for _, tc := range []struct{ seconds, power, usual, skynexus uint32 }{
		{60, 20000, 5398, 7709}, {0, 12000, 9425, 19503}, {175, 33211, 1953, 3443},
		{45, 28754, 4970, 7959}, {300, 90000, 1, 1}, {1, 1, 12130, 21079},
	} {
		if got := extraChapterScore(usual, tc.seconds, tc.power); got != tc.usual {
			t.Errorf("%d s with %d power: %d, the client says %d", tc.seconds, tc.power, got, tc.usual)
		}
		if got := extraChapterScore(skynexus, tc.seconds, tc.power); got != tc.skynexus {
			t.Errorf("%d s with %d power in 50059: %d, the client says %d", tc.seconds, tc.power, got, tc.skynexus)
		}
	}
}

// TestEngine_ExtraStage_RecordKept: the EX stage's best score stays in its
// activity, a worse battle doesn't lower it, a lost one gives none, and the
// ranking lists who has one. It was lost at the next login, and the ranking
// was empty.
func TestEngine_ExtraStage_RecordKept(t *testing.T) {
	official(t)
	const extra, ranking = 1710051, 5866 // Revelations of Dust's EX
	openTestActivity(t, chapterActIDs()[extra], 12)
	config := openTestActivity(t, ranking, activityTypeExtraChapterRank)

	ctx := context.Background()
	game, cid, fleet := sortieOfTest(t, extra, []uint32{101171, 102051}, 0)
	start, err := loadChapter(ctx, game.DB.Queries, cid)
	if err != nil || start == nil {
		t.Fatalf("no sortie: %v", err)
	}
	fight := func(score, seconds, power uint32) {
		t.Helper()
		session, _ := loadChapter(ctx, game.DB.Queries, cid)
		var target *protobuf.CHAPTERCELLINFO_P13
		for _, cell := range session.info.CellList {
			if cell.GetItemId() == 1715001 {
				cell.ItemFlag = proto.Uint32(0) // standing again
				target = cell
			}
		}
		if target == nil {
			t.Fatal("no EX boss on the map")
		}
		session.info.MainGroupList[0].Pos = cellPos(target.GetPos().GetRow(), target.GetPos().GetColumn())
		if err := session.save(ctx, game.DB.Queries, cid); err != nil {
			t.Fatal(err)
		}
		var stats []*protobuf.STATISTICSINFO
		for _, id := range fleet {
			stats = append(stats, &protobuf.STATISTICSINFO{ShipId: proto.Uint32(id), HpRest: proto.Uint32(fullHP)})
		}
		client := fakeClient(cid)
		if err := game.handleFinishStage(client, &protobuf.CS_40003{System: proto.Uint32(systemScenario), Data: target.ItemId, Score: proto.Uint32(score),
			Statistics: stats, TotalTime: proto.Uint32(seconds), ExtraParam: proto.Uint32(power)}); err != nil {
			t.Fatal(err)
		}
		if reply := firstOne[*protobuf.SC_40004](t, client, 40004); reply.GetResult() != 0 {
			t.Fatalf("CS_40003: result %d", reply.GetResult())
		}
	}
	rank := func() *protobuf.SC_18204 {
		t.Helper()
		client := fakeClient(cid)
		if err := game.handleRankSelf(client, &protobuf.CS_18203{Type: proto.Uint32(rankExtraChapter), ActId: proto.Uint32(ranking)}); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_18204](t, client, 18204)
	}
	if got := rank(); got.GetRank() != 0 || got.GetPoint() != 0 {
		t.Errorf("ranked %d with %d before fighting", got.GetRank(), got.GetPoint())
	}
	for _, battle := range []struct{ score, seconds, power, want uint32 }{
		{scoreC, 1, 1, 0}, // lost
		{scoreS, 60, 20000, 5398},
		{scoreS, 175, 33211, 5398}, // worse
		{scoreC + 1, 45, 12000, extraChapterScore([]float64{0, 5000, 50, 0.36, 0.6, 10}, 45, 12000)},
	} {
		fight(battle.score, battle.seconds, battle.power)
		if got := stateOf(t, game, cid, config).Data1; got != battle.want {
			t.Errorf("after %d s with %d power (rank %d): record %d, expected %d", battle.seconds, battle.power, battle.score, got, battle.want)
		}
	}
	if got := rank(); got.GetRank() != 1 || got.GetPoint() != stateOf(t, game, cid, config).Data1 {
		t.Errorf("ranked %d with %d", got.GetRank(), got.GetPoint())
	}
}
