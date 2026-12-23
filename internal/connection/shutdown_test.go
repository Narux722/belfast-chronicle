package connection

import (
	"io"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/consts"
	"github.com/ggmolly/belfast/internal/protobuf"
	"github.com/ggmolly/belfast/internal/protocol"
)

// serverOfTest starts a server on a free 127.0.0.1 port with that dispatcher
// and returns its address and a channel with what Run returns.
func serverOfTest(t *testing.T, dispatch Dispatcher) (*Server, string, <-chan error) {
	t.Helper()
	server := NewServer("127.0.0.1:0", dispatch)
	end := make(chan error, 1)
	go func() { end <- server.Run() }()
	for i := 0; server.Addr() == nil; i++ {
		if i > 400 {
			t.Fatal("the server did not start listening")
		}
		time.Sleep(5 * time.Millisecond)
	}
	return server, server.Addr().String(), end
}

// request opens a connection and sends an empty request.
func request(t *testing.T, direccion string) net.Conn {
	t.Helper()
	conn, err := net.Dial("tcp", direccion)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	frame, err := protocol.AppendFrame(nil, 10022, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Write(frame); err != nil {
		t.Fatal(err)
	}
	return conn
}

// TestEngine_Off_WaitRequestInCourse: on shutting down, the server stops
// accepting connections, waits for the request being served to finish,
// notifies the client and closes it; Run returns without an error.
func TestEngine_Off_WaitRequestInCourse(t *testing.T) {
	started := make(chan struct{})
	var finished atomic.Bool
	server, direccion, end := serverOfTest(t, func(client *Client, id int, payload []byte) error {
		close(started)
		time.Sleep(300 * time.Millisecond)
		finished.Store(true)
		return nil
	})
	conn := request(t, direccion)
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("the request did not reach the dispatcher")
	}

	if server.Shutdown(consts.DR_CONNECTION_TO_SERVER_LOST, 5*time.Second) {
		t.Fatal("the shutdown says a request was left unfinished")
	}
	if !finished.Load() {
		t.Fatal("the shutdown returned before the request in progress finished")
	}
	select {
	case err := <-end:
		if err != nil {
			t.Fatalf("Run returned %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Run did not return after the shutdown")
	}
	// the client receives the disconnection notice and then the close
	conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	received, err := io.ReadAll(conn)
	if err != nil {
		t.Fatalf("reading what the server sent: %v", err)
	}
	if len(received) < protocol.HeaderSize || protocol.ParseHeader(received).ID != 10999 {
		t.Fatalf("the client did not receive the disconnection notice (%d bytes)", len(received))
	}
	// and nobody else comes in
	if other, err := net.DialTimeout("tcp", direccion, time.Second); err == nil {
		other.Close()
		t.Fatal("the server accepted a connection after the shutdown")
	}
}

// TestEngine_Off_NoWaitMoreOfCap: a request that does not finish does not
// hold the shutdown longer than the cap it is given, and the shutdown says so.
func TestEngine_Off_NoWaitMoreOfCap(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	server, direccion, _ := serverOfTest(t, func(client *Client, id int, payload []byte) error {
		close(started)
		<-release
		return nil
	})
	request(t, direccion)
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("the request did not reach the dispatcher")
	}
	before := time.Now()
	if !server.Shutdown(consts.DR_CONNECTION_TO_SERVER_LOST, 150*time.Millisecond) {
		t.Fatal("the shutdown did not report that a request was left unfinished")
	}
	if took := time.Since(before); took > 2*time.Second {
		t.Fatalf("the shutdown took %s with a 150 ms cap", took)
	}
}

// TestEngine_Off_FrozenGame: a game that stopped reading, with more on its way
// than fits, doesn't hold the shutdown.
func TestEngine_Off_FrozenGame(t *testing.T) {
	sent := make(chan struct{})
	server, address, _ := serverOfTest(t, func(client *Client, id int, payload []byte) error {
		defer close(sent)
		for range 500 { // 30 MB
			if err := client.Send(&protobuf.SC_10801{GatewayIp: proto.String(strings.Repeat("x", 60000))}); err != nil {
				return err
			}
		}
		return nil
	})
	request(t, address) // and it reads nothing
	select {
	case <-sent:
	case <-time.After(5 * time.Second):
		t.Fatal("the request did not reach the dispatcher")
	}
	over := make(chan struct{})
	go func() {
		server.Shutdown(consts.DR_CONNECTION_TO_SERVER_LOST, 150*time.Millisecond)
		close(over)
	}()
	select {
	case <-over:
	case <-time.After(lastWrite + 5*time.Second):
		t.Fatal("a game that doesn't read holds the shutdown")
	}
}

// TestEngine_Off_WithoutNobody: without connections or requests, the shutdown is immediate.
func TestEngine_Off_WithoutNobody(t *testing.T) {
	server, _, end := serverOfTest(t, func(client *Client, id int, payload []byte) error { return nil })
	before := time.Now()
	if server.Shutdown(consts.DR_CONNECTION_TO_SERVER_LOST, 5*time.Second) {
		t.Fatal("a request was left unfinished without there being any")
	}
	if took := time.Since(before); took > time.Second {
		t.Fatalf("the shutdown without anybody took %s", took)
	}
	select {
	case err := <-end:
		if err != nil {
			t.Fatalf("Run returned %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Run did not return")
	}
}
