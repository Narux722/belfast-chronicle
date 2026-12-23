package connection

import (
	"fmt"
	"runtime/debug"

	"github.com/ggmolly/belfast/internal/logger"
)

// recoverReader ends a connection whose frame reader panicked: the panic is
// logged with its stack and that client is closed and removed, while the
// server keeps serving the others. A panic in a goroutine without recover
// ends the whole program, and the frame reader is the one that takes what
// comes from the network.
func (server *Server) recoverReader(client *Client) {
	recovered := recover()
	if recovered == nil {
		return
	}
	logger.LogEvent("Server", "Panic", fmt.Sprintf("reading the frames of %s:%d: %v\n%s", client.IP, client.Port, recovered, debug.Stack()), logger.LOG_LEVEL_ERROR)
	server.removeClient(client)
}

// handle runs one item of the client's queue: a request through its handler,
// or a function queued by Run. The server counts it as being handled, for an
// orderly stop to wait for.
//
// A panic in it is that request's failure, not the server's: it is logged
// with its stack and returned as the error that closes this client, which
// can connect again. Without this one bad request, of any client or of a
// background push, took the whole server down.
func (client *Client) handle(item any) (err error) {
	client.server.handling.Add(1)
	defer client.server.handling.Add(-1)
	defer func() {
		recovered := recover()
		if recovered == nil {
			return
		}
		client.metrics.handlerErrors.Add(1)
		logger.LogEvent("Client", "Panic", fmt.Sprintf("request %d of %s:%d: %v\n%s", client.requestID, client.IP, client.Port, recovered, debug.Stack()), logger.LOG_LEVEL_ERROR)
		err = fmt.Errorf("panic in the handler of request %d: %v", client.requestID, recovered)
	}()
	switch item := item.(type) {
	case []byte:
		client.metrics.packets.Add(1)
		client.busy.Lock() // for what the connection leaves to the next one (left.go)
		defer client.busy.Unlock()
		err = client.handlePacket(item)
		client.releasePacketBuffer(item)
	case func(*Client) error:
		err = client.runQueued(item)
	}
	return err
}
