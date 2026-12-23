package connection

import (
	"errors"
	"fmt"
	"net"
	"os"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
	"github.com/ggmolly/belfast/internal/protocol"
)

// game is a game connected to a server of the test: what it sends goes out
// as its frames, number included.
type game struct {
	t    *testing.T
	conn net.Conn
}

func newGame(t *testing.T, address string) *game {
	t.Helper()
	conn, err := net.Dial("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return &game{t: t, conn: conn}
}

// send sends message id with that number and content.
func (g *game) send(id, number int, content string) {
	g.t.Helper()
	frame, err := protocol.AppendFrame(nil, id, number, []byte(content))
	if err != nil {
		g.t.Fatal(err)
	}
	if _, err := g.conn.Write(frame); err != nil {
		g.t.Fatal(err)
	}
}

// gets reads what comes, as "id/number": n messages, however slow the machine,
// and what else does in a moment.
func (g *game) gets(n int) []string {
	g.t.Helper()
	var got []string
	for {
		wait := 200 * time.Millisecond
		if len(got) < n {
			wait = 20 * time.Second
		}
		g.conn.SetReadDeadline(time.Now().Add(wait))
		frame, err := protocol.ReadFrame(g.conn)
		if errors.Is(err, os.ErrDeadlineExceeded) {
			return got
		}
		if err != nil {
			g.t.Fatalf("after %v: %v", got, err)
		}
		header := protocol.ParseHeader(frame)
		got = append(got, fmt.Sprintf("%d/%d", header.ID, header.Index))
	}
}

func (g *game) want(what string, want ...string) {
	g.t.Helper()
	if got := g.gets(len(want)); !slices.Equal(got, want) {
		g.t.Fatalf("%s: the game got %v, want %v", what, got, want)
	}
}

// answering is a server that answers each request with SC_10101 between two
// pushes, one ahead and one behind, and tells in done what it did. slow runs
// before each answer.
func answering(t *testing.T, slow func(content string)) (address string, done func() []string) {
	t.Helper()
	requests := make(chan string, 1000)
	server, address, end := serverOfTest(t, func(client *Client, id int, payload []byte) error {
		requests <- fmt.Sprintf("%d %s", id, payload)
		if slow != nil {
			slow(string(payload))
		}
		if string(payload) == "no answer" {
			return nil
		}
		if err := client.Push(&protobuf.SC_10998{}); err != nil {
			return err
		}
		if err := client.PushAfterReply(&protobuf.SC_10998{Cmd: proto.Uint32(1)}); err != nil {
			return err
		}
		return client.Send(&protobuf.SC_10101{})
	})
	t.Cleanup(func() {
		server.Shutdown(0, 5*time.Second)
		<-end
	})
	return address, func() (all []string) {
		for {
			select {
			case request := <-requests:
				all = append(all, request)
			default:
				return all
			}
		}
	}
}

func wantDone(t *testing.T, done func() []string, want ...string) {
	t.Helper()
	if got := done(); !slices.Equal(got, want) {
		t.Fatalf("the server did %q, want %q", got, want)
	}
}

// TestEngine_Repeat_NotDoneTwice: the same frame again (the game heard no
// answer in time) is answered with the same answer and not done again, as
// often as it comes; its pushes go out once.
func TestEngine_Repeat_NotDoneTwice(t *testing.T) {
	address, done := answering(t, nil)
	g := newGame(t, address)
	g.send(12002, 7, "one ship")
	g.want("the request", "10998/7", "10101/7", "10998/7")
	g.send(12002, 7, "one ship")
	g.send(12002, 7, "one ship")
	g.want("sent again twice", "10101/7", "10101/7")
	wantDone(t, done, "12002 one ship")

	// and the next ones as always
	g.send(12002, 8, "one ship")
	g.want("the next", "10998/8", "10101/8", "10998/8")
	g.send(12002, 8, "one ship")
	g.want("the next sent again", "10101/8")
	wantDone(t, done, "12002 one ship")
}

// TestEngine_Repeat_TwoTapsAreTwo: the same thing asked twice, each with its
// number, is done twice, however fast: only the number tells.
func TestEngine_Repeat_TwoTapsAreTwo(t *testing.T) {
	address, done := answering(t, nil)
	g := newGame(t, address)
	for number := 1; number <= 20; number++ {
		g.send(12002, number, "one ship")
	}
	if got := g.gets(60); len(got) != 60 {
		t.Fatalf("20 requests got %d messages, want 60: %v", len(got), got)
	}
	if got := done(); len(got) != 20 {
		t.Fatalf("20 builds with 20 numbers were done %d times", len(got))
	}
}

// TestEngine_Repeat_SameNumberOtherRequest: a number used again for another
// request (a login that took too long gives its number to the next one) is
// that other request.
func TestEngine_Repeat_SameNumberOtherRequest(t *testing.T) {
	address, done := answering(t, nil)
	g := newGame(t, address)
	g.send(11001, 5, "login")
	g.send(12002, 5, "one ship")
	g.send(12002, 5, "two ships")
	g.send(12004, 5, "two ships")
	g.gets(12)
	wantDone(t, done, "11001 login", "12002 one ship", "12002 two ships", "12004 two ships")
}

// TestEngine_Repeat_NoNumber: what the game sends without a number (0: the
// pings, the chat, the login) always runs, the same content or not.
func TestEngine_Repeat_NoNumber(t *testing.T) {
	address, done := answering(t, nil)
	g := newGame(t, address)
	g.send(50102, 0, "hello")
	g.send(50102, 0, "hello")
	g.send(12002, 3, "one ship")
	g.send(10100, 0, "ping")
	g.gets(12)
	wantDone(t, done, "50102 hello", "50102 hello", "12002 one ship", "10100 ping")
}

// TestEngine_Repeat_Slow: a request that takes longer than the game waits,
// sent again while the server is still on it: it waits for the first one and
// is not run beside it nor after it.
func TestEngine_Repeat_Slow(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	address, done := answering(t, func(content string) {
		if content == "slow" {
			close(started) // a second run would panic here
			<-release
		}
	})
	g := newGame(t, address)
	g.send(12002, 9, "slow")
	<-started
	g.send(12002, 9, "slow")
	g.send(12002, 9, "slow")
	time.Sleep(50 * time.Millisecond)
	close(release)
	g.want("the slow one and its two repeats", "10998/9", "10101/9", "10998/9", "10101/9", "10101/9")
	g.send(12002, 10, "next")
	g.want("the next", "10998/10", "10101/10", "10998/10")
	wantDone(t, done, "12002 slow", "12002 next")
}

// TestEngine_Repeat_NoAnswer: a request the server had nothing to answer to
// is not done again either.
func TestEngine_Repeat_NoAnswer(t *testing.T) {
	address, done := answering(t, nil)
	g := newGame(t, address)
	g.send(12002, 4, "one ship")
	g.gets(3)
	g.send(12002, 5, "no answer")
	g.send(12002, 5, "no answer")
	g.send(12002, 6, "one ship")
	g.want("nothing to answer, and the next", "10998/6", "10101/6", "10998/6") // not the answer of the one before
	wantDone(t, done, "12002 one ship", "12002 no answer", "12002 one ship")
}

// TestEngine_Repeat_AfterABackgroundPush: what the server pushes on its own
// between a request and its repeat doesn't get mixed with the answer.
func TestEngine_Repeat_AfterABackgroundPush(t *testing.T) {
	var client *Client
	server, address, end := serverOfTest(t, func(c *Client, id int, payload []byte) error {
		client = c
		return c.Send(&protobuf.SC_10101{State: proto.Uint32(7)})
	})
	t.Cleanup(func() { server.Shutdown(0, 5*time.Second); <-end })
	g := newGame(t, address)
	g.send(12002, 4, "one ship")
	g.want("the request", "10101/4")
	for range 3 {
		if err := client.Run(func(client *Client) error { return client.Push(&protobuf.SC_10998{}) }); err != nil {
			t.Fatal(err)
		}
	}
	g.want("the pushes", "10998/0", "10998/0", "10998/0")
	g.send(12002, 4, "one ship")
	g.want("the repeat", "10101/4")
}

// BenchmarkPerf_Connection_Request is the whole way of a small request on a
// real connection, from the game's frame to the answer read back.
func BenchmarkPerf_Connection_Request(b *testing.B) {
	server := NewServer("127.0.0.1:0", func(client *Client, id int, payload []byte) error {
		return client.Send(&protobuf.SC_10101{State: proto.Uint32(7)})
	})
	end := make(chan error, 1)
	go func() { end <- server.Run() }()
	for server.Addr() == nil {
		time.Sleep(time.Millisecond)
	}
	defer func() { server.Shutdown(0, time.Second); <-end }()
	conn, err := net.Dial("tcp", server.Addr().String())
	if err != nil {
		b.Fatal(err)
	}
	defer conn.Close()
	content := make([]byte, 40)
	frame := []byte{}
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		if frame, err = protocol.AppendFrame(frame[:0], 12002, 1+i%60000, content); err != nil {
			b.Fatal(err)
		}
		if _, err := conn.Write(frame); err != nil {
			b.Fatal(err)
		}
		if _, err := protocol.ReadFrame(conn); err != nil {
			b.Fatal(err)
		}
	}
}

// nowhere is a connection that takes what is written at no cost.
type nowhere struct{ net.Conn }

func (nowhere) Write(b []byte) (int, error) { return len(b), nil }

// BenchmarkPerf_Connection_Handle is what the server adds to a request, with
// nothing of the network: its bookkeeping around a handler that answers.
func BenchmarkPerf_Connection_Handle(b *testing.B) {
	client := &Client{conn: nowhere{}, packetPool: make(chan []byte, packetPoolSize), server: &Server{dispatcher: func(client *Client, id int, payload []byte) error {
		return client.Send(&protobuf.SC_10101{State: proto.Uint32(7)})
	}}}
	frames := make([][]byte, 2)
	for i := range frames {
		frame, err := protocol.AppendFrame(nil, 12002, 1+i, make([]byte, 40))
		if err != nil {
			b.Fatal(err)
		}
		frames[i] = frame
	}
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		if err := client.handlePacket(frames[i%2]); err != nil {
			b.Fatal(err)
		}
	}
}
