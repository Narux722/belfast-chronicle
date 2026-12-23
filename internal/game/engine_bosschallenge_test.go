package game

// The Custom Challenge of the boss battle events (bosschallenge.go).

import (
	"math"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestOracle_BossChallenge_Tables: every challenge the client has a page for has
// one reward a mark and abilities that add to the score.
func TestOracle_BossChallenge_Tables(t *testing.T) {
	pages := 0
	for id, config := range actBossConfigs() {
		if config.ExtraChallenge == 0 {
			continue
		}
		pages++
		challenge, ok := bossChallenges()[config.ExtraChallenge]
		if !ok || challenge.Stage == 0 || len(challenge.Targets) != 33 || len(challenge.Rewards) != 33 || len(challenge.Score) != 6 || !slices.IsSorted(challenge.Targets) {
			t.Fatalf("event boss %d: the challenge %d is %+v", id, config.ExtraChallenge, challenge)
		}
		if len(resolveMysteryDrops(configDrops(challenge.Rewards))) == 0 {
			t.Errorf("event boss %d: no reward", id)
		}
		for _, buff := range challenge.Buffs {
			if bonus := bossChallengeBonus()[buff]; bonus < 0.03 || bonus > 0.1 {
				t.Errorf("the ability %d adds %v", buff, bonus)
			}
		}
	}
	if pages != 5 {
		t.Errorf("%d event bosses with a challenge", pages)
	}
}

// TestEngine_BossChallenge_Score: the scores of four battles recorded in the
// official game, by the time left on their clocks, the ships sunk and the
// abilities chosen, which their screens add up to.
func TestEngine_BossChallenge_Score(t *testing.T) {
	challenge := bossChallenges()[2]
	all := challenge.Buffs
	without := func(out ...uint32) []uint32 {
		return slices.DeleteFunc(slices.Clone(all), func(buff uint32) bool { return slices.Contains(out, buff) })
	}
	for _, battle := range []struct {
		seconds, sunk, bonus, score uint32
		buffs                       []uint32
	}{
		{45, 0, 66, 10626, without(1001, 1004, 1012, 1013, 1015, 101801)},
		{83, 1, 61, 9527, without(1001, 1004, 1012, 1013, 1014, 1015, 101801)},
		{63, 1, 99, 11994, all},
		{54, 2, 96, 11436, without(101801)},
	} {
		bonus := 0.0
		for _, buff := range battle.buffs {
			bonus += bossChallengeBonus()[buff]
		}
		if math.Round(bonus*100) != float64(battle.bonus) {
			t.Fatalf("the abilities of the battle of %d add %.0f %%, want %d", battle.score, bonus*100, battle.bonus)
		}
		if got := challenge.score(battle.seconds, battle.sunk, battle.buffs); absDiff(got, battle.score) > 25 {
			t.Errorf("%d s, %d sunk, +%d %%: %d, the recording's %d", battle.seconds, battle.sunk, battle.bonus, got, battle.score)
		}
	}
}

// TestEngine_BossChallenge_Rewards: a battle won gives the rewards of the marks
// its score reaches, each once; a worse one, none; a better one, only the ones
// between; a lost one, no score. The page keeps the best score and the abilities
// last chosen at the next login, and starts from nothing whatever an earlier
// version kept.
func TestEngine_BossChallenge_Rewards(t *testing.T) {
	const page = 5178 // Spring Festive Fiasco
	config := openTestActivity(t, page, activityTypeBossBattleMark2)
	challenge := bossChallenges()[actBossConfigs()[config.ConfigID].ExtraChallenge]
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	if err := game.DB.SaveActivity(t.Context(), db.SaveActivityParams{CommanderID: c.ID, ActivityID: page, Data1: 3_000_000}); err != nil {
		t.Fatal(err)
	}
	var fleet []uint32
	inTx(t, game, c.ID, func(tx *Tx) error {
		for range 3 {
			ship, err := tx.AddShip(101171)
			if err != nil {
				return err
			}
			fleet = append(fleet, ship.GetId())
		}
		return nil
	})
	login := func() *protobuf.ACTIVITYINFO {
		t.Helper()
		list, err := game.activityList(t.Context(), c)
		if err != nil {
			t.Fatal(err)
		}
		for _, info := range list.GetActivityList() {
			if info.GetId() == page {
				return info
			}
		}
		t.Fatal("the page isn't listed")
		return nil
	}
	// fight wins (or not) a battle and gives its rewards and the score the client hears
	fight := func(seconds, sunk, rank uint32, buffs ...uint32) ([]*protobuf.DROPINFO, uint32) {
		t.Helper()
		client := fakeClient(c.ID)
		if err := game.handleBeginStage(client, &protobuf.CS_40001{System: proto.Uint32(systemActBossSP), Data: proto.Uint32(challenge.Stage), Data2: buffs, ShipIdList: fleet}); err != nil {
			t.Fatal(err)
		}
		if r := firstOne[*protobuf.SC_40002](t, client, 40002); r.GetResult() != 0 {
			t.Fatalf("the battle doesn't start: %d", r.GetResult())
		}
		finish := &protobuf.CS_40003{System: proto.Uint32(systemActBossSP), Data: proto.Uint32(challenge.Stage), Score: proto.Uint32(rank), TotalTime: proto.Uint32(seconds)}
		for i, id := range fleet {
			rest := uint32(fullHP)
			if uint32(i) < sunk {
				rest = 0
			}
			finish.Statistics = append(finish.Statistics, &protobuf.STATISTICSINFO{ShipId: proto.Uint32(id), HpRest: proto.Uint32(rest), DamageCaused: proto.Uint32(1_000_000)})
		}
		client = fakeClient(c.ID)
		if err := game.handleFinishStage(client, finish); err != nil {
			t.Fatal(err)
		}
		point := uint32(0)
		for _, sent := range sentPackets(t, client) {
			if message, ok := sent.Msg.(*protobuf.SC_26033); ok {
				point = message.GetPoint()
			}
		}
		return firstOne[*protobuf.SC_40004](t, client, 40004).GetDropInfo(), point
	}
	amount := func(drops []*protobuf.DROPINFO, kind, id uint32) uint32 {
		total := uint32(0)
		for _, drop := range drops {
			if drop.GetType() == kind && drop.GetId() == id {
				total += drop.GetNumber()
			}
		}
		return total
	}

	if info := login(); info.GetData1() != 0 || len(info.GetData2List()) != 0 {
		t.Errorf("before any battle the page has the score %d and the abilities %v", info.GetData1(), info.GetData2List())
	}
	if drops, point := fight(100, 0, scoreC, 1001); len(drops) != 0 || point != 0 {
		t.Errorf("a lost battle gives %v and the score %d", drops, point)
	}
	// 6050 points: the marks up to 6000, five of them of coins
	drops, point := fight(100, 0, scoreS)
	if want := challenge.score(100, 0, nil); point != want || want < 6000 || want >= 6250 {
		t.Fatalf("the score is %d (%d)", point, want)
	}
	gold := uint32(0)
	for i, target := range challenge.Targets {
		if reward := challenge.Rewards[i]; target <= point && reward[0] == dropTypeResource && reward[1] == ResourceGold {
			gold += reward[2]
		}
	}
	if got := amount(drops, dropTypeResource, ResourceGold); got != gold || gold == 0 || resources(t, game, c.ID)[ResourceGold] < gold {
		t.Errorf("%d coins, want %d", got, gold)
	}
	if drops, _ := fight(100, 0, scoreS); len(drops) != 0 {
		t.Errorf("the same score again gives %v", drops)
	}
	// more abilities, one that isn't the event's and one twice
	drops, point = fight(100, 1, scoreA, 1001, 1002, 1019, 1002, 1007)
	if want := challenge.score(100, 1, []uint32{1001, 1002, 1007}); point != want {
		t.Errorf("the score is %d (%d)", point, want)
	}
	var want [][]uint32
	for i, target := range challenge.Targets {
		if target > 6000 && target <= point {
			want = append(want, challenge.Rewards[i])
		}
	}
	if len(want) < 4 || len(drops) != len(resolveMysteryDrops(configDrops(want))) || amount(drops, dropTypeResource, ResourceGold) != 0 {
		t.Errorf("from 6050 to %d it gives %v, want %v", point, drops, want)
	}
	best := point
	if drops, point := fight(200, 0, scoreS, 1010); len(drops) != 0 || point >= best {
		t.Errorf("a worse one gives %v and the score %d", drops, point)
	}
	if info := login(); info.GetData1() != best || !slices.Equal(info.GetData2List(), []uint32{1010}) {
		t.Errorf("at login the page has the score %d (%d) and the abilities %v", info.GetData1(), best, info.GetData2List())
	}
}
