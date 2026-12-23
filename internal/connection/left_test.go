package connection

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// oneAccount is a server where every connection that enters (CS_10022) is the
// same account's, and takes over from the one before it. A request that says
// "slow" waits for release.
type oneAccount struct {
	address          string
	done             func() []string
	started, release chan struct{}
	waited           chan struct{} // a request was left waiting for the previous connection's
}

func newOneAccount(t *testing.T) *oneAccount {
	t.Helper()
	a := &oneAccount{started: make(chan struct{}, 10), release: make(chan struct{}), waited: make(chan struct{}, 10)}
	requests := make(chan string, 100)
	builtOnce := false                // the account has one connection at a time
	entering := make(chan *Client, 1) // the account's connection
	entering <- nil
	server, address, end := serverOfTest(t, func(client *Client, id int, payload []byte) error {
		content := string(payload)
		if id == csServerLogin {
			if previous := <-entering; previous != nil {
				previous.Close()
				client.Carry(previous.Left())
			}
			entering <- client
			return client.Send(&protobuf.SC_10023{})
		}
		if id == csLoadPlayer && content == "login" {
			client.Carry(nil)
		}
		again, waiting := client.AnsweredBefore(id, payload)
		if waiting {
			a.waited <- struct{}{}
		}
		if waiting || again {
			return nil
		}
		if id == csLoadPlayer {
			return client.Send(&protobuf.SC_11002{})
		}
		if content == "only once" {
			if builtOnce {
				if err := client.Push(&protobuf.SC_10998{}); err != nil { // of the refusal: it doesn't go out
					return err
				}
				if err := client.Send(&protobuf.SC_12003{Result: proto.Uint32(1)}); err != nil {
					return err
				}
				client.RefusedNow()
				return nil
			}
			builtOnce = true
		}
		requests <- fmt.Sprintf("%d %s", id, content)
		if strings.Contains(content, "slow") {
			a.started <- struct{}{}
			<-a.release
		}
		if content == "mute" {
			return nil
		}
		if err := client.Push(&protobuf.SC_10998{Cmd: proto.Uint32(1)}); err != nil {
			return err
		}
		return client.Send(&protobuf.SC_10101{})
	})
	t.Cleanup(func() {
		server.Shutdown(0, 5*time.Second)
		<-end
	})
	a.address = address
	a.done = func() (all []string) {
		for {
			select {
			case request := <-requests:
				all = append(all, request)
			default:
				return all
			}
		}
	}
	return a
}

// enter is a new connection of the account.
func (a *oneAccount) enter(t *testing.T) *game {
	t.Helper()
	g := newGame(t, a.address)
	g.send(csServerLogin, 0, "ticket")
	g.want("entering", "10023/0")
	return g
}

// TestEngine_Left_AfterACut: the request the game was waiting for when its
// connection broke, sent again on the next one under each number it can have.
// It is answered and not done when it is certain that it is the same; when it
// may be another one, it is done.
func TestEngine_Left_AfterACut(t *testing.T) {
	const build = 12002
	type sent struct {
		id, number int
		content    string
	}
	for _, tt := range []struct {
		name  string
		after [][]sent // on each connection that follows; the first one did build number 7, "one"
		want  int      // how many builds were done
	}{
		{"the game gave the connection up: the same number", [][]sent{{{build, 7, "one"}}}, 1},
		{"it had gone back to the number: CS_11001 takes it", [][]sent{{{csLoadPlayer, 7, "again"}, {build, 8, "one"}}}, 1},
		{"answered, and built once more", [][]sent{{{csLoadPlayer, 8, "again"}, {build, 9, "one"}}}, 2},
		{"answered, and built once more without CS_11001", [][]sent{{{build, 8, "one"}}}, 2},
		{"another request under its number", [][]sent{{{build, 7, "two"}}}, 2},
		{"another request after going back", [][]sent{{{csLoadPlayer, 7, "again"}, {build, 8, "two"}}}, 2},
		{"another message with the same content", [][]sent{{{12004, 7, "one"}}}, 2},
		{"a login: the numbers start over", [][]sent{{{csLoadPlayer, 1, "login"}, {build, 7, "one"}}}, 2},
		{"something else first", [][]sent{{{csLoadPlayer, 7, "again"}, {12004, 8, "two"}, {build, 9, "one"}}}, 3},
		{"once more after the answer", [][]sent{{{build, 7, "one"}, {build, 8, "one"}}}, 2},
		{"cut again before sending it", [][]sent{{{csLoadPlayer, 7, "again"}}, {{csLoadPlayer, 8, "again"}, {build, 9, "one"}}}, 1},
		{"cut again as it was sent", [][]sent{{{csLoadPlayer, 7, "again"}, {build, 8, "one"}}, {{csLoadPlayer, 8, "again"}, {build, 9, "one"}}}, 1},
		{"cut again, with CS_11001 back to its number", [][]sent{{{csLoadPlayer, 7, "again"}}, {{csLoadPlayer, 7, "again"}, {build, 8, "one"}}}, 1},
		{"cut twice more, with CS_11001 back to its number", [][]sent{{{csLoadPlayer, 7, "again"}}, {{csLoadPlayer, 7, "again"}}, {{csLoadPlayer, 8, "again"}, {build, 9, "one"}}}, 1},
		{"SC_11002 late: CS_11001's own number", [][]sent{{{csLoadPlayer, 7, "again"}, {build, 7, "one"}}}, 1},
		{"SC_11002 late, answered and built once more", [][]sent{{{csLoadPlayer, 8, "again"}, {build, 8, "one"}}}, 2},
		{"cut as it entered", [][]sent{{}, {{csLoadPlayer, 7, "again"}, {build, 8, "one"}}}, 1},
		{"cut as it entered, answered and built once more", [][]sent{{}, {{csLoadPlayer, 8, "again"}, {build, 9, "one"}}}, 2},
		{"cut twice, nothing pending", [][]sent{{{csLoadPlayer, 8, "again"}}, {{csLoadPlayer, 9, "again"}, {build, 10, "one"}}}, 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a := newOneAccount(t)
			g := a.enter(t)
			g.send(build, 7, "one")
			g.want("the first", "10998/7", "10101/7")
			for _, requests := range tt.after {
				g.conn.Close()
				g = a.enter(t)
				for _, one := range requests {
					g.send(one.id, one.number, one.content)
					if one.id == csLoadPlayer {
						g.want("asking for its data", fmt.Sprintf("11002/%d", one.number))
						continue
					}
					// done or not, the game gets the answer and its pushes
					g.want(one.content, fmt.Sprintf("10998/%d", one.number), fmt.Sprintf("10101/%d", one.number))
				}
			}
			if got := a.done(); len(got) != tt.want {
				t.Errorf("the server did %q, want %d", got, tt.want)
			}
		})
	}
}

// TestEngine_Left_RefusedNow: the numbers don't tell whether the game waits for
// the request or does the same again. It is done as a new one; refused, it was
// the one before, and the game gets the answer it was waiting for. Past the
// time a game waits, it is a new one and its refusal goes out.
func TestEngine_Left_RefusedNow(t *testing.T) {
	a := newOneAccount(t)
	g := a.enter(t)
	g.send(12002, 7, "only once")
	g.want("the first", "10998/7", "10101/7")
	g.conn.Close()
	g = a.enter(t)
	g.send(csLoadPlayer, 8, "again")
	g.want("asking for its data", "11002/8")
	g.send(12002, 9, "only once")
	g.want("the same", "10998/9", "10101/9")
	g.send(12002, 10, "only once")
	g.want("once more, on the same connection", "10998/10", "12003/10")
	if got := a.done(); !slices.Equal(got, []string{"12002 only once"}) {
		t.Errorf("the server did %q", got)
	}
}

// TestEngine_Left_StillRunning: the game comes back while the server is still
// on its request. It is not run beside itself: the game waits, asks again and
// gets the answer. The answer had no connection to go out on, which is enough
// to know the request is pending under any number.
func TestEngine_Left_StillRunning(t *testing.T) {
	old := leftWait
	t.Cleanup(func() { leftWait = old })
	for _, load := range []int{0, 7, 8} {
		t.Run(fmt.Sprintf("CS_11001 with %d", load), func(t *testing.T) {
			leftWait = 200 * time.Millisecond
			a := newOneAccount(t)
			g := a.enter(t)
			g.send(12002, 7, "slow")
			<-a.started
			g.conn.Close()
			g = a.enter(t)
			number := 7
			if load != 0 {
				g.send(csLoadPlayer, load, "again")
				g.want("asking for its data", fmt.Sprintf("11002/%d", load))
				number = load + 1
			}
			g.send(12002, number, "slow")
			<-a.waited // and gets nothing
			close(a.release)
			g.send(12002, number, "slow")
			g.want("once it is over", fmt.Sprintf("10998/%d", number), fmt.Sprintf("10101/%d", number))
			g.send(12002, number, "slow")
			g.want("and sent again", fmt.Sprintf("10101/%d", number))
			if got := a.done(); !slices.Equal(got, []string{"12002 slow"}) {
				t.Errorf("the server did %q", got)
			}
		})
	}
}

// TestEngine_Left_Limits: what is kept has a size and a time. What went out
// behind an answer (the commander's data) is what goes when it is too much,
// and nothing is kept for good.
func TestEngine_Left_Limits(t *testing.T) {
	frame := []byte{0, 6, 0, 0x2e, 0xe2, 0, 7, 'x'} // CS_12002, number 7
	answer := make([]byte, 100)
	left := func(sent int) *Left {
		client := &Client{}
		client.last = lastRequest{frame: frame, sent: append(slices.Clone(answer), make([]byte, sent)...), answers: []span{{0, len(answer)}}, done: true, at: time.Now()}
		l := client.Left()
		<-l.ready
		return l
	}
	if l := left(10); len(l.sent) != 110 || l.number != 7 || l.Expired() {
		t.Errorf("a small answer: %d bytes kept, number %d", len(l.sent), l.number)
	}
	l := left(leftSize)
	if len(l.sent) != 100 || !slices.Equal(l.answers, []span{{0, 100}}) || l.number != 7 {
		t.Errorf("too much behind the answer: %d bytes kept, %v", len(l.sent), l.answers)
	}
	if is := l.pendingOn(7, time.Now()); is != pendingSure {
		t.Error("just left and not pending")
	}
	if is := l.pendingOn(8, l.at.Add(leftMaybe-time.Second)); is != pendingMaybe {
		t.Error("back while the game may still wait, and not perhaps pending")
	}
	if is := l.pendingOn(8, l.at.Add(leftMaybe)); is != pendingNo {
		t.Error("back later than the game waits, with nothing that says it is pending, and pending")
	}
	l.at = time.Now().Add(-leftKept - time.Second)
	if is := l.pendingOn(7, time.Now()); is != pendingNo || !l.Expired() {
		t.Error("kept past its time")
	}
	answer = make([]byte, leftSize+1)
	if l := left(0); l.number != 0 || l.sent != nil || !l.Expired() {
		t.Errorf("an answer too large: %d bytes kept, number %d", len(l.sent), l.number)
	}
}

// TestEngine_Left_NoAnswer: a request that got no answer leaves nothing: not
// the answer of the one before it.
func TestEngine_Left_NoAnswer(t *testing.T) {
	a := newOneAccount(t)
	g := a.enter(t)
	g.send(12002, 7, "one")
	g.want("the first", "10998/7", "10101/7")
	g.send(12004, 8, "mute")
	g.send(12002, 9, "one")
	g.want("the one without an answer, and the next", "10998/9", "10101/9")
	g.send(12004, 10, "mute")
	for i := 0; len(a.done()) < 1; i++ { // until the server had it
		if i > 400 {
			t.Fatal("the server did not get the last request")
		}
		time.Sleep(5 * time.Millisecond)
	}
	g.conn.Close()
	g = a.enter(t)
	g.send(12004, 10, "mute")
	g.send(12002, 11, "one")
	g.want("the same again, and the next", "10998/11", "10101/11")
}
