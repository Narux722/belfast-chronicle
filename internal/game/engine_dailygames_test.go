package game

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// openedDaysAgo opens an activity whose window started days before today.
func openedDaysAgo(t *testing.T, id, kind uint32, days int) activityConfig {
	t.Helper()
	config := openTestActivity(t, id, kind)
	start := periodStart(time.Now(), day).AddDate(0, 0, -days)
	config.Time = gamedata.Window{Start: start, End: start.AddDate(1, 0, 0)}
	activityConfigs[id] = config
	return config
}

// dropsOf are drops by type and id.
func dropsOf(drops []*protobuf.DROPINFO) map[[2]uint32]uint32 {
	out := map[[2]uint32]uint32{}
	for _, drop := range drops {
		out[[2]uint32{drop.GetType(), drop.GetId()}] += drop.GetNumber()
	}
	return out
}

// TestEngine_DailyGames_Pairs: Sparkling Battle Star (30198) gives a prize for each day
// that has come, in order and also the ones missed, the 18 stars in all and the item of
// San Diego's retrofit with the last; a round with none left only keeps a better time.
func TestEngine_DailyGames_Pairs(t *testing.T) {
	const act, star, mic = 30198, 59748, 59749
	config := openedDaysAgo(t, act, activityTypeLinkLink, 2)
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	round := func(taking, millis uint32) *protobuf.SC_11203 {
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(act), Cmd: proto.Uint32(1), Arg1: proto.Uint32(taking), Arg2: proto.Uint32(millis)})
	}
	if r := round(2, 9000); r.GetResult() == 0 {
		t.Error("the second prize before the first")
	}
	for day, stars := range []uint32{1, 1, 1} {
		r := round(uint32(day)+1, 9000-uint32(day))
		if got := dropsOf(r.GetAwardList()); r.GetResult() != 0 || got[[2]uint32{8, star}] != stars || len(got) != 1 {
			t.Fatalf("day %d: result %d, %v", day+1, r.GetResult(), got)
		}
	}
	if r := round(4, 8000); r.GetResult() == 0 {
		t.Error("the fourth day's prize on the third")
	}
	if r := round(3, 7000); r.GetResult() != 0 || len(r.GetAwardList()) != 0 {
		t.Errorf("a round for the record: result %d, %v", r.GetResult(), r.GetAwardList())
	}
	if r := round(3, 7500); r.GetResult() != 0 {
		t.Errorf("a slower round: result %d", r.GetResult())
	}
	if state := stateOf(t, game, c.ID, config); state.Data1 != 0 || state.Data2 != 3 || state.Data4 != 7000 {
		t.Errorf("after three days: %+v", state)
	}
	openedDaysAgo(t, act, activityTypeLinkLink, 30)
	for day, stars := range []uint32{1, 2, 3, 9} {
		r := round(uint32(day)+4, 7000)
		got := dropsOf(r.GetAwardList())
		last := uint32(0)
		if day == 3 {
			last = 1
		}
		if r.GetResult() != 0 || got[[2]uint32{8, star}] != stars || got[[2]uint32{2, mic}] != last {
			t.Errorf("day %d: result %d, %v", day+4, r.GetResult(), got)
		}
	}
	if r := round(8, 7000); r.GetResult() == 0 {
		t.Error("an eighth prize of seven")
	}
	if state := stateOf(t, game, c.ID, config); state.Data1 != 1 || state.Data2 != 7 {
		t.Errorf("with the seven: %+v", state)
	}
	// the page counts the days from data3
	info := &protobuf.ACTIVITYINFO{}
	dailyGameInfo(config, stateOf(t, game, c.ID, config), info, time.Now())
	if got := time.Unix(int64(info.GetData3()), 0); !got.Equal(config.Time.Start) {
		t.Errorf("the days start at %v, want %v", got, config.Time.Start)
	}
}

// TestEngine_DailyGames_Cards: the outfits of the two games of cards come with the last
// day's card: ten for Flower Festival, seven for the mooncakes.
func TestEngine_DailyGames_Cards(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	for act, want := range map[uint32]struct{ days, item, skin uint32 }{30077: {10, 59771, 306031}, 30216: {7, 59925, 301181}} {
		openedDaysAgo(t, act, activityTypeCardPairs, 30)
		for day := uint32(1); day <= want.days; day++ {
			r := operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(act), Cmd: proto.Uint32(1), Arg1: proto.Uint32(day), Arg2: proto.Uint32(5000)})
			got := dropsOf(r.GetAwardList())
			if r.GetResult() != 0 || got[[2]uint32{8, want.item}] != 1 || (got[[2]uint32{7, want.skin}] == 1) != (day == want.days) {
				t.Errorf("%d, day %d: result %d, %v", act, day, r.GetResult(), got)
			}
		}
	}
}

// TestEngine_DailyGames_Lot: Happy New Year 2019 (30049) and, a year later, the divination
// of the Naval Base New Year Festival (30299) draw one lot a day, which the page has as
// today's until the day changes, and give Cygnet's outfit at seven, once.
func TestEngine_DailyGames_Lot(t *testing.T) {
	for _, act := range []uint32{30049, 30299} {
		t.Run(fmt.Sprint(act), func(t *testing.T) { testDailyLot(t, act) })
	}
}

func testDailyLot(t *testing.T, act uint32) {
	const outfit = 201103
	config := openTestActivity(t, act, activityTypeLotteryAward)
	lots, goals := lotsOf(config)
	total := uint32(0)
	for _, lot := range lots {
		total += lot.chance
		if len(dailyGamePrizes[lot.prize]) == 0 {
			t.Errorf("lot %d gives nothing", lot.number)
		}
	}
	if len(lots) != 3 || total != 10000 || len(goals) != 1 || goals[0].draws != 7 {
		t.Fatalf("lots %v, goals %v", lots, goals)
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	ask := func(cmd, arg uint32) *protobuf.SC_11203 {
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(act), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(arg)})
	}
	shown := func(now time.Time) uint32 {
		info := &protobuf.ACTIVITYINFO{Data2: proto.Uint32(stateOf(t, game, c.ID, config).Data2)}
		dailyGameInfo(config, stateOf(t, game, c.ID, config), info, now)
		return info.GetData2()
	}
	for draw := uint32(1); draw <= 7; draw++ {
		if r := ask(2, 7); r.GetResult() == 0 {
			t.Errorf("the outfit with %d draws", draw-1)
		}
		r := ask(1, 0)
		if r.GetResult() != 0 || len(r.GetNumber()) != 1 || !slices.ContainsFunc(lots, func(lot lot) bool { return lot.number == r.GetNumber()[0] }) || len(r.GetAwardList()) != 3 {
			t.Fatalf("draw %d: result %d, lot %v, %v", draw, r.GetResult(), r.GetNumber(), r.GetAwardList())
		}
		if ask(1, 0).GetResult() == 0 {
			t.Errorf("two lots on day %d", draw)
		}
		if now := time.Now(); shown(now) != r.GetNumber()[0] || shown(now.AddDate(0, 0, 1)) != 0 {
			t.Errorf("day %d shows the lot %d, and %d the next one", draw, shown(now), shown(now.AddDate(0, 0, 1)))
		}
		// the next day
		state := stateOf(t, game, c.ID, config)
		state.Data3 -= 24 * 3600
		inTx(t, game, c.ID, func(tx *Tx) error { return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)) })
	}
	if got := dropsOf(ask(2, 7).GetAwardList()); got[[2]uint32{7, outfit}] != 1 {
		t.Errorf("seven draws give %v", got)
	}
	if ask(2, 7).GetResult() == 0 {
		t.Error("the outfit twice")
	}
}
