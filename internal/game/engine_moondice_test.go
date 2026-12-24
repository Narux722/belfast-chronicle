package game

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_MoonDice_Ranks: the ranks are the client's (ActivityConst.BBRule).
func TestEngine_MoonDice_Ranks(t *testing.T) {
	for _, c := range []struct {
		dice []uint32
		rank int
	}{
		{[]uint32{4, 4, 4, 4, 1, 2}, 1},
		{[]uint32{2, 2, 2, 2, 2, 4}, 1},
		{[]uint32{1, 1, 1, 1, 1, 1}, 1},
		{[]uint32{1, 2, 3, 4, 5, 6}, 2},
		{[]uint32{4, 4, 4, 2, 2, 2}, 3},
		{[]uint32{3, 3, 3, 3, 4, 4}, 4},
		{[]uint32{3, 3, 3, 3, 1, 2}, 4},
		{[]uint32{4, 4, 1, 1, 1, 6}, 5},
		{[]uint32{4, 1, 1, 1, 6, 6}, 6},
		{[]uint32{1, 1, 2, 2, 3, 3}, diceNoRank},
	} {
		if got := diceRank(c.dice); got != c.rank {
			t.Errorf("%v: rank %d, want %d", c.dice, got, c.rank)
		}
	}
}

// TestEngine_MoonDice_OneADay: the dice are thrown once a day and give their rank's
// prize; the third, fifth and eighth days bring their furniture by mail, once.
func TestEngine_MoonDice_OneADay(t *testing.T) {
	const act = 30010
	config := openedDaysAgo(t, act, activityTypeMoonDice, 0)
	if ranks, mails := diceGameOf(config); len(ranks) != 7 || len(mails) != 3 {
		t.Fatalf("the row: %v, %v", ranks, mails)
	}
	withVariable(t, &throwDice, func() []uint32 { return []uint32{4, 4, 4, 1, 2, 3} })
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	throw := func() *protobuf.SC_11203 {
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(act), Cmd: proto.Uint32(1)})
	}
	left := func(now time.Time) uint32 {
		state, err := activityState(t.Context(), game.DB.Queries, c.ID, config)
		if err != nil {
			t.Fatal(err)
		}
		info := &protobuf.ACTIVITYINFO{Id: proto.Uint32(act)}
		moonDiceInfo(state, info, now)
		return info.GetData2()
	}
	furniture := map[int]uint32{3: 108, 5: 109, 8: 111}
	mailed := 0
	for day := 1; day <= 9; day++ {
		if left(time.Now()) != 1 {
			t.Fatalf("day %d: no throw left before it", day)
		}
		r := throw()
		if got := dropsOf(r.GetAwardList()); r.GetResult() != 0 || len(r.GetNumber()) != 6 || got[[2]uint32{2, 18002}] != 1 || got[[2]uint32{2, 18012}] != 1 {
			t.Fatalf("day %d: result %d, dice %v, %v", day, r.GetResult(), r.GetNumber(), got)
		}
		if left(time.Now()) != 0 || throw().GetResult() == 0 {
			t.Fatalf("day %d: thrown twice", day)
		}
		if furniture[day] != 0 {
			mailed++
		}
		if mails, err := game.DB.CountInboxMails(t.Context(), c.ID); err != nil || mails != int64(mailed) {
			t.Errorf("day %d: %d mails, want %d (%v)", day, mails, mailed, err)
		}
		// the next day
		state, err := activityState(t.Context(), game.DB.Queries, c.ID, config)
		if err != nil {
			t.Fatal(err)
		}
		state.Data3 -= 24 * 3600
		inTx(t, game, c.ID, func(tx *Tx) error { return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)) })
	}
	// the best rank's Mystery T4 Tech Packs come open: five T4 packs, none a placeholder
	throwDice = func() []uint32 { return []uint32{4, 4, 4, 4, 4, 4} }
	packs := uint32(0)
	for drop, n := range dropsOf(throw().GetAwardList()) {
		if drop[0] != 2 || mysteryPlaceholder(drop[1]) {
			t.Errorf("the best rank gives %v", drop)
		}
		packs += n
	}
	if packs != 5 {
		t.Errorf("the best rank gives %d packs, want 5", packs)
	}
	for _, prize := range []uint32{8881, 8882, 8883, 8884, 8885, 8886, 8887, 8888, 8889, 8890} {
		if len(dailyGamePrizes[prize]) == 0 {
			t.Errorf("the prize %d gives nothing", prize)
		}
	}
}
