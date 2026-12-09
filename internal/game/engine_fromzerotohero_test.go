package game

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_RequestsOfDayGiveItsReward: each daily request of 5265 gives 50
// Adventure EXP (402) and 100 Royal Coins (401) [EN wiki], in award_list and
// in the resources; the main ones give nothing.
func TestEngine_RequestsOfDayGiveItsReward(t *testing.T) {
	openTestActivity(t, 5265, activityTypeSingleEvent)
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	main := operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5265), Cmd: proto.Uint32(1), Arg1: proto.Uint32(1001)})
	if main.GetResult() != 0 || len(main.GetAwardList()) != 0 {
		t.Errorf("main 1001: result %d, rewards %v", main.GetResult(), main.GetAwardList())
	}
	day := operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5265), Cmd: proto.Uint32(2)})
	if day.GetResult() != 0 || len(day.GetNumber()) == 0 {
		t.Fatalf("the day's requests: result %d, %v", day.GetResult(), day.GetNumber())
	}
	request := operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5265), Cmd: proto.Uint32(1), Arg1: proto.Uint32(day.GetNumber()[0])})
	if request.GetResult() != 0 {
		t.Fatalf("request %d: result %d", day.GetNumber()[0], request.GetResult())
	}
	got := map[uint32]uint32{}
	for _, d := range request.GetAwardList() {
		if d.GetType() == dropTypeResource {
			got[d.GetId()] += d.GetNumber()
		}
	}
	if got[402] != 50 || got[401] != 100 {
		t.Errorf("the request's reward: %v, expected 50 of 402 and 100 of 401", got)
	}
	if res := resources(t, game, c.ID); res[402] != 50 || res[401] != 100 {
		t.Errorf("resources after the request: 402=%d 401=%d", res[402], res[401])
	}
}
