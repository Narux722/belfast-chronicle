package game

// A PT ranking's total (PT_RANK, type 16) after a battle. The game shows in
// the event's maps the ranking's "Total: x<data1>" (LevelScene ptTotal,
// PTRankActivity:GetTotalPtCount = data1); the server keeps the total in the
// page (data1 of type 74/174) and on login copies it to the ranking
// (localActivityInfo, ptRankEarned). The notice after the battle must bring
// the same: before it carried what was saved in the ranking (0) and the game
// showed x0 until logging in again.

import (
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
)

func TestEngine_EventPT_RankingAfterBattle(t *testing.T) {
	now := time.Now()
	// a resource with a page and a ranking open (the test's rotation)
	var resource, ranking uint32
	pages := map[uint32]bool{}
	for _, config := range openActivities(now) {
		if config.Type == activityTypePTBuff || config.Type == activityTypePTBuffMark2 {
			if row, ok := eventPages().pts[config.ConfigID]; ok && row.Type == 1 {
				pages[row.Pt] = true
			}
		}
	}
	for _, config := range openActivities(now) {
		if config.Type == activityTypePtRank && pages[config.ConfigID] {
			resource, ranking = config.ConfigID, config.ID
			break
		}
	}
	if ranking == 0 {
		t.Skip("no PT ranking with a page open in the test's rotation")
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	ctx := t.Context()
	tx, _, err := game.commit(ctx, c.ID, func(tx *Tx) error { return tx.creditResourcePT(resource, 480) })
	if err != nil {
		t.Fatal(err)
	}
	var page, rank uint32
	seen := false
	for _, msg := range tx.pushesAfterReply {
		push, ok := msg.(*protobuf.SC_11201)
		if !ok {
			continue
		}
		info := push.GetActivityInfo()
		if info.GetId() == ranking {
			rank, seen = info.GetData1(), true
		} else {
			page = max(page, info.GetData1())
		}
	}
	if !seen {
		t.Fatalf("no notice of ranking %d", ranking)
	}
	if page != 480 || rank != page {
		t.Errorf("resource %d: the page notifies %d, the ranking %d (it must be the page's total)", resource, page, rank)
	}
}
