package game

import (
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// The island characters of the tests: the client's default
// (bar_default_character) and two others.
const (
	testSaratoga = 10703
	testPorter   = 10110
	testLaffey   = 10117
)

// tavernGame is a game whose play rooms only move when the test says so, with
// a commander online whose island has the characters given.
func tavernGame(t *testing.T, characters ...uint32) (*Game, *connection.Client) {
	t.Helper()
	official(t)
	game := newGame(t)
	game.playRooms.loop.Do(func() {}) // no timers of its own
	commander := newTestCommander(t, game.DB, time.Now()).ID
	inTx(t, game, commander, func(tx *Tx) error {
		state, err := tx.island()
		if err != nil {
			return err
		}
		for _, id := range characters {
			state.public().ShipSys.ShipList = append(state.public().ShipSys.ShipList, newIslandShip(id, islandShipConfigs[id], serverNow()))
		}
		return nil
	})
	client := fakeClient(commander)
	game.online.clients = map[uint32]*connection.Client{commander: client}
	return game, client
}

// asked has a request answered by a client of its own, which gives what it
// was sent for it.
func asked[R proto.Message](t *testing.T, game *Game, commander uint32, handler func(*connection.Client, R) error, req R) []sentOne {
	t.Helper()
	client := fakeClient(commander)
	game.online.clients = map[uint32]*connection.Client{commander: client}
	if err := handler(client, req); err != nil {
		t.Fatal(err)
	}
	return sentPackets(t, client)
}

// oneSent is the first message of its type among those sent.
func oneSent[M proto.Message](t *testing.T, sent []sentOne) M {
	t.Helper()
	for _, one := range sent {
		if msg, ok := one.Msg.(M); ok {
			return msg
		}
	}
	var none M
	t.Fatalf("no %T among %v", none, sentIDs(sent))
	return none
}

// TestEngine_PlayRoom_IslandCharacter: entering the island says who the
// commander sits as in the tavern, always a character the client finds there
// (its page, IslandCheaterTavernDisplayPage:OnShow, breaks otherwise): the one
// picked, also after logging in again, else the default, else whoever there is.
func TestEngine_PlayRoom_IslandCharacter(t *testing.T) {
	sitsAs := func(game *Game, commander uint32) uint32 {
		t.Helper()
		sent := asked(t, game, commander, game.handleIslandData, &protobuf.CS_21200{IslandId: proto.Uint32(commander)})
		for _, entry := range oneSent[*protobuf.SC_21201](t, sent).GetIsland().GetPublicData().GetShipSys().GetGameShipList() {
			if entry.GetGameType() == gameTypeCheatBar {
				return entry.GetShipId()
			}
		}
		return 0
	}
	for _, one := range []struct {
		name       string
		characters []uint32
		want       uint32
	}{
		{"nobody on the island", nil, islandNpcShipID},
		{"without the default", []uint32{testPorter, testLaffey}, testPorter},
		{"with the default", []uint32{testPorter, testSaratoga}, testSaratoga},
	} {
		game, client := tavernGame(t, one.characters...)
		if got := sitsAs(game, client.CommanderID); got != one.want {
			t.Errorf("%s: the tavern has %d, %d expected", one.name, got, one.want)
		}
	}

	game, client := tavernGame(t, testPorter, testSaratoga)
	pick := func(ship uint32) uint32 {
		sent := asked(t, game, client.CommanderID, game.handlePlayRoomView, &protobuf.CS_23029{
			Type: proto.Uint32(2), GameType: proto.Uint32(gameTypeCheatBar), ShipId: proto.Uint32(ship),
		})
		return oneSent[*protobuf.SC_23030](t, sent).GetResult()
	}
	if pick(testLaffey) == 0 {
		t.Error("a character that isn't on the island was taken")
	}
	if result := pick(testPorter); result != 0 {
		t.Fatalf("a character of the island was refused: %d", result)
	}
	if got := sitsAs(game, client.CommanderID); got != testPorter {
		t.Errorf("after entering again the tavern has %d, the one picked (%d) expected", got, testPorter)
	}
}

// TestEngine_PlayRoom_DressedAsOnTheIsland: the others at the table see the
// character with the skin, color and accessories it wears on the island.
func TestEngine_PlayRoom_DressedAsOnTheIsland(t *testing.T) {
	const skin, color, hat = 21, 31, 41
	game, client := tavernGame(t, testSaratoga)
	inTx(t, game, client.CommanderID, func(tx *Tx) error {
		state, err := tx.island()
		if err != nil {
			return err
		}
		ships := state.public().ShipSys
		ships.ShipList[0].CurSkinId = proto.Uint32(skin)
		ships.SkinList = []*protobuf.PB_ISLAND_SHIP_SKIN{{ShipId: proto.Uint32(testSaratoga), SkinList: []*protobuf.PB_ISLAND_SKIN{{Id: proto.Uint32(skin), ColorId: proto.Uint32(color)}}}}
		ships.WearList = []*protobuf.PB_ISLAND_SHIP_WEAR{
			{ShipId: proto.Uint32(testSaratoga), DressId: proto.Uint32(hat)}, {ShipId: proto.Uint32(testPorter), DressId: proto.Uint32(hat + 1)},
		}
		return nil
	})
	player, err := game.ptgcPlayer(t.Context(), client.CommanderID)
	if err != nil {
		t.Fatal(err)
	}
	for _, view := range player.GetUserView() {
		if view.GetGameType() != gameTypeCheatBar {
			continue
		}
		if view.GetShipId() != testSaratoga || view.GetSkinId() != skin || view.GetColor() != color || !slices.Equal(view.GetDressList(), []uint32{hat}) {
			t.Errorf("at the table: %v", view)
		}
		return
	}
	t.Fatal("no view for the tavern")
}

// tavernTick runs a tick of the lobby at now and gives what the commander is
// sent.
func tavernTick(t *testing.T, game *Game, commander uint32, now time.Time) []sentOne {
	t.Helper()
	client := fakeClient(commander)
	game.online.clients = map[uint32]*connection.Client{commander: client}
	box := game.playOutbox(client)
	pr := &game.playRooms
	pr.mu.Lock()
	pr.init()
	game.playRoomTick(box, now)
	pr.mu.Unlock()
	box.flush()
	return sentPackets(t, client)
}

// tavernQueue queues the commander for a ranked game.
func tavernQueue(t *testing.T, game *Game, commander uint32) {
	t.Helper()
	created := oneSent[*protobuf.SC_23006](t, asked(t, game, commander, game.handlePlayRoomCreate, &protobuf.CS_23005{
		Type: proto.Uint32(playRoomMatch), GameType: proto.Uint32(gameTypeCheatBar),
	}))
	if created.GetResult() != 0 {
		t.Fatalf("no room for a ranked game: %d", created.GetResult())
	}
	started := oneSent[*protobuf.SC_23018](t, asked(t, game, commander, game.handlePlayRoomStart, &protobuf.CS_23017{Arg: proto.Uint32(1)}))
	if started.GetResult() != 0 {
		t.Fatalf("not queued: %d", started.GetResult())
	}
}

// tavernTable queues the commander for a ranked game and waits for its table,
// the server's players in the seats left (bots of them); it gives when that was.
func tavernTable(t *testing.T, game *Game, commander uint32, now time.Time, bots int) time.Time {
	t.Helper()
	tavernQueue(t, game, commander)
	for range 60 { // barbot_match_waittime: at most 15 seconds with no points
		now = now.Add(time.Second)
		for _, one := range tavernTick(t, game, commander, now) {
			if table, ok := one.Msg.(*protobuf.SC_23095); ok {
				if len(table.GetPlayerList()) != 4 || len(table.GetReadyList()) != bots {
					t.Fatalf("a table of %d with %d ready", len(table.GetPlayerList()), len(table.GetReadyList()))
				}
				return now
			}
		}
	}
	t.Fatal("no table in a minute")
	return now
}

// TestEngine_PlayRoom_LeavingClosesTheScreen: the client only closes the
// screen of a room when SC_23096 finds it without one, so whoever leaves a
// room, or a table that ran out of time, gets it behind the reply; the
// commander is out of the queue, has the cooldown and can queue again after it.
func TestEngine_PlayRoom_LeavingClosesTheScreen(t *testing.T) {
	game, client := tavernGame(t, testSaratoga)
	id := client.CommanderID
	leave := func() []sentOne {
		return asked(t, game, id, game.handlePlayRoomExit, &protobuf.CS_23011{Arg: proto.Uint32(1)})
	}
	closes := func(what string, sent []sentOne) {
		t.Helper()
		if ids := sentIDs(sent); !slices.Equal(ids, []int{23012, 23096}) {
			t.Errorf("%s: %v sent, the reply and the notice behind it expected", what, ids)
			return
		}
		if reason := oneSent[*protobuf.SC_23096](t, sent).GetReason(); reason == playRoomOutKicked || reason == playRoomOutRequeue {
			t.Errorf("%s: reason %d", what, reason)
		}
	}

	asked(t, game, id, game.handlePlayRoomCreate, &protobuf.CS_23005{Type: proto.Uint32(playRoomCommon), GameType: proto.Uint32(gameTypeCheatBar)})
	closes("a room of its own", leave())
	if ids := sentIDs(leave()); !slices.Equal(ids, []int{23012}) {
		t.Errorf("leaving without a room: %v", ids)
	}

	// nobody presses Confirm: the time runs out on the server
	now := tavernTable(t, game, id, time.Now(), 3)
	if sent := tavernTick(t, game, id, now.Add(playRoomRules.refuseTime-time.Second)); len(sent) != 0 {
		t.Fatalf("before the time runs out: %v", sentIDs(sent))
	}
	if reason := oneSent[*protobuf.SC_23096](t, tavernTick(t, game, id, now.Add(playRoomRules.refuseTime))).GetReason(); reason != playRoomOutClosed {
		t.Errorf("out of time: reason %d", reason)
	}
	sent := leave()
	closes("a table out of time", sent)
	if oneSent[*protobuf.SC_23012](t, sent).GetTime() == 0 {
		t.Error("no cooldown for not accepting")
	}
	if room := game.playRooms.of[id]; room != nil {
		t.Errorf("still in a room, phase %d", room.phase)
	}
	again := &protobuf.CS_23005{Type: proto.Uint32(playRoomMatch), GameType: proto.Uint32(gameTypeCheatBar)}
	if reply := oneSent[*protobuf.SC_23006](t, asked(t, game, id, game.handlePlayRoomCreate, again)); reply.GetResult() != 19 || reply.GetCd() == 0 {
		t.Errorf("during the cooldown: result %d, until %d", reply.GetResult(), reply.GetCd())
	}
	game.playRooms.penalties[id] = time.Now().Add(-time.Second)

	// the client's own clock gets there first: it refuses, then leaves
	tavernTable(t, game, id, time.Now(), 3)
	refused := asked(t, game, id, game.handlePlayRoomMatchReady, &protobuf.CS_23019{Ready: proto.Uint32(0)})
	if ids := sentIDs(refused); !slices.Equal(ids, []int{23096, 23020}) {
		t.Errorf("refusing: %v", ids)
	}
	closes("a table refused", leave())
}

// TestEngine_PlayRoom_TwoInTheQueue: two commanders searching at the same time
// are seated together, whichever stops waiting for others first.
func TestEngine_PlayRoom_TwoInTheQueue(t *testing.T) {
	for _, waits := range [][2]time.Duration{{5 * time.Second, 10 * time.Second}, {10 * time.Second, 5 * time.Second}} {
		game, client := tavernGame(t, testSaratoga)
		both := []uint32{client.CommanderID, newTestCommander(t, game.DB, time.Now()).ID}
		for i, id := range both {
			tavernQueue(t, game, id)
			game.playRooms.of[id].botAfter = waits[i]
		}
		tavernTick(t, game, both[0], time.Now().Add(6*time.Second))
		table := game.playRooms.of[both[0]]
		if table.phase != playReady || table != game.playRooms.of[both[1]] {
			t.Errorf("waiting %v: not at the same table", waits)
		}
	}
}

// TestEngine_PlayRoom_BackToTheQueue: a commander who accepted a table that
// another one let go is told to search again (reason 3), and its client sends
// three requests in a row: leave, a new room and the queue. The notice that
// closes the screen comes with the first: after the room of the second it would
// take that one away, and the game would look for a table nobody is told of.
func TestEngine_PlayRoom_BackToTheQueue(t *testing.T) {
	game, client := tavernGame(t, testSaratoga)
	id := client.CommanderID
	other := newTestCommander(t, game.DB, time.Now()).ID
	tavernQueue(t, game, id)
	game.playRooms.of[id].botAfter = 5 * time.Second
	now := tavernTable(t, game, other, time.Now(), 2)
	asked(t, game, id, game.handlePlayRoomMatchReady, &protobuf.CS_23019{Ready: proto.Uint32(1)})
	if reason := oneSent[*protobuf.SC_23096](t, tavernTick(t, game, id, now.Add(playRoomRules.refuseTime))).GetReason(); reason != playRoomOutRequeue {
		t.Errorf("who accepted: reason %d", reason)
	}
	left := asked(t, game, id, game.handlePlayRoomExit, &protobuf.CS_23011{Arg: proto.Uint32(1)})
	if ids := sentIDs(left); !slices.Equal(ids, []int{23012, 23096}) || oneSent[*protobuf.SC_23012](t, left).GetTime() != 0 {
		t.Errorf("leaving the table: %v", ids)
	}
	created := asked(t, game, id, game.handlePlayRoomCreate, &protobuf.CS_23005{Type: proto.Uint32(playRoomMatch), GameType: proto.Uint32(gameTypeCheatBar)})
	started := asked(t, game, id, game.handlePlayRoomStart, &protobuf.CS_23017{Arg: proto.Uint32(1)})
	if !slices.Equal(sentIDs(created), []int{23006}) || !slices.Equal(sentIDs(started), []int{23018}) {
		t.Errorf("the new room: %v, the queue: %v", sentIDs(created), sentIDs(started))
	}
	if room := game.playRooms.of[id]; room == nil || room.phase != playMatching {
		t.Error("not searching again")
	}
	if game.playRooms.of[other] != nil || game.playRooms.cooldown(other, now.Add(playRoomRules.refuseTime)) == 0 {
		t.Error("who let it go is still in a room, or without a cooldown")
	}
}

// TestEngine_CheatBar_RankedGame plays a ranked game against the server's
// players from the queue to its end, the commander putting, challenging and
// spinning when its turn comes: the four are ranked, the points of its rank
// are in the season, and it can leave and play again.
func TestEngine_CheatBar_RankedGame(t *testing.T) {
	for range 5 { // the cards and the roulette are drawn
		game, client := tavernGame(t, testSaratoga)
		id := client.CommanderID
		now := tavernTable(t, game, id, time.Now(), 3)
		accepted := asked(t, game, id, game.handlePlayRoomMatchReady, &protobuf.CS_23019{Ready: proto.Uint32(1)})
		if oneSent[*protobuf.SC_23020](t, accepted).GetResult() != 0 || len(oneSent[*protobuf.SC_23094](t, accepted).GetLoadList()) != 4 {
			t.Fatalf("accepting: %v", sentIDs(accepted))
		}
		loaded := asked(t, game, id, game.handlePlayRoomLoad, &protobuf.CS_23027{Progress: proto.Uint32(100)})
		first := oneSent[*protobuf.SC_23101](t, loaded)
		if len(first.GetPlayerList()) != 4 || len(first.GetCardList()) != barHand {
			t.Fatalf("the first round: %d players, %d cards", len(first.GetPlayerList()), len(first.GetCardList()))
		}
		hand, whose, what := first.GetCardList(), first.GetUserId(), uint32(barNextPut)
		var rank, winner uint32
		var score *uint32
		onTable := false
		read := func(sent []sentOne) {
			for _, one := range sent {
				switch msg := one.Msg.(type) {
				case *protobuf.SC_23102:
					hand, whose, what, onTable = msg.GetCardList(), msg.GetUserId(), barNextPut, false
				case *protobuf.SC_23105:
					whose, what = msg.GetNextUserId(), msg.GetNextType()
					onTable = msg.GetType() == barPutOp
				case *protobuf.SC_23108:
					rank, score = msg.GetRank(), msg.CurScore
				case *protobuf.SC_23115:
					t.Error("the server plays for a commander who plays")
				case *protobuf.SC_23116:
					winner = msg.GetWinUser()
				}
			}
		}
		operate := func(kind uint32, keys ...uint32) {
			t.Helper()
			sent := asked(t, game, id, game.handleCheatBarOperate, &protobuf.CS_23103{Type: proto.Uint32(kind), ArgList: keys})
			if result := oneSent[*protobuf.SC_23104](t, sent).GetResult(); result != 0 {
				t.Fatalf("operation %d refused: %d", kind, result)
			}
			// the notice of a put clears the table, the reply lays the cards
			// on it: the other way round the commander's own aren't there
			if ids := sentIDs(sent); kind == barPutOp && slices.Index(ids, 23105) > slices.Index(ids, 23104) {
				t.Fatalf("a put: %v, the notice was expected ahead of the reply", ids)
			}
			read(sent)
		}
		start := now
		for turn := 0; winner == 0; turn++ {
			if now = now.Add(time.Second); now.Sub(start) > time.Hour {
				t.Fatal("the game doesn't end")
			}
			read(tavernTick(t, game, id, now))
			if whose != id || rank != 0 || winner != 0 {
				continue
			}
			bar := game.playRooms.of[id].game
			switch {
			case what != barNextPut:
				operate(barShootOp)
			case onTable && (bar.onlyChallenge() || turn%3 == 0):
				operate(barQueryOp)
			default:
				operate(barPutOp, hand[0].GetKey())
				hand = hand[1:]
			}
		}
		if rank == 0 || rank > 4 || (rank == 1) != (winner == id) {
			t.Fatalf("rank %d, the winner is %d", rank, winner)
		}
		if want := max(0, integralDelta(0, rank)); score == nil || int64(*score) != want {
			t.Errorf("rank %d: %v points, %d expected", rank, score, want)
		}
		if sent := asked(t, game, id, game.handlePlayRoomExit, &protobuf.CS_23011{Arg: proto.Uint32(1)}); oneSent[*protobuf.SC_23012](t, sent).GetTime() != 0 {
			t.Error("a cooldown for a game played to its end")
		}
		if len(game.playRooms.rooms) != 0 {
			t.Errorf("%d rooms left behind", len(game.playRooms.rooms))
		}
		tavernTable(t, game, id, now, 3)
	}
}
