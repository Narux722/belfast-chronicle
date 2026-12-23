package game

import (
	"context"
	"errors"
	"net"
	"os"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
	"github.com/ggmolly/belfast/internal/protocol"
)

// entered is what a game of the commander gets for CS_11001 with that
// timestamp (0 a login, 1 a reconnection), on a connection of its own.
func entered(t *testing.T, game *Game, commanderID, timestamp uint32) (*connection.Client, []sentOne) {
	t.Helper()
	client := fakeClient(commanderID)
	if err := game.handleLoadPlayerData(client, &protobuf.CS_11001{Timestamp: proto.Uint32(timestamp)}); err != nil {
		t.Fatal(err)
	}
	return client, sentPackets(t, client)
}

func sentIDs(sent []sentOne) (ids []int) {
	for _, one := range sent {
		ids = append(ids, one.ID)
	}
	return ids
}

func sentOf[M proto.Message](t *testing.T, sent []sentOne) M {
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

// TestEngine_Reconnect_NothingAddsUp: a game that reconnects gets the login
// burst over what it has already. The messages its proxies add to what they
// have (the augments' room, the Arcade's scores, the stages' daily counts, the
// chats of the Private Quarters) come without it; the rest is the login's.
func TestEngine_Reconnect_NothingAddsUp(t *testing.T) {
	official(t)
	game := newGame(t)
	ctx := context.Background()
	c := newTestCommander(t, game.DB, time.Now())
	if err := game.DB.SetSpWeaponBagExtra(ctx, c.ID, 40); err != nil {
		t.Fatal(err)
	}
	if err := game.DB.SetGameRoomScore(ctx, db.SetGameRoomScoreParams{CommanderID: c.ID, RoomID: 1, MaxScore: 500}); err != nil {
		t.Fatal(err)
	}
	_, login := entered(t, game, c.ID, 0)
	_, again := entered(t, game, c.ID, 1)

	// the client's side: what each proxy ends up with after the two
	room, scores := uint32(0), 0
	for _, sent := range [][]sentOne{login, again} {
		room += sentOf[*protobuf.SC_14001](t, sent).GetSpweaponBagSize()
		scores += len(sentOf[*protobuf.SC_26120](t, sent).GetRooms())
	}
	if room != spweaponBagSize+40 {
		t.Errorf("room for %d augments after reconnecting, want %d", room, spweaponBagSize+40)
	}
	if scores != 1 {
		t.Errorf("%d best scores after reconnecting, want 1", scores)
	}
	if msg := sentOf[*protobuf.SC_28000](t, again); len(msg.GetIns()) != 0 {
		t.Errorf("%d chats told again", len(msg.GetIns()))
	}
	if msg := sentOf[*protobuf.SC_13201](t, again); len(msg.GetChapterCountList()) != 0 {
		t.Errorf("%d daily counts told again", len(msg.GetChapterCountList()))
	}
	// the whole burst, in the login's order
	if ids := sentIDs(again); len(ids) < len(login) || !slices.Equal(ids[:len(login)], sentIDs(login)) {
		t.Errorf("a login sends %v and a reconnection %v", sentIDs(login), ids)
	}
	if got, want := sentOf[*protobuf.SC_12001](t, again), sentOf[*protobuf.SC_12001](t, login); !proto.Equal(got, want) {
		t.Errorf("the dock told again is another: %v, want %v", got, want)
	}
}

// TestEngine_Reconnect_MissedMidnight: a midnight goes by while the game is
// without connection. The missions of the day before are taken from it, the
// claimed ones too, before the new ones come: over the old ones they would be
// both claimed and running.
func TestEngine_Reconnect_MissedMidnight(t *testing.T) {
	official(t)
	game := newGame(t)
	ctx := context.Background()
	c := newTestCommander(t, game.DB, time.Now())
	daily := dailyTasks.ids[0]
	if err := game.DB.InTx(ctx, func(q *db.Queries) error {
		_, err := acceptTasks(ctx, q, c.ID, dailyTasks.ids, uint32(time.Now().Unix()))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	entered(t, game, c.ID, 0)
	if _, sent := entered(t, game, c.ID, 1); slices.Contains(sentIDs(sent), 20004) || slices.Contains(sentIDs(sent), 20015) {
		t.Fatalf("no midnight went by and the game is told of one: %v", sentIDs(sent))
	}

	if err := game.DB.SetLastOnline(ctx, db.SetLastOnlineParams{ID: c.ID, LastOnline: startOfDay(time.Now()).Unix() - 60}); err != nil {
		t.Fatal(err)
	}
	_, sent := entered(t, game, c.ID, 1)
	// the client's side: TaskProxy with the daily claimed the day before
	running, finished := map[uint32]bool{}, map[uint32]bool{daily: true}
	day := false
	for _, one := range sent {
		switch msg := one.Msg.(type) {
		case *protobuf.SC_20004:
			for _, id := range msg.GetIdList() {
				delete(running, id)
				delete(finished, id)
			}
		case *protobuf.SC_20003:
			for _, task := range msg.GetInfo() {
				running[task.GetId()] = true
			}
		case *protobuf.SC_20001:
			for _, task := range msg.GetInfo() {
				if task.GetSubmitTime() != 0 {
					finished[task.GetId()] = true
				} else {
					running[task.GetId()] = true
				}
			}
		case *protobuf.SC_20015:
			day = true
		}
	}
	if !running[daily] || finished[daily] {
		t.Errorf("daily %d: running %v, claimed %v; want it running only", daily, running[daily], finished[daily])
	}
	if !day {
		t.Error("the game is not told the day changed: it waits half a minute to notice")
	}
}

// TestEngine_Reconnect_GuildAndSeason: what the game asks for only when it
// logs in it is told when it comes back: the exercise season if it has it, and
// its guild, without replacing what it holds of it unless it changed.
func TestEngine_Reconnect_GuildAndSeason(t *testing.T) {
	official(t)
	game := newGame(t)
	ctx := context.Background()
	now := time.Now()
	c, other, third := newTestCommander(t, game.DB, now), newTestCommander(t, game.DB, now), newTestCommander(t, game.DB, now)
	guild := func(name string, members ...uint32) (id uint32) {
		t.Helper()
		if err := game.DB.InTx(ctx, func(q *db.Queries) (err error) {
			if id, err = q.CreateGuild(ctx, db.CreateGuildParams{Name: name, Policy: 1, Faction: 1, CreatedAt: uint32(now.Unix())}); err != nil {
				return err
			}
			for i, member := range members {
				if err := q.AddGuildMember(ctx, db.AddGuildMemberParams{CommanderID: member, GuildID: id, Duty: uint32(i + 1), JoinTime: uint32(now.Unix())}); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return id
	}
	// cut closes the connection, meanwhile happens, and the game comes back
	cut := func(client *connection.Client, meanwhile func()) (*connection.Client, []sentOne) {
		t.Helper()
		game.disconnect(client, c.ID)
		if meanwhile != nil {
			meanwhile()
		}
		client, sent := entered(t, game, c.ID, 1)
		return client, sent[slices.Index(sentIDs(sent), 11002)+1:]
	}

	client, _ := entered(t, game, c.ID, 0)
	client, sent := cut(client, nil)
	if len(sent) != 0 {
		t.Fatalf("without a guild nor its season asked for, the game is told %v", sentIDs(sent))
	}
	if err := game.handleSeasonInfo(client, &protobuf.CS_18001{}); err != nil {
		t.Fatal(err)
	}
	client, sent = cut(client, nil)
	if !slices.Equal(sentIDs(sent), []int{18005}) {
		t.Fatalf("with its season, the game is told %v", sentIDs(sent))
	}
	first := uint32(0)
	client, sent = cut(client, func() { first = guild("First", other.ID, c.ID) })
	if !slices.Equal(sentIDs(sent), []int{18005, 60000}) || sentOf[*protobuf.SC_60000](t, sent).GetGuild().GetBase().GetId() != first {
		t.Fatalf("accepted into a guild meanwhile, the game is told %v", sentIDs(sent))
	}
	client, sent = cut(client, nil)
	if !slices.Equal(sentIDs(sent), []int{18005, 60030}) {
		t.Fatalf("in the same guild, the game is told %v", sentIDs(sent))
	}
	// a member goes and another comes: the game is told of those two, and not
	// of itself, which would take its fleet of the operations away
	client, sent = cut(client, func() {
		if err := game.DB.DeleteGuildMember(ctx, other.ID); err != nil {
			t.Fatal(err)
		}
		if err := game.DB.AddGuildMember(ctx, db.AddGuildMemberParams{CommanderID: third.ID, GuildID: first, Duty: guildDutyOrdinary, JoinTime: uint32(now.Unix())}); err != nil {
			t.Fatal(err)
		}
	})
	duties := map[uint32]uint32{}
	for _, member := range sentOf[*protobuf.SC_60031](t, sent).GetMemberList() {
		duties[member.GetId()] = member.GetDuty()
	}
	if duty, told := duties[other.ID]; len(duties) != 2 || !told || duty != 0 || duties[third.ID] != guildDutyOrdinary {
		t.Fatalf("a member went and another came, and the game is told %v", duties)
	}
	_, sent = cut(client, func() {
		if err := game.DB.DeleteGuildMember(ctx, c.ID); err != nil {
			t.Fatal(err)
		}
	})
	if !slices.Equal(sentIDs(sent), []int{18005, 60000}) || sentOf[*protobuf.SC_60000](t, sent).GetGuild().GetBase().GetId() != 0 {
		t.Fatalf("out of its guild meanwhile, the game is told %v", sentIDs(sent))
	}

	// a server that started in between knows nothing of the game
	game.online.games = nil
	if _, sent = cut(client, func() { game.online.games = nil }); !slices.Contains(sentIDs(sent), 18005) || slices.Contains(sentIDs(sent), 60000) {
		t.Fatalf("after a restart, the game is told %v", sentIDs(sent))
	}
}

// TestEngine_Reconnect_PlayerPutBack: a game that comes back asks for its chat
// room holding the player it had, and puts it back with the answer. What it
// was given meanwhile comes again behind it.
func TestEngine_Reconnect_PlayerPutBack(t *testing.T) {
	official(t)
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddResource(ResourceGold, 1234) })
	client := fakeClient(c.ID)
	if err := game.handleChangeChatRoom(client, &protobuf.CS_11401{RoomId: proto.Uint32(0)}); err != nil {
		t.Fatal(err)
	}
	sent := sentPackets(t, client)
	if !slices.Equal(sentIDs(sent), []int{11402, 11003, 11015}) {
		t.Fatalf("the chat room of a game that comes back gets %v", sentIDs(sent))
	}
	want := resources(t, game, c.ID)[ResourceGold]
	for _, resource := range sentOf[*protobuf.SC_11003](t, sent).GetResourceList() {
		if resource.GetType() == ResourceGold && resource.GetNum() != want {
			t.Errorf("the game is left with %d gold, want %d", resource.GetNum(), want)
		}
	}
	// a player who changes rooms is sent nothing more
	client = fakeClient(c.ID)
	if err := game.handleChangeChatRoom(client, &protobuf.CS_11401{RoomId: proto.Uint32(3)}); err != nil {
		t.Fatal(err)
	}
	if ids := idsSent(t, client); !slices.Equal(ids, []int{11402}) {
		t.Errorf("changing rooms gets %v", ids)
	}
}

// wire is a game on a real connection to a server that only knows the login
// and the ping.
type wire struct {
	t    *testing.T
	conn net.Conn
}

func (w *wire) send(id, number int, msg proto.Message) {
	w.t.Helper()
	payload, err := proto.Marshal(protocol.FillRequired(msg))
	if err != nil {
		w.t.Fatal(err)
	}
	frame, err := protocol.AppendFrame(nil, id, number, payload)
	if err != nil {
		w.t.Fatal(err)
	}
	if _, err := w.conn.Write(frame); err != nil {
		w.t.Fatal(err)
	}
}

// gets is the ids of what comes up to the message last, however slow the
// machine, and what else does in a moment.
func (w *wire) gets(last int) (ids []int) {
	w.t.Helper()
	for {
		wait := 500 * time.Millisecond
		if !slices.Contains(ids, last) {
			wait = time.Minute
		}
		w.conn.SetReadDeadline(time.Now().Add(wait))
		frame, err := protocol.ReadFrame(w.conn)
		if errors.Is(err, os.ErrDeadlineExceeded) {
			return ids
		}
		if err != nil {
			w.t.Fatalf("after %v: %v", ids, err)
		}
		ids = append(ids, protocol.ParseHeader(frame).ID)
	}
}

// TestEngine_Reconnect_WithoutAskingForItsData: a game that gave its
// connection up after waiting too long enters again and goes on with what it
// was doing, without CS_11001. It gets its data behind the first answer,
// once, and the pushes reach it; a login gets its burst once.
func TestEngine_Reconnect_WithoutAskingForItsData(t *testing.T) {
	official(t)
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	clients := make(chan *connection.Client, 10)
	server := connection.NewServer("127.0.0.1:0", game.Resuming(func(client *connection.Client, id int, payload []byte) error {
		switch id {
		case 10022:
			client.CommanderID, client.AccountID = c.ID, c.AccountID
			clients <- client
			return client.Send(&protobuf.SC_10023{})
		case 11001:
			req := &protobuf.CS_11001{}
			if err := proto.Unmarshal(payload, req); err != nil {
				return err
			}
			return game.handleLoadPlayerData(client, req)
		case 10100:
			return client.Send(&protobuf.SC_10101{})
		}
		return errors.New("a request the test does not send")
	}))
	end := make(chan error, 1)
	go func() { end <- server.Run() }()
	for server.Addr() == nil {
		time.Sleep(5 * time.Millisecond)
	}
	t.Cleanup(func() { server.Shutdown(0, 10*time.Second); <-end })
	dial := func() *wire {
		t.Helper()
		conn, err := net.Dial("tcp", server.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
		w := &wire{t: t, conn: conn}
		w.send(10022, 0, &protobuf.CS_10022{})
		return w
	}

	login := dial()
	login.send(11001, 1, &protobuf.CS_11001{Timestamp: proto.Uint32(0)})
	login.send(10100, 0, &protobuf.CS_10100{})
	burst := login.gets(10101)
	if burst[0] != 10023 || burst[len(burst)-1] != 10101 || timesTold(burst, 12001) != 1 || timesTold(burst, 11002) != 1 {
		t.Fatalf("a login gets %v", burst)
	}
	login.conn.Close()
	<-clients

	back := dial()
	if got := back.gets(10023); !slices.Equal(got, []int{10023}) {
		t.Fatalf("entering again gets %v", got)
	}
	back.send(10100, 0, &protobuf.CS_10100{})
	got := back.gets(11300) // the last of the burst
	if got[0] != 10101 || timesTold(got, 12001) != 1 || timesTold(got, 11003) != 1 {
		t.Fatalf("the first request of a game that came back gets %v", got)
	}
	if timesTold(got, 11002) != 0 || timesTold(got, 33114) != 0 {
		t.Fatalf("a game that did not ask for its data gets %v: the answer it didn't ask for, or out of its Operation Siren zone", got)
	}
	if client := <-clients; game.onlineClient(c.ID) != client {
		t.Fatal("the pushes do not go to the new connection")
	}
	back.send(10100, 0, &protobuf.CS_10100{})
	if got := back.gets(10101); !slices.Equal(got, []int{10101}) {
		t.Fatalf("the next request gets %v", got)
	}
}

// TestEngine_Reconnect_PendingRequest: the connection broke with the answer to
// a request on its way. The game asks for its data and sends it again: it is
// answered, not done twice, over what the game had when it made it, and the
// data goes behind.
func TestEngine_Reconnect_PendingRequest(t *testing.T) {
	official(t)
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	done := 0
	before := make(chan *connection.Client, 1)
	before <- nil
	server := connection.NewServer("127.0.0.1:0", game.Resuming(func(client *connection.Client, id int, payload []byte) error {
		switch id {
		case 10022:
			if previous := <-before; previous != nil {
				previous.Close()
				client.Carry(previous.Left())
			}
			before <- client
			client.CommanderID, client.AccountID = c.ID, c.AccountID
			return client.Send(&protobuf.SC_10023{})
		case 11001:
			req := &protobuf.CS_11001{}
			if err := proto.Unmarshal(payload, req); err != nil {
				return err
			}
			return game.handleLoadPlayerData(client, req)
		}
		done++ // the account has one connection at a time
		return client.Send(&protobuf.SC_12003{})
	}))
	end := make(chan error, 1)
	go func() { end <- server.Run() }()
	for server.Addr() == nil {
		time.Sleep(5 * time.Millisecond)
	}
	t.Cleanup(func() { server.Shutdown(0, 10*time.Second); <-end })
	var w *wire
	enter := func(number int, timestamp uint32, bursts int) {
		t.Helper()
		conn, err := net.Dial("tcp", server.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
		w = &wire{t: t, conn: conn}
		w.send(10022, 0, &protobuf.CS_10022{})
		w.send(11001, number, &protobuf.CS_11001{Timestamp: proto.Uint32(timestamp)})
		if got := w.gets(11002); timesTold(got, 11003) != bursts || timesTold(got, 11002) != 1 {
			t.Fatalf("entering gets %v, want the data %d times", got, bursts)
		}
	}
	build := &protobuf.CS_12002{Id: proto.Uint32(1), Count: proto.Uint32(1)}
	enter(1, 0, 1)
	w.send(12002, 2, build)
	w.gets(12003)
	w.conn.Close()
	enter(2, 1, 0)
	w.send(12002, 3, build)
	if got := w.gets(11300); got[0] != 12003 || timesTold(got, 12003) != 1 || timesTold(got, 12024) != 1 || timesTold(got, 11003) != 1 {
		t.Fatalf("the pending request gets %v: its answer and the commander's data behind it were expected", got)
	}
	w.send(12002, 4, build)
	if got := w.gets(12003); !slices.Equal(got, []int{12003}) {
		t.Fatalf("the next one gets %v", got)
	}
	// nothing says whether that one is pending: its data comes on its own
	w.conn.Close()
	enter(5, 1, 0)
	if got := w.gets(11300); timesTold(got, 11003) != 1 || timesTold(got, 11002) != 0 {
		t.Fatalf("with nothing pending after all, the game gets %v", got)
	}
	if w.conn.Close(); done != 2 {
		t.Fatalf("%d builds done, want 2: the one that was pending, once, and the next", done)
	}
}

func timesTold(ids []int, id int) (n int) {
	for _, one := range ids {
		if one == id {
			n++
		}
	}
	return n
}

// TestEngine_Reconnect_MidnightToldToNobody: the midnight was told on a
// connection that was already dead: nothing came from the game after it. It
// is told again when it comes back; not when the game was heard after it.
func TestEngine_Reconnect_MidnightToldToNobody(t *testing.T) {
	o := &online{}
	c := db.Commander{ID: 7, LastOnline: time.Now().Unix()}
	for _, tt := range []struct {
		name        string
		told, heard uint64
		missed      bool
	}{{"heard after", 5, 6, false}, {"silent after", 5, 5, true}, {"no midnight", 0, 5, false}} {
		o.games = nil
		o.game(c.ID).dayTold = tt.told
		o.leave(c.ID, tt.heard, guildAsLeft{}, true)
		if back := o.comeBack(c, loginAgain, time.Now()); back.missedDay != tt.missed {
			t.Errorf("%s: missed %v, want %v", tt.name, back.missedDay, tt.missed)
		}
		if back := o.comeBack(c, loginAgain, time.Now()); back.missedDay {
			t.Errorf("%s: told a second time", tt.name)
		}
	}
}

// TestEngine_Reconnect_MidnightToldTwiceToNobody: the connection that was going
// to tell the midnight again drops before the game hears it: the third one does.
func TestEngine_Reconnect_MidnightToldTwiceToNobody(t *testing.T) {
	store := newBase(t)
	commander := newTestCommander(t, store, time.Now())
	game, client := &Game{DB: store}, fakeClient(commander.ID)
	l := &login{ctx: context.Background(), queries: store.Queries, commander: commander, now: time.Now()}
	if err := game.tellReturning(client, l, comingBack{missedDay: true}); err != nil {
		t.Fatal(err)
	}
	game.online.leave(commander.ID, client.Requests(), guildAsLeft{}, true)
	if back := game.online.comeBack(commander, loginAgain, time.Now()); !back.missedDay {
		t.Error("the midnight isn't told again")
	}
}

// TestEngine_NewDay_PartThatFails: a part of the new day that fails leaves its
// line in the log and the rest goes on.
func TestEngine_NewDay_PartThatFails(t *testing.T) {
	ran := false
	dayPart(7, "this one", func() error { return errors.New("on purpose") })
	dayPart(7, "the next one", func() error { ran = true; return nil })
	if !ran {
		t.Error("the next one didn't run")
	}
}
