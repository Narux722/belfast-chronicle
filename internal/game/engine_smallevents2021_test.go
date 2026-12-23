package game

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// pageInfo is an activity as the client gets it.
func pageInfo(t *testing.T, game *Game, commander uint32, config activityConfig) *protobuf.ACTIVITYINFO {
	t.Helper()
	var info *protobuf.ACTIVITYINFO
	inTx(t, game, commander, func(tx *Tx) error {
		state, err := activityState(tx.ctx, tx.Queries, commander, config)
		if err != nil {
			return err
		}
		lists, err := activityKeyValues(tx.ctx, tx.Queries, commander)
		if err != nil {
			return err
		}
		info, err = wholeActivityInfo(tx.ctx, tx.Queries, commander, config, state, 0, nil, lists, time.Now())
		return err
	})
	return info
}

func pageClaim(activity, cmd, arg1, arg2 uint32) *protobuf.CS_11202 {
	return &protobuf.CS_11202{ActivityId: proto.Uint32(activity), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(arg1), Arg2: proto.Uint32(arg2)}
}

// TestEngine_ManjuuCreamery: the ingredients of the campaign's bosses and of Mirror
// Involution's reach the page, its steps are claimed in order, and the four that ask
// what to add keep the pick, which the page draws.
func TestEngine_ManjuuCreamery(t *testing.T) {
	const ingredients, saratoga = 200, 107037
	page := openOldActivity(t, activityConfig{ID: 984, Type: activityTypePizzaPT, ConfigID: 984, ConfigData: json.RawMessage(`[6, 8, 11, 14]`)})
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	for expedition, want := range map[uint32]uint32{301000: 70, 1305000: 170, 1522013: 110, 1524013: 160, 1401000: 0, 1525001: 0} {
		got := uint32(0)
		for _, drop := range eventPTTableDrops(expedition, 1, time.Now()) {
			if drop.GetType() == dropTypeResource && drop.GetId() == ingredients {
				got += drop.GetNumber()
			}
		}
		if got != want {
			t.Errorf("expedition %d gives %d ingredients, want %d", expedition, got, want)
		}
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops([]*protobuf.DROPINFO{dropInfo(dropTypeResource, ingredients, 22000)})
	})
	if got := pageInfo(t, game, c.ID, page).GetData1(); got != 22000 {
		t.Fatalf("the page counts %d", got)
	}
	row := eventPages().pts[page.ConfigID]
	picks := map[int]uint32{5: 2, 7: 3, 10: 1, 13: 2}
	outfits := uint32(0)
	for i, target := range row.Target {
		if pick := picks[i]; pick != 0 {
			if operate(t, game, c.ID, pageClaim(page.ID, 1, target, 0)).GetResult() == 0 {
				t.Errorf("step %d claimed without saying what to add", i+1)
			}
		}
		reply := operate(t, game, c.ID, pageClaim(page.ID, 1, target, picks[i]))
		if reply.GetResult() != 0 {
			t.Fatalf("step %d: %d", i+1, reply.GetResult())
		}
		outfits += givenOf(reply.GetAwardList(), dropTypeSkin, saratoga)
	}
	info := pageInfo(t, game, c.ID, page)
	if !slices.Equal(info.GetData2List(), []uint32{2, 3, 1, 2}) || len(info.GetData1List()) != len(row.Target) || outfits != 1 {
		t.Errorf("picks %v, %d steps, Saratoga's outfit %d times", info.GetData2List(), len(info.GetData1List()), outfits)
	}
}

// TestEngine_LuckOfTheDraw: fourteen vouchers empty the wheel, and it gives as many of
// each prize as the client says it has, never one more.
func TestEngine_LuckOfTheDraw(t *testing.T) {
	const voucher = 59239
	data := json.RawMessage(`[[[1, 1, 96144], [2, 2, 96145], [3, 3, 96146], [4, 4, 96147], [5, 4, 96148]], 96149]`)
	wheel := openOldActivity(t, activityConfig{ID: 4120, Type: activityTypeShakeBeads, ConfigID: voucher, ConfigData: data})
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	if operate(t, game, c.ID, pageClaim(wheel.ID, 1, 0, 0)).GetResult() == 0 {
		t.Error("a draw without a voucher")
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops([]*protobuf.DROPINFO{dropInfo(dropTypeVItem, voucher, 15)})
	})
	info := pageInfo(t, game, c.ID, wheel)
	if info.GetData1() != 15 || len(info.GetDate1KeyValueList()) != 1 {
		t.Fatalf("%d draws, lists %v", info.GetData1(), info.GetDate1KeyValueList())
	}
	out := map[uint32]uint32{}
	for range 14 {
		reply := operate(t, game, c.ID, pageClaim(wheel.ID, 1, 0, 0))
		if reply.GetResult() != 0 || len(reply.GetNumber()) != 1 {
			t.Fatalf("draw: %v", reply)
		}
		out[reply.GetNumber()[0]]++
	}
	if operate(t, game, c.ID, pageClaim(wheel.ID, 1, 0, 0)).GetResult() == 0 {
		t.Error("a draw from an empty wheel")
	}
	if operate(t, game, c.ID, pageClaim(wheel.ID, 2, 0, 0)).GetResult() == 0 {
		t.Error("the Japanese prize for emptying it")
	}
	info = pageInfo(t, game, c.ID, wheel)
	for number, want := range map[uint32]uint32{1: 1, 2: 2, 3: 3, 4: 4, 5: 4} {
		shown := uint32(0)
		for _, entry := range info.GetDate1KeyValueList()[0].GetValueList() {
			if entry.GetKey() == number {
				shown = entry.GetValue()
			}
		}
		if out[number] != want || shown != want {
			t.Errorf("ball %d: %d out, %d shown, want %d", number, out[number], shown, want)
		}
	}
	if info.GetData1() != 1 {
		t.Errorf("%d draws left, want 1", info.GetData1())
	}
}

// TestEngine_MiniGamesOf2021: what a day of each gives, over what a later run of the
// same game gave, and the piece of Azur Anthem's collection only its game has.
func TestEngine_MiniGamesOf2021(t *testing.T) {
	give := func(hub uint32) (all []*protobuf.DROPINFO) {
		for stage := range miniGameHub[hub].RewardNeed {
			drops, _ := miniGameServerStage(miniGameHub[hub], stage)
			all = append(all, drops...)
		}
		return all
	}
	if got := givenOf(give(19), dropTypeVItem, 70092); got != 1 {
		t.Errorf("Manjuu Meet n' Greet gives %d profiles of Mami Futami", got)
	}
	if got := givenOf(give(24), dropTypeVItem, 59842); got != 7 {
		t.Errorf("Port Eating Contest gives %d pieces of meat", got)
	}
	if ramen := give(22); givenOf(ramen, dropTypeFurniture, 205) != 1 || givenOf(ramen, dropTypeFurniture, 206) != 0 {
		t.Errorf("Cup Ramen Connoisseur's days: %v (its table is the final prize)", ramen)
	}
	if row := puzzleClueRows()[4058]; len(row.Complete) != 1 || row.Complete[0][0] != dropTypeFurniture {
		t.Error("the fourteen profiles give no trophy")
	}
}

// always is a table read once that says the same each time.
func always[T any](value T) func() T { return func() T { return value } }

// TestEngine_AzurAnthem_EyesOnMe: with the game's settings of 2021, a full gauge puts
// one of the three effects of Azur Anthem, any of them, once a sortie.
func TestEngine_AzurAnthem_EyesOnMe(t *testing.T) {
	template := chapterTemplates[1540001]
	if template == nil {
		t.Fatal("no chapter 1540001")
	}
	old := feverRules
	t.Cleanup(func() { feverRules = old })
	rules := old()
	rules.buffs = []uint32{8765, 8767, 8769}
	feverRules = always(rules)
	came := map[uint32]int{}
	for range 200 {
		info := newChapter(template, sortieFleets{}, uint32(time.Now().Unix()))
		info.KillCount = proto.Uint32(rules.count)
		session := &chapterSession{template: template, info: info}
		if !session.startFever() || session.startFever() || len(info.GetBuffList()) != 1 {
			t.Fatalf("the gauge full: %v", info.GetBuffList())
		}
		came[buffWinEvents(session)[0].Target]++
	}
	for _, buff := range rules.buffs {
		if came[buff] < 30 {
			t.Errorf("effect %d came %d times of 200", buff, came[buff])
		}
	}
}
