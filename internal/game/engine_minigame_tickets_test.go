package game

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// openTestHub opens a mini-game hub during the test, as an event of n days ago does.
func openTestHub(t *testing.T, id uint32, days int) miniGameHubConfig {
	t.Helper()
	hub := miniGameHub[id]
	old, existed := activityConfigs[hub.ActID]
	activityConfigs[hub.ActID] = activityConfig{ID: hub.ActID, Type: 57, ConfigID: id, // ACTIVITY_TYPE_MINIGAME
		Time: gamedata.Window{Start: time.Now().AddDate(0, 0, -days), End: time.Now().AddDate(0, 1, 0)}}
	t.Cleanup(func() {
		if activityConfigs[hub.ActID] = old; !existed {
			delete(activityConfigs, hub.ActID)
		}
	})
	return hub
}

// hubTickets are the tickets the client is told of a hub, 99 when it isn't told of it.
func hubTickets(t *testing.T, game *Game, commander, id uint32) uint32 {
	t.Helper()
	client := fakeClient(commander)
	if err := game.handleMiniGameHubs(client, &protobuf.CS_26101{}); err != nil {
		t.Fatal(err)
	}
	for _, hub := range firstOne[*protobuf.SC_26102](t, client, 26102).GetHubs() {
		if hub.GetId() == id {
			return hub.GetAvailableCnt()
		}
	}
	return 99
}

// TestEngine_MiniGame_HololiveStages: a stage of Round Up The Resistance opens with the
// three stars of its map and the stages before it, and the last two after the six.
func TestEngine_MiniGame_HololiveStages(t *testing.T) {
	openTestHub(t, hubHololiveLink, 3)
	rules := chapterStarRules()
	for _, stage := range hololiveLinkMaps { // the maps of an event the client no longer has
		if _, known := rules[stage]; !known {
			rules[stage] = [3][2]uint32{{1, 1}, {2, 20}, {3, 1}}
			t.Cleanup(func() { delete(rules, stage) })
		}
	}
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now()).ID
	pass := func(stage, sunk uint32) {
		t.Helper()
		inTx(t, game, commander, func(tx *Tx) error {
			return tx.SaveChapterProgress(tx.ctx, db.SaveChapterProgressParams{CommanderID: commander, ChapterID: stage, Progress: 100, KillBossCount: 3, KillEnemyCount: sunk, TakeBoxCount: 3})
		})
	}
	play := func() uint32 {
		t.Helper()
		client := fakeClient(commander)
		if err := game.handleMiniGameOperation(client, &protobuf.CS_26103{Hubid: proto.Uint32(hubHololiveLink), Cmd: proto.Uint32(miniGameComplete), Args1: []uint32{100, 0, 7}}); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_26104](t, client, 26104).GetResult()
	}
	check := func(when string, want uint32) {
		t.Helper()
		if got := hubTickets(t, game, commander, hubHololiveLink); got != want {
			t.Errorf("%s: %d tickets, want %d", when, got, want)
		}
	}
	check("nothing done", 0)
	if play() == 0 {
		t.Error("a locked stage is played")
	}
	pass(hololiveLinkMaps[1], 500)
	check("T2 alone", 0)
	pass(hololiveLinkMaps[0], 1)
	check("T1 without its stars", 0)
	pass(hololiveLinkMaps[0], 500)
	check("T1 and T2", 2)
	if play() != 0 {
		t.Error("the first stage is refused")
	}
	check("the first one played", 1)
	for _, stage := range hololiveLinkMaps {
		pass(stage, 500)
	}
	for left := uint32(7); left > 0; left-- {
		check("the six maps done", left)
		if play() != 0 {
			t.Errorf("a stage is refused with %d left", left)
		}
	}
	check("the eight played", 0)
}

// TestEngine_MiniGame_DecryptionAttempts: an attempt for every 200 points of the event
// ever got, up to the ones the game asks for.
func TestEngine_MiniGame_DecryptionAttempts(t *testing.T) {
	hub := openTestHub(t, hubDecryption, 3)
	page := openTestActivity(t, 30346, activityTypePTBuff)
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now()).ID
	for _, step := range []struct{ points, want uint32 }{{0, 0}, {199, 0}, {1, 1}, {1000, 6}, {100000, hub.RewardNeed}} {
		inTx(t, game, commander, func(tx *Tx) error {
			return tx.grantDrops(configDrops([][]uint32{{dropTypeResource, decryptionPT, max(step.points, 1)}})[:min(step.points, 1)])
		})
		if got := hubTickets(t, game, commander, hubDecryption); got != step.want {
			t.Errorf("%d points in all: %d attempts, want %d", stateOf(t, game, commander, page).Data1, got, step.want)
		}
	}
}

// TestEngine_MiniGame_EveryHubCanBePlayed: a hub without daily tickets has something
// that gives them.
func TestEngine_MiniGame_EveryHubCanBePlayed(t *testing.T) {
	own := map[uint32]string{
		hubHololiveLink: "its maps", hubDecryption: "its points",
		48: "its activity's rounds, which the client counts without the hub (LaunchBallActivityMgr)",
	}
	for id, hub := range miniGameHub {
		if hub.RebornTimes == 0 && hub.RewardNeed > 0 && miniGameKeyItems()[hub.ActID] == 0 && own[id] == "" {
			t.Errorf("nothing gives the tickets of the hub %d (activity %d)", id, hub.ActID)
		}
	}
}

// TestEngine_MiniGame_TowerKeepsItsRecords: the best height of an album and score of a
// map stay, and an album's prize is given once, when its last step is reached.
func TestEngine_MiniGame_TowerKeepsItsRecords(t *testing.T) {
	const tower = 13
	hub := openTestHub(t, miniGames[tower].HubID, 3)
	steps, drops := towerAlbum(miniGames[tower], 1)
	if len(steps) == 0 || len(drops) == 0 {
		t.Fatalf("the first album: %v, %v", steps, drops)
	}
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now()).ID
	op := func(args ...uint32) *protobuf.SC_26104 {
		t.Helper()
		client := fakeClient(commander)
		if err := game.handleMiniGameOperation(client, &protobuf.CS_26103{Hubid: proto.Uint32(hub.ID), Cmd: proto.Uint32(miniGameSpecial), Args1: append([]uint32{tower}, args...)}); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_26104](t, client, 26104)
	}
	entry := func(list, key uint32) (uint32, uint32) {
		t.Helper()
		for _, kept := range op(miniGameRequestFetch).GetData().GetDate1KeyValueList() {
			for _, value := range kept.GetValueList() {
				if kept.GetKey() == list && value.GetKey() == key {
					return value.GetValue(), value.GetValue2()
				}
			}
		}
		return 0, 0
	}
	top := steps[len(steps)-1]
	op(towerHeight, top-1, 1)
	op(towerHeight, 3, 1)
	op(towerScore, 700, 2)
	op(towerScore, 300, 2)
	if _, height := entry(towerAlbums, 1); height != top-1 {
		t.Errorf("the height kept is %d, want %d", height, top-1)
	}
	if score, _ := entry(towerScores, 2); score != 700 {
		t.Errorf("the score kept is %d, want 700", score)
	}
	if reply := op(towerClaim, 1); reply.GetResult() == 0 {
		t.Error("an album is claimed below its last step")
	}
	op(towerHeight, top, 1)
	if reply := op(towerClaim, 1); reply.GetResult() != 0 || len(reply.GetAwardList()) != len(drops) {
		t.Errorf("the album: %v, want %v", reply, drops)
	}
	if claimed, height := entry(towerAlbums, 1); claimed != 1 || height != top {
		t.Errorf("after claiming it: %d, %d", claimed, height)
	}
	if reply := op(towerClaim, 1); reply.GetResult() == 0 {
		t.Error("an album is claimed twice")
	}
}

// TestEngine_Shrine_CardsAreHeld: a card a day, up to seven, that stays until sent; each
// gives the commander two visits, which stay too.
func TestEngine_Shrine_CardsAreHeld(t *testing.T) {
	checked := 0
	for id, cards := range miniGames {
		if cards.Type != miniGameTypeShrineShips || len(cards.shrineBuffs) == 0 {
			continue
		}
		wishes := miniGameConfig{}
		for _, other := range miniGameHub[cards.HubID].games {
			if miniGames[other].Type == miniGameTypeShrine {
				wishes = miniGames[other]
			}
		}
		if wishes.ID == 0 {
			t.Errorf("the shrine %d has no commander's wish", id)
			continue
		}
		checked++
		openTestHub(t, cards.HubID, 2) // the third day
		game := newGame(t)
		commander := newTestCommander(t, game.DB, time.Now()).ID
		inTx(t, game, commander, func(tx *Tx) error { return tx.AddResource(ResourceGold, 10000) })
		op := func(config miniGameConfig, args ...uint32) (uint32, error) {
			var left uint32
			_, _, err := game.commit(t.Context(), commander, func(tx *Tx) error {
				data, err := miniGameSpecialOp(tx, config, true, append([]uint32{config.ID}, args...), time.Now())
				if err == nil && len(data.GetDatas()) > 0 {
					left = data.GetDatas()[0]
				}
				return err
			})
			return left, err
		}
		count := func(config miniGameConfig) uint32 {
			t.Helper()
			left, err := op(config, miniGameRequestFetch)
			if err != nil {
				t.Fatal(err)
			}
			return left
		}
		if count(cards) != 3 || count(wishes) != 0 {
			t.Errorf("shrine %d, the third day: %d cards and %d visits, want 3 and 0", id, count(cards), count(wishes))
		}
		for slot := uint32(1); slot <= 3; slot++ {
			if _, err := op(cards, miniGameRequestSave, cards.shrineBuffs[0], slot, slot); err != nil {
				t.Errorf("shrine %d, card %d: %v", id, slot, err)
			}
		}
		if _, err := op(cards, miniGameRequestSave, cards.shrineBuffs[0], 4, 4); err == nil {
			t.Errorf("shrine %d: a fourth card the third day", id)
		}
		if count(cards) != 0 || count(wishes) != 3*wishes.shrineVisits() {
			t.Errorf("shrine %d, three sent: %d cards and %d visits", id, count(cards), count(wishes))
		}
		if _, err := op(wishes, miniGameRequestSave, wishes.shrineBuffs[0]); err != nil || count(wishes) != 3*wishes.shrineVisits()-1 {
			t.Errorf("shrine %d, a wish: %v, %d visits left", id, err, count(wishes))
		}
	}
	if checked == 0 {
		t.Fatal("no shrine with cards")
	}
}
