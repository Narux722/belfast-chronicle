package game

// The map's daily quotas.

import (
	"sort"
	"testing"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestOracle_Maps_QuotasOfDay: the engine applies the client's quotas
// (model/proxy/dailylevelproxy.lua GetRestEliteCount: gameset elite_quota −
// the day's victories on hard maps; model/vo/chapter.lua enoughTimes2Start:
// the day's victories < count) and sends them in SC_13201 on login
// (elite_expedition_count, chapter_count_list).
func TestOracle_Maps_QuotasOfDay(t *testing.T) {
	official(t)
	quotasOfDay(t, nil)
}

// quotasOfDay checks the quotas with a new commander; afterwards (if not
// nil) it goes on from that state: refusal of the sortie to the hard chapter
// and SC_13201 on login.
func quotasOfDay(t *testing.T, after func(hardRefusal func() string, onEnter func() *protobuf.SC_13201)) {
	t.Helper()
	if eliteQuota() != 3 {
		t.Fatalf("gameset elite_quota = %d, client 9.3.397 has 3", eliteQuota())
	}
	rules := chapterQuotaRules()
	ids := make([]uint32, 0, len(rules))
	for id := range rules {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	var hard, sp uint32
	for _, id := range ids {
		if chapterTemplates[id] == nil {
			continue
		}
		if rules[id].elite && rules[id].count == 0 && hard == 0 {
			hard = id
		}
		if !rules[id].elite && rules[id].count == 1 && sp == 0 {
			sp = id
		}
	}
	if hard == 0 || sp == 0 {
		t.Fatalf("no hard chapter (%d) or with count 1 (%d)", hard, sp)
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	ctx := t.Context()
	victories := func(chapter, today uint32) {
		p := db.ChapterProgress{CommanderID: c.ID, ChapterID: chapter, TodayDefeatCount: today, DefeatCount: today}
		if err := game.DB.SaveChapterProgress(ctx, db.SaveChapterProgressParams(p)); err != nil {
			t.Fatal(err)
		}
	}
	refusal := func(chapter uint32) string {
		r, err := sortieQuotaRefusal(ctx, game.DB.Queries, c.ID, chapterTemplates[chapter])
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	victories(hard, 2)
	victories(sp, 0)
	if r := refusal(hard); r != "" {
		t.Errorf("hard with 2 victories today: refused (%s); 1 is left", r)
	}
	if r := refusal(sp); r != "" {
		t.Errorf("SP without victories today: refused (%s)", r)
	}
	victories(hard, 3)
	victories(sp, 1)
	if r := refusal(hard); r == "" {
		t.Error("hard with 3 victories today: the client does not sortie (common_elite_no_quota)")
	}
	if r := refusal(sp); r == "" {
		t.Error("SP with 1 victory today: the client does not sortie (enoughTimes2Start)")
	}
	msg := &protobuf.SC_13201{}
	if err := fillDailyQuotas(ctx, game.DB.Queries, c.ID, msg, true); err != nil {
		t.Fatal(err)
	}
	if msg.GetEliteExpeditionCount() != 3 || len(msg.GetChapterCountList()) != 1 || msg.GetChapterCountList()[0].GetId() != sp || msg.GetChapterCountList()[0].GetCount() != 1 {
		t.Errorf("SC_13201 on login: elite %d, chapters %v; expected 3 and [%d: 1]", msg.GetEliteExpeditionCount(), msg.GetChapterCountList(), sp)
	}
	other := &protobuf.SC_13201{}
	if err := fillDailyQuotas(ctx, game.DB.Queries, c.ID, other, false); err != nil {
		t.Fatal(err)
	}
	if len(other.GetChapterCountList()) != 0 || other.GetEliteExpeditionCount() != 3 {
		t.Errorf("SC_13201 after login: the game adds chapter_count_list to its own; %v was sent", other.GetChapterCountList())
	}
	if after != nil {
		after(func() string { return refusal(hard) }, func() *protobuf.SC_13201 {
			msg := &protobuf.SC_13201{}
			if err := fillDailyQuotas(ctx, game.DB.Queries, c.ID, msg, true); err != nil {
				t.Fatal(err)
			}
			return msg
		})
	}
}
