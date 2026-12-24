package game

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_LanternQuiz_RewardsPerDay: the Lantern Quiz (game 64 of Lantern
// Festival 2024, hub 54) does not have its rewards in the client and
// gave nothing. Now it gives the EN wiki's: on day 1 two random T2 retrofit
// blueprints and 300 gold; on day 7, two series 5 Special General
// Blueprints and 300 gold. A hub with rewards in the client does not use
// the file, but for the ones the file has by hub.
func TestEngine_LanternQuiz_RewardsPerDay(t *testing.T) {
	hub, ok := miniGameHub[54]
	if !ok {
		t.Fatal("no hub 54")
	}
	day1, ok := miniGameServerStage(hub, 0)
	if !ok {
		t.Fatal("day 1 gives nothing")
	}
	var blueprints, gold uint32
	for _, d := range day1 {
		switch {
		case d.GetType() == 2 && slices.Contains([]uint32{18002, 18012, 18022, 18032}, d.GetId()):
			blueprints += d.GetNumber()
		case d.GetType() == 1 && d.GetId() == 1:
			gold += d.GetNumber()
		default:
			t.Errorf("day 1: unexpected reward %v", d)
		}
	}
	if blueprints != 2 || gold != 300 {
		t.Errorf("day 1: %d T2 blueprints and %d gold", blueprints, gold)
	}
	day7, ok := miniGameServerStage(hub, 6)
	if !ok || len(day7) != 2 || day7[0].GetId() != 42046 || day7[0].GetNumber() != 2 {
		t.Errorf("day 7: %v", day7)
	}
	if _, ok := miniGameServerStage(hub, 7); ok {
		t.Error("there is a day 8")
	}
	for id, other := range miniGameHub {
		if id == 54 || len(other.games) == 0 || len(miniGameStages(other, nil)) == 0 {
			continue
		}
		if _, ofHub := miniGameStageDrops().hubs[id]; ofHub {
			continue // the run of a hub, over the client's
		}
		if _, ok := miniGameServerStage(other, 0); ok {
			t.Errorf("hub %d has rewards in the client and also in the file", id)
		}
	}
}

// TestEngine_MinigameManjuuCampus: Manjuu Campus's game is 42 (hub 34), and its seven
// prizes are the client's. The rerun of Port Eating Contest that ran with it (game 31,
// hub 35) gives its meat, one a day: it gave Manjuu Campus's prizes over again, the two
// pieces of furniture among them.
func TestEngine_MinigameManjuuCampus(t *testing.T) {
	campus, contest := miniGameHub[34], miniGameHub[35]
	if stages := miniGameStages(campus, nil); len(stages) != 7 || stages[2][1] != 94304 || stages[6][1] != 94113 {
		t.Errorf("Manjuu Campus's prizes: %v", stages)
	}
	for day := range uint32(7) {
		drops, _ := miniGameServerStage(contest, day)
		if len(drops) != 1 || givenOf(drops, dropTypeVItem, 59847) != 1 {
			t.Errorf("day %d of the contest: %v", day+1, drops)
		}
	}
}

// TestEngine_Minigame_FushunFinalReward: Fushun's Adventure (hub 53)
// gives a Red Envelope in each stage (the 7th, inferred: without it the 25 of the
// event's last outfit aren't there) and, with the 7 completed, Fushun: its final
// reward is only in reward_display (reward 0) and the server did not give it.
func TestEngine_Minigame_FushunFinalReward(t *testing.T) {
	hub := miniGameHub[53]
	act := hub.ActID
	openFrom(t, act, activityConfigs[act].Type, 8)
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	request := func(cmd uint32) *protobuf.SC_26104 {
		client := fakeClient(c.ID)
		if err := game.handleMiniGameOperation(client, &protobuf.CS_26103{Hubid: proto.Uint32(53), Cmd: proto.Uint32(cmd), Args1: []uint32{37}}); err != nil {
			t.Fatal(err)
		}
		for _, e := range sentPackets(t, client) {
			if r, ok := e.Msg.(*protobuf.SC_26104); ok {
				return r
			}
		}
		t.Fatal("no SC_26104")
		return nil
	}
	for stage := 1; stage <= 7; stage++ {
		r := request(miniGameComplete)
		if r.GetResult() != 0 {
			t.Fatalf("stage %d: result %d", stage, r.GetResult())
		}
		envelopes := 0
		for _, d := range r.GetAwardList() {
			if d.GetType() == dropTypeVItem && d.GetId() == 60025 {
				envelopes += int(d.GetNumber())
			}
		}
		if envelopes != 1 {
			t.Errorf("stage %d: %d envelopes, expected 1", stage, envelopes)
		}
	}
	r := request(miniGameUltimate)
	if r.GetResult() != 0 || len(r.GetAwardList()) != 1 || r.GetAwardList()[0].GetType() != 4 || r.GetAwardList()[0].GetId() != 501021 {
		t.Errorf("final reward: result %d, %v (Fushun was expected)", r.GetResult(), r.GetAwardList())
	}
}
