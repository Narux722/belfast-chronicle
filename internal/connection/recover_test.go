package connection

import (
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

// TestEngine_Panic_ClosesOnlyThatClient: a panic in a request's handler
// (here, one on purpose and a nil pointer) closes that client's connection
// and nothing else: the server keeps serving the ones that come in later,
// and does not keep counting a request in progress, which would hold up the
// orderly shutdown.
func TestEngine_Panic_ClosesOnlyThatClient(t *testing.T) {
	var requests, servedN atomic.Int32
	var null *Client
	server, direccion, _ := serverOfTest(t, func(client *Client, id int, payload []byte) error {
		switch requests.Add(1) {
		case 1:
			panic("on purpose")
		case 2:
			_ = null.Port // a nil pointer, like a handler's bug
		}
		servedN.Add(1)
		return nil
	})
	closed := func(name string) {
		t.Helper()
		conn := request(t, direccion)
		conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		if _, err := conn.Read(make([]byte, 16)); err != io.EOF {
			t.Fatalf("%s: the connection of the request that panicked was not closed (%v)", name, err)
		}
	}
	closed("panic on purpose")
	closed("nil pointer")
	// the server goes on: the third is served
	request(t, direccion)
	for i := 0; servedN.Load() == 0; i++ {
		if i > 400 {
			t.Fatal("after two panics the server did not serve the next client")
		}
		time.Sleep(5 * time.Millisecond)
	}
	for i := 0; server.handling.Load() != 0; i++ {
		if i > 400 {
			t.Fatalf("%d requests were left counted as in progress", server.handling.Load())
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// TestEngine_Panic_ReaderClosesOnlyThatClient: a panic while reading a
// client's frames is recovered there: that client is closed and leaves the
// server's list, and the panic does not reach the top of the goroutine,
// which would end the program.
func TestEngine_Panic_ReaderClosesOnlyThatClient(t *testing.T) {
	server, _, _ := serverOfTest(t, func(*Client, int, []byte) error { return nil })
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	far, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer far.Close()
	near, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer near.Close()
	client := newClient(near, server)
	server.addClient(client)
	func() {
		defer server.recoverReader(client)
		panic("on purpose")
	}()
	if !client.isClosed() {
		t.Fatal("the client whose reader panicked was not closed")
	}
	server.clientsMu.Lock()
	_, listed := server.clients[client.ID]
	server.clientsMu.Unlock()
	if listed {
		t.Fatal("the client whose reader panicked is still in the server's list")
	}
}
