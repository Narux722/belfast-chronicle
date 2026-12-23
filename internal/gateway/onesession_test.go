package gateway

import (
	"context"
	"errors"
	"io"
	"net"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/consts"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
	"github.com/ggmolly/belfast/internal/protocol"
)

// sessionServer is a gateway behind a real listener, with a request that
// takes as long as the test says (CS_10100, the ping).
type sessionServer struct {
	gateway *Gateway
	store   *db.Store
	address string
	slow    func()
}

func newSessionServer(t *testing.T) *sessionServer {
	t.Helper()
	store, err := db.Open(filepath.Join(t.TempDir(), "belfast.db"))
	if err != nil {
		t.Fatal(err)
	}
	s := &sessionServer{gateway: &Gateway{DB: store, TicketKey: []byte("key of the test")}, store: store}
	server := connection.NewServer("127.0.0.1:0", func(client *connection.Client, id int, payload []byte) error {
		switch id {
		case 10020:
			req := &protobuf.CS_10020{}
			if err := proto.Unmarshal(payload, req); err != nil {
				return err
			}
			return s.gateway.handleLogin(client, req)
		case 10022:
			req := &protobuf.CS_10022{}
			if err := proto.Unmarshal(payload, req); err != nil {
				return err
			}
			return s.gateway.handleServerLogin(client, req)
		case 10100:
			if again, waiting := client.AnsweredBefore(id, payload); again || waiting {
				return nil
			}
			s.slow()
			return client.Send(&protobuf.SC_10101{State: proto.Uint32(0)})
		}
		return errors.New("a packet the test does not send")
	})
	end := make(chan error, 1)
	go func() { end <- server.Run() }()
	for i := 0; server.Addr() == nil; i++ {
		if i > 400 {
			t.Fatal("the server did not start listening")
		}
		time.Sleep(5 * time.Millisecond)
	}
	s.address = server.Addr().String()
	t.Cleanup(func() {
		server.Shutdown(consts.DR_CONNECTION_TO_SERVER_LOST, 10*time.Second)
		<-end
		store.Close()
	})
	return s
}

// device is one game connected to the server.
type device struct {
	conn net.Conn
}

func (s *sessionServer) device(t *testing.T) *device {
	t.Helper()
	conn, err := net.Dial("tcp", s.address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return &device{conn: conn}
}

func (d *device) send(id int, msg proto.Message) error {
	payload, err := proto.Marshal(protocol.FillRequired(msg))
	if err != nil {
		return err
	}
	frame, err := protocol.AppendFrame(nil, id, 1, payload)
	if err != nil {
		return err
	}
	_, err = d.conn.Write(frame)
	return err
}

// read is the next message, io.EOF (or a reset) once the server closed.
func (d *device) read(wait time.Duration) (proto.Message, error) {
	d.conn.SetReadDeadline(time.Now().Add(wait))
	frame, err := protocol.ReadFrame(d.conn)
	if err != nil {
		return nil, err
	}
	msg := protocol.ServerMessage(protocol.ParseHeader(frame).ID).ProtoReflect().New().Interface()
	return msg, proto.Unmarshal(frame[protocol.HeaderSize:], msg)
}

// play goes through the gateway and into the game server, as guest (login
// type 1, the SDK's) or with a username. It returns the account.
func (d *device) play(kind uint32, arg1, arg2 string) (uint32, error) {
	if err := d.send(10020, &protobuf.CS_10020{LoginType: proto.Uint32(kind), Arg1: proto.String(arg1), Arg2: proto.String(arg2)}); err != nil {
		return 0, err
	}
	msg, err := d.read(10 * time.Second)
	if err != nil {
		return 0, err
	}
	login, ok := msg.(*protobuf.SC_10021)
	if !ok || login.GetResult() != 0 {
		return 0, errors.New("the gateway refused the login")
	}
	if err := d.send(10022, &protobuf.CS_10022{AccountId: proto.Uint32(login.GetAccountId()), ServerTicket: proto.String(login.GetServerTicket())}); err != nil {
		return 0, err
	}
	if msg, err = d.read(20 * time.Second); err != nil {
		return 0, err
	}
	if entered, ok := msg.(*protobuf.SC_10023); !ok || entered.GetResult() != 0 {
		return 0, errors.New("the game server refused the login")
	}
	return login.GetAccountId(), nil
}

// leftBehind checks the device is told it was logged in on another one, and
// closed.
func (d *device) leftBehind(t *testing.T) {
	t.Helper()
	msg, err := d.read(5 * time.Second)
	if err != nil {
		t.Fatalf("the device left behind was told nothing: %v", err)
	}
	if kicked, ok := msg.(*protobuf.SC_10999); !ok || kicked.GetReason() != consts.DR_LOGGED_IN_ON_ANOTHER_DEVICE {
		t.Fatalf("the device left behind got %v", msg)
	}
	if msg, err := d.read(5 * time.Second); err == nil {
		t.Fatalf("the device left behind is still connected: %v", msg)
	}
}

// playing checks the server still answers the device.
func (d *device) playing(t *testing.T) {
	t.Helper()
	if err := d.send(10100, &protobuf.CS_10100{}); err != nil {
		t.Fatal(err)
	}
	msg, err := d.read(5 * time.Second)
	if err != nil {
		t.Fatalf("the device that should be playing: %v", err)
	}
	if _, ok := msg.(*protobuf.SC_10101); !ok {
		t.Fatalf("the device that should be playing got %v", msg)
	}
}

// TestEngine_OneSession_GuestAndUsername: the same account through the two
// ways in, the SDK's guest and a username tied to it, is one session: the
// last to log in stays, whichever way it came.
func TestEngine_OneSession_GuestAndUsername(t *testing.T) {
	s := newSessionServer(t)
	s.slow = func() {}
	hash, err := passwordHash("a password")
	if err != nil {
		t.Fatal(err)
	}
	guest := accountID("guest")
	if _, err := s.store.CreateInnerAccount(context.Background(), db.CreateInnerAccountParams{Username: "captain", PasswordHash: hash, AccountID: guest, RegisteredAt: 1}); err != nil {
		t.Fatal(err)
	}

	ways := []struct {
		kind       uint32
		arg1, arg2 string
	}{{1, "", "guest"}, {innerLoginType, "captain", "a password"}, {1, "", "guest"}, {1, "", "guest"}}
	var before *device
	for i, way := range ways {
		now := s.device(t)
		account, err := now.play(way.kind, way.arg1, way.arg2)
		if err != nil || account != guest {
			t.Fatalf("login %d: account %d, %v", i, account, err)
		}
		if before != nil {
			before.leftBehind(t)
		}
		now.playing(t)
		before = now
	}
	before.conn.Close()
	for i := 0; ; i++ {
		s.gateway.sessions.mu.Lock()
		left := len(s.gateway.sessions.byAccount)
		s.gateway.sessions.mu.Unlock()
		if left == 0 {
			break
		}
		if i > 400 {
			t.Fatalf("%d sessions kept after the last one closed", left)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// TestEngine_OneSession_OtherAccountsStay: two accounts play at once.
func TestEngine_OneSession_OtherAccountsStay(t *testing.T) {
	s := newSessionServer(t)
	s.slow = func() {}
	one, other := s.device(t), s.device(t)
	if _, err := one.play(1, "", "one"); err != nil {
		t.Fatal(err)
	}
	if _, err := other.play(1, "", "other"); err != nil {
		t.Fatal(err)
	}
	one.playing(t)
	other.playing(t)
}

// TestEngine_OneSession_OtherAccountBetween: another account logging in meanwhile
// doesn't make the server forget the session an account has: the first one's
// second device still takes the place of its first.
func TestEngine_OneSession_OtherAccountBetween(t *testing.T) {
	s := newSessionServer(t)
	s.slow = func() {}
	one, other, again := s.device(t), s.device(t), s.device(t)
	if _, err := one.play(1, "", "one"); err != nil {
		t.Fatal(err)
	}
	if _, err := other.play(1, "", "other"); err != nil {
		t.Fatal(err)
	}
	if _, err := again.play(1, "", "one"); err != nil {
		t.Fatal(err)
	}
	one.leftBehind(t)
	again.playing(t)
	other.playing(t)
}

// TestEngine_OneSession_WaitsForTheRequest: the new session is let in once
// the request the previous one was on has finished, not in the middle of it.
func TestEngine_OneSession_WaitsForTheRequest(t *testing.T) {
	s := newSessionServer(t)
	started := make(chan struct{})
	var finished atomic.Bool
	s.slow = func() {
		close(started)
		time.Sleep(300 * time.Millisecond)
		finished.Store(true)
	}
	before, now := s.device(t), s.device(t)
	if _, err := before.play(1, "", "guest"); err != nil {
		t.Fatal(err)
	}
	if err := before.send(10100, &protobuf.CS_10100{}); err != nil {
		t.Fatal(err)
	}
	<-started
	if _, err := now.play(1, "", "guest"); err != nil {
		t.Fatal(err)
	}
	if !finished.Load() {
		t.Fatal("the new session was let in with a request of the previous one half done")
	}
	if msg, err := before.read(5 * time.Second); err != nil {
		t.Fatal(err)
	} else if _, ok := msg.(*protobuf.SC_10101); !ok {
		t.Fatalf("the request that was being handled got %v", msg)
	}
	before.leftBehind(t)
}

// TestEngine_OneSession_StuckRequest: a previous session that never finishes
// its request does not keep the player out.
func TestEngine_OneSession_StuckRequest(t *testing.T) {
	if testing.Short() {
		t.Skip("waits for the time limit")
	}
	s := newSessionServer(t)
	started, release := make(chan struct{}), make(chan struct{})
	s.slow = func() { close(started); <-release }
	defer close(release)
	before, now := s.device(t), s.device(t)
	if _, err := before.play(1, "", "guest"); err != nil {
		t.Fatal(err)
	}
	if err := before.send(10100, &protobuf.CS_10100{}); err != nil {
		t.Fatal(err)
	}
	<-started
	begin := time.Now()
	if _, err := now.play(1, "", "guest"); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(begin); took < takeOverTimeout || took > takeOverTimeout+5*time.Second {
		t.Fatalf("the login took %v", took)
	}
	if _, err := before.read(5 * time.Second); !errors.Is(err, io.EOF) {
		var refused *net.OpError
		if !errors.As(err, &refused) {
			t.Fatalf("the stuck session: %v", err)
		}
	}
}

// TestEngine_OneSession_ManyAtOnce: of many devices logging in at the same
// moment, exactly one is left connected.
func TestEngine_OneSession_ManyAtOnce(t *testing.T) {
	s := newSessionServer(t)
	s.slow = func() {}
	const many = 24
	devices := make([]*device, many)
	var all sync.WaitGroup
	for i := range devices {
		devices[i] = s.device(t)
		all.Add(1)
		go func() {
			defer all.Done()
			devices[i].play(1, "", "guest") // replaced while logging in is fine here
		}()
	}
	all.Wait()
	left := 0
	for _, d := range devices {
		if d.send(10100, &protobuf.CS_10100{}) != nil {
			continue
		}
		for {
			msg, err := d.read(3 * time.Second)
			if err != nil {
				break
			}
			if _, ok := msg.(*protobuf.SC_10101); ok {
				left++
				break
			}
		}
	}
	if left != 1 {
		t.Fatalf("%d devices of one account left connected, want 1", left)
	}
}

// TestEngine_OneSession_LeavesItsRequest: a game that comes back, whether the
// server had noticed its connection was gone or not, sends the request it was
// on again (the ping stands for one here). It is answered and not done twice;
// another account's never is the same.
func TestEngine_OneSession_LeavesItsRequest(t *testing.T) {
	s := newSessionServer(t)
	var done atomic.Int32
	s.slow = func() { done.Add(1) }
	comeBack := func(d *device, name string) *device {
		t.Helper()
		if _, err := d.play(1, "", name); err != nil {
			t.Fatal(err)
		}
		d.playing(t)
		return d
	}
	first := comeBack(s.device(t), "guest")
	second := comeBack(s.device(t), "guest") // the first is still open
	if n := done.Load(); n != 1 {
		t.Fatalf("with the previous connection open, done %d times", n)
	}
	first.conn.Close()
	second.conn.Close()
	for i := 0; ; i++ { // until the server notices
		s.gateway.sessions.mu.Lock()
		open := len(s.gateway.sessions.byAccount)
		s.gateway.sessions.mu.Unlock()
		if open == 0 {
			break
		}
		if i > 400 {
			t.Fatal("the closed session stays")
		}
		time.Sleep(5 * time.Millisecond)
	}
	comeBack(s.device(t), "guest")
	if n := done.Load(); n != 1 {
		t.Fatalf("with the previous connection gone, done %d times", n)
	}
	comeBack(s.device(t), "other")
	if n := done.Load(); n != 2 {
		t.Fatalf("another account's request was taken for the first one's: done %d times", n)
	}
}
