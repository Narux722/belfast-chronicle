package game

// Reverse Pac-Man (type 137).

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// openPacman opens 51131 during the test.
func openPacman(t *testing.T) activityConfig {
	t.Helper()
	const act = 51131
	old, existed := activityConfigs[act]
	if !existed || old.Type != activityTypeReversePacman {
		t.Fatalf("51131: %+v, the client says type 137", old)
	}
	open := old
	open.Time = gamedata.Window{Always: true}
	activityConfigs[act] = open
	t.Cleanup(func() { activityConfigs[act] = old })
	return open
}

// operateTestPacman sends a CS_11202 to 51131 and returns the answer.
func operateTestPacman(t *testing.T, game *Game, commanderID, cmd, arg1, arg2 uint32) *protobuf.SC_11203 {
	t.Helper()
	client := fakeClient(commanderID)
	if err := game.handleActivityOperation(client, &protobuf.CS_11202{ActivityId: proto.Uint32(51131), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(arg1), Arg2: proto.Uint32(arg2)}); err != nil {
		t.Fatal(err)
	}
	return firstOne[*protobuf.SC_11203](t, client, 11203)
}

// listPacman is a key-value list of the commander's 51131.
func listPacman(t *testing.T, game *Game, commanderID, list uint32) map[uint32]uint32 {
	t.Helper()
	lists, err := activityKeyValues(context.Background(), game.DB.Queries, commanderID)
	if err != nil {
		t.Fatal(err)
	}
	m := map[uint32]uint32{}
	for _, e := range lists[51131][list] {
		m[e.GetKey()] = e.GetValue()
	}
	return m
}

// TestOracle_Pacman_Hire: the event's items (virtual 103 of 51131) go to its
// bag (data1KeyValueList[1]) and the game receives the page again
// (SC_11201); hiring charges need from the bag and gives love_point of
// affection (ReversePacmanHireRoleCommand), once, only chasing_char
// characters with their story seen.
func TestOracle_Pacman_Hire(t *testing.T) {
	openPacman(t)
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	tx, _ := inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops(configDrops([][]uint32{{dropTypeVItem, 68694, 2}}))
	})
	if bag := listPacman(t, game, c.ID, virtualBagList); bag[68694] != 2 {
		t.Errorf("bag %v (2 invitations 68694)", bag)
	}
	if len(tx.pushesAfterReply) != 1 {
		t.Errorf("notices after the answer: %d (SC_11201 with the bag)", len(tx.pushesAfterReply))
	} else if push, ok := tx.pushesAfterReply[0].(*protobuf.SC_11201); !ok || len(push.GetActivityInfo().GetDate1KeyValueList()) != 3 {
		t.Errorf("notice: %v", tx.pushesAfterReply[0])
	}
	// 101 exists and asks for no story, but it is not in chasing_char
	if r := operateTestPacman(t, game, c.ID, 1, 101, 0); r.GetResult() == 0 {
		t.Error("hired a character that is not the page's")
	}
	if r := operateTestPacman(t, game, c.ID, 1, 2, 0); r.GetResult() == 0 {
		t.Error("hired character 2 without seeing its story (2066001)")
	}
	if r := operateTestPacman(t, game, c.ID, 1, 1, 0); r.GetResult() != 0 {
		t.Fatalf("hiring 1: result %d", r.GetResult())
	}
	if r := operateTestPacman(t, game, c.ID, 1, 1, 0); r.GetResult() == 0 {
		t.Error("hired 1 twice")
	}
	if bag, affection := listPacman(t, game, c.ID, virtualBagList), listPacman(t, game, c.ID, pacmanFavorabilityList); bag[68694] != 1 || affection[1] != 1 {
		t.Errorf("bag %v affection %v (1 invitation, affection 1)", bag, affection)
	}
}

// TestOracle_Pacman_Gift: gifting (arg2 giftItemID 68695) takes a gift and
// adds 1 affection; a story's option (cmd 4) adds 1; the affection stops at
// the last love_level (9); without gifts or with another item, it does not.
func TestOracle_Pacman_Gift(t *testing.T) {
	openPacman(t)
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	inTx(t, game, c.ID, func(tx *Tx) error {
		if err := tx.addActivityItem(51131, 68694, 1); err != nil {
			return err
		}
		return tx.addActivityItem(51131, 68695, 1)
	})
	if r := operateTestPacman(t, game, c.ID, 2, 1, 68695); r.GetResult() == 0 {
		t.Error("gifted to a character not hired")
	}
	operateTestPacman(t, game, c.ID, 1, 1, 0)
	if r := operateTestPacman(t, game, c.ID, 2, 1, 68694); r.GetResult() == 0 {
		t.Error("gifted another item")
	}
	if r := operateTestPacman(t, game, c.ID, 2, 1, 68695); r.GetResult() != 0 {
		t.Fatalf("gifting: result %d", r.GetResult())
	}
	if r := operateTestPacman(t, game, c.ID, 2, 1, 68695); r.GetResult() == 0 {
		t.Error("gifted without gifts")
	}
	if r := operateTestPacman(t, game, c.ID, 4, 1, 0); r.GetResult() != 0 {
		t.Fatalf("story option: result %d", r.GetResult())
	}
	if affection := listPacman(t, game, c.ID, pacmanFavorabilityList); affection[1] != 3 {
		t.Errorf("affection %v (1 + gift + option)", affection)
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, 51131, pacmanFavorabilityList, 1, 9)
	})
	if r := operateTestPacman(t, game, c.ID, 4, 1, 0); r.GetResult() == 0 {
		t.Error("raised the affection above 9")
	}
}

// TestOracle_Pacman_Level: passing a level keeps the best time
// (UpdatePassStage: only if it improves) and the first time gives
// first_clear_reward (250 of resource 750 and 5 gifts to the bag); then,
// nothing.
func TestOracle_Pacman_Level(t *testing.T) {
	openPacman(t)
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	// IsUnlockStage: open from unlock_date, in server time
	future := pacmanLevel{UnlockDate: []json.RawMessage{json.RawMessage(`[[2099,1,1],[0,0,0]]`)}}
	past := pacmanLevel{UnlockDate: []json.RawMessage{json.RawMessage(`[[2026,9,8],[0,0,0]]`)}}
	if future.open(time.Now()) || !past.open(time.Date(2026, 9, 8, 0, 0, 0, 0, gamedata.Zone())) || past.open(time.Date(2026, 9, 7, 23, 59, 59, 0, gamedata.Zone())) {
		t.Error("unlock_date: opens before its date or does not open on it")
	}
	if r := operateTestPacman(t, game, c.ID, 3, 9999, 40); r.GetResult() == 0 {
		t.Error("passed a level that does not exist")
	}
	if r := operateTestPacman(t, game, c.ID, 3, 1, 0); r.GetResult() == 0 {
		t.Error("passed a level in 0 seconds")
	}
	first := operateTestPacman(t, game, c.ID, 3, 1, 40)
	if first.GetResult() != 0 || len(first.GetAwardList()) != 2 {
		t.Fatalf("first time: result %d rewards %v", first.GetResult(), first.GetAwardList())
	}
	if bag := listPacman(t, game, c.ID, virtualBagList); bag[68695] != 5 {
		t.Errorf("bag %v (5 gifts)", bag)
	}
	if r := operateTestPacman(t, game, c.ID, 3, 1, 50); r.GetResult() != 0 || len(r.GetAwardList()) != 0 {
		t.Errorf("second time: result %d rewards %v (nothing)", r.GetResult(), r.GetAwardList())
	}
	if times := listPacman(t, game, c.ID, pacmanStageList); times[1] != 40 {
		t.Errorf("time %v (40: 50 does not improve it)", times)
	}
	operateTestPacman(t, game, c.ID, 3, 1, 30)
	if times := listPacman(t, game, c.ID, pacmanStageList); times[1] != 30 {
		t.Errorf("time %v (30 improves it)", times)
	}
	list, err := game.activityList(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	for _, info := range list.GetActivityList() {
		if info.GetId() == 51131 {
			if kv := info.GetDate1KeyValueList(); len(kv) != 3 || kv[1].GetKey() != pacmanStageList || len(kv[1].GetValueList()) != 1 {
				t.Errorf("SC_11200: %v (lists 1, 2 and 3)", kv)
			}
		}
	}
}
