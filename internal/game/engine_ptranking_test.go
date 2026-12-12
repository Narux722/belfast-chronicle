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

	"github.com/ggmolly/belfast/internal/gamedata"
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

// TestEngine_EventPT_MissionsOfRankingOnly: "Earn a total of 1,000
// Investigation Funds" (27610, sub type 1001, resource 750) counts the total
// of the resource's ranking (51157) when no PT page has it: the game shows
// the mission done from there, and its claim was refused with progress 0.
func TestEngine_EventPT_MissionsOfRankingOnly(t *testing.T) {
	const ranking, mission, resource, earned = 51157, 27610, 750, 1200
	now := time.Now()
	old, ok := activityConfigs[ranking]
	config, known := taskConfigs[mission]
	if !ok || !known {
		t.Fatal("no ranking 51157 or no mission 27610 in the tables")
	}
	open := old
	open.Time = gamedata.Window{Start: now.Add(-time.Hour), End: now.Add(time.Hour)}
	activityConfigs[ranking] = open
	t.Cleanup(func() { activityConfigs[ranking] = old })

	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	progress := func() uint32 {
		got, computed, err := clientTaskProgress(t.Context(), game.DB.Queries, c.ID, config, now)
		if err != nil || !computed {
			t.Fatalf("progress %d, computed %t, %v", got, computed, err)
		}
		return got
	}
	if got := progress(); got != 0 {
		t.Errorf("nothing earned: %d", got)
	}
	if _, _, err := game.commit(t.Context(), c.ID, func(tx *Tx) error { return tx.creditResourcePT(resource, earned) }); err != nil {
		t.Fatal(err)
	}
	if got := progress(); got != earned {
		t.Errorf("%d earned, the mission counts %d", earned, got)
	}
}
