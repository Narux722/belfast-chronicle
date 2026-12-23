package connection

import (
	"errors"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"time" // motor: (left.go)

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	queue "gopkg.in/eapache/queue.v1"

	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
	"github.com/ggmolly/belfast/internal/protocol"
)

const (
	packetQueueSize = 512
	packetPoolSize  = 128
)

var (
	errClientClosed = errors.New("client is closed")
	errQueueFull    = errors.New("client queue is full")

	nextClientID atomic.Uint64
)

type clientMetrics struct {
	queueMax      int // guarded by queueMu
	queueBlocks   uint64
	handlerErrors atomic.Uint64
	writeErrors   atomic.Uint64
	packets       atomic.Uint64
}

type Client struct {
	ID   uint64
	IP   net.IP
	Port int

	// Session, set by the game server login (CS_10022). Only touched by
	// handlers, which run one at a time per client.
	AccountID   uint32
	CommanderID uint32 // 0 until the account has a commander
	Loaded      bool   // motor: the commander's data went out on this connection (CS_11001), and the pushes reach it from then on

	conn   net.Conn
	server *Server

	// Replies are buffered until the current packet has been handled, then
	// flushed. Pushes wait in pushBuffer for the next Send (or the end of the
	// packet), the ones meant to follow the reply in trailBuffer.
	writeMu     sync.Mutex
	writeBuffer []byte
	pushBuffer  []byte
	trailBuffer []byte
	packetIndex int // index of the packet being handled, echoed in replies
	requestID   int // motor: the CS being handled, for the refusals' log line

	answers []span      // motor: where in writeBuffer the request's answer is (repeat.go)
	last    lastRequest // motor: for the request the game sends again (repeat.go)

	// motor: what the account's previous connection left (left.go)
	busy     sync.Mutex // held while a request is handled
	carried  *Left
	loadedAt int       // the number CS_11001 came with on this connection, 0 before it
	entered  time.Time // when it was given carried
	perhaps  *Left     // the request being handled may be this one again
	refused  bool      // the request being handled was refused

	packetQueue  *queue.Queue
	queueMu      sync.Mutex
	queueCond    *sync.Cond
	packetPool   chan []byte
	closed       bool
	closeHooks   []func() // guarded by queueMu, run once closed
	closeOnce    sync.Once
	dispatchOnce sync.Once
	metrics      clientMetrics
}

func newClient(conn net.Conn, server *Server) *Client {
	addr := conn.RemoteAddr().(*net.TCPAddr)
	client := &Client{
		ID:          nextClientID.Add(1),
		IP:          addr.IP,
		Port:        addr.Port,
		conn:        conn,
		server:      server,
		packetQueue: queue.New(),
		packetPool:  make(chan []byte, packetPoolSize),
	}
	client.queueCond = sync.NewCond(&client.queueMu)
	return client
}

// Send buffers a server message, its packet id is taken from the message
// name (SC_<id>). The pushes queued so far go out before it. Required fields
// left unset are sent as their zero value (protocol.FillRequired), so a
// message only spells out the fields that carry meaning.
func (client *Client) Send(msg proto.Message) error {
	client.logRefusal(msg)
	return client.buffer(msg, &client.writeBuffer)
}

// logRefusal logs a reply whose result isn't 0: the client shows it as an
// error_message tip ("Invalid Input." for 1), so it's worth knowing which
// request got it.
func (client *Client) logRefusal(msg proto.Message) {
	reflect := msg.ProtoReflect()
	field := reflect.Descriptor().Fields().ByName("result")
	if field == nil || field.Kind() != protoreflect.Uint32Kind || reflect.Get(field).Uint() == 0 {
		return
	}
	client.refused = true // motor: (left.go)
	id, _ := protocol.ServerPacketID(msg)
	logger.WithFields("Client",
		logger.FieldValue("request", client.requestID), // motor: which CS was refused (0 for a push of no request)
		logger.FieldValue("reply", id),
		logger.FieldValue("result", reflect.Get(field).Uint()),
		logger.FieldValue("commander", client.CommanderID),
	).Warn("request refused")
}

// Push queues a message caused by the request being handled (task progress,
// archive updates, new ships...): it goes out ahead of the next Send, the
// reply, or once the request is handled if there is none.
func (client *Client) Push(msg proto.Message) error {
	return client.buffer(msg, &client.pushBuffer)
}

// PushAfterReply queues a message that goes out after everything the request
// being handled sends, for the few the client expects behind the reply.
func (client *Client) PushAfterReply(msg proto.Message) error {
	return client.buffer(msg, &client.trailBuffer)
}

// buffer frames msg into dst; a reply (dst is writeBuffer) takes the queued
// pushes along first.
func (client *Client) buffer(msg proto.Message, dst *[]byte) error {
	id, err := protocol.ServerPacketID(msg)
	if err != nil {
		return err
	}
	payload, err := proto.Marshal(protocol.FillRequired(msg))
	if err != nil {
		return fmt.Errorf("SC_%d: %w", id, err)
	}
	client.writeMu.Lock()
	if dst == &client.writeBuffer {
		client.writeBuffer = append(client.writeBuffer, client.pushBuffer...)
		client.pushBuffer = client.pushBuffer[:0]
	}
	start := len(*dst)
	framed, err := protocol.AppendFrame(*dst, id, client.packetIndex, payload) // motor: a payload too large is refused, not sent with a wrong size
	*dst = framed
	if dst == &client.writeBuffer { // motor: what a request sent again is answered with (repeat.go)
		client.answers = append(client.answers, span{start, len(framed)})
	}
	client.writeMu.Unlock()
	if err != nil { // motor: (protocol.ErrFrameTooLarge)
		return fmt.Errorf("SC_%d (%d bytes): %w", id, len(payload), err)
	}
	logger.LogEvent("Connection", "Send", fmt.Sprintf("SC_%d - %d bytes buffered", id, len(payload)), logger.LOG_LEVEL_DEBUG)
	return nil
}

// Disconnect buffers SC_10999 (disconnected from server), reasons are defined in consts/disconnect_reasons.go
func (client *Client) Disconnect(reason uint8) error {
	return client.Send(&protobuf.SC_10999{
		Reason: proto.Uint32(uint32(reason)),
	})
}

// flush writes the buffered replies to the socket, then the pushes left.
func (client *Client) flush() error {
	client.writeMu.Lock()
	defer client.writeMu.Unlock()
	_, err := client.flushLocked()
	return err
}

// motor: flushRequest is flush at the end of a request: what goes out is kept
// as its answer, in case the game sends it again (repeat.go). The two buffers
// trade places, so nothing is copied.
func (client *Client) flushRequest() error {
	client.writeMu.Lock()
	defer client.writeMu.Unlock()
	last := &client.last
	client.answers, last.answers = last.answers[:0], client.answers
	written, err := client.flushLocked()
	last.done, last.lost, last.at = true, err != nil, time.Now()
	if len(written) > 0 {
		last.sent, client.writeBuffer = written, last.sent[:0]
	} else {
		last.sent = last.sent[:0] // not what went out for the one before
	}
	return err
}

// motor: flushLocked is what flush and flushRequest share: it tells what was
// written, still in writeBuffer's array.
func (client *Client) flushLocked() (written []byte, err error) {
	client.writeBuffer = append(append(client.writeBuffer, client.pushBuffer...), client.trailBuffer...)
	client.pushBuffer, client.trailBuffer = client.pushBuffer[:0], client.trailBuffer[:0]
	client.answers = client.answers[:0] // motor: (flushRequest took the request's)
	if len(client.writeBuffer) == 0 {
		return nil, nil // motor: what was written, for a request that comes again (repeat.go)
	}
	written = client.writeBuffer // motor: what was written, for a request that comes again (repeat.go)
	_, err = client.conn.Write(written)
	client.writeBuffer = client.writeBuffer[:0]
	if err != nil {
		client.metrics.writeErrors.Add(1) // motor: what was written goes back with it
	}
	return written, err // motor: what was written, for a request that comes again (repeat.go)
}

func (client *Client) Close() {
	client.closeWithError(nil)
}

func (client *Client) closeWithError(err error) {
	client.closeOnce.Do(func() {
		client.queueMu.Lock()
		client.closed = true
		hooks := client.closeHooks
		client.closeHooks = nil
		client.queueCond.Broadcast()
		client.queueMu.Unlock()
		if err != nil && !isClosedConnError(err) {
			logger.LogEvent("Client", "Close", fmt.Sprintf("%s:%d -> %v", client.IP, client.Port, err), logger.LOG_LEVEL_ERROR)
		}
		_ = client.conn.Close()
		client.logMetrics()
		for _, hook := range hooks {
			hook()
		}
	})
}

// OnClose runs fn once the connection is closed, right away if it already is.
func (client *Client) OnClose(fn func()) {
	client.queueMu.Lock()
	if !client.closed {
		client.closeHooks = append(client.closeHooks, fn)
		client.queueMu.Unlock()
		return
	}
	client.queueMu.Unlock()
	fn()
}

// Run queues fn on the client's dispatcher: it runs between two packets, like
// a handler, and what it sends (client.Push) is flushed right after. It is how
// another client's request reaches this one (a friend request, a private
// message). It fails without waiting when the client is closed or its queue
// is full.
func (client *Client) Run(fn func(client *Client) error) error {
	client.queueMu.Lock()
	defer client.queueMu.Unlock()
	if client.closed {
		return errClientClosed
	}
	if client.packetQueue.Length() >= packetQueueSize {
		return errQueueFull
	}
	client.packetQueue.Add(fn)
	client.queueCond.Signal()
	return nil
}

// motor: Requests is how many requests the client has made on this connection.
func (client *Client) Requests() uint64 {
	return client.metrics.packets.Load()
}

func (client *Client) isClosed() bool {
	client.queueMu.Lock()
	defer client.queueMu.Unlock()
	return client.closed
}

func (client *Client) logMetrics() {
	client.queueMu.Lock()
	queueMax := client.metrics.queueMax
	queueBlocks := client.metrics.queueBlocks
	client.queueMu.Unlock()
	logger.LogEvent("Metrics", "ClientStats", fmt.Sprintf("%s:%d queueMax=%d queueBlocks=%d handlerErrors=%d writeErrors=%d packets=%d",
		client.IP, client.Port, queueMax, queueBlocks,
		client.metrics.handlerErrors.Load(), client.metrics.writeErrors.Load(), client.metrics.packets.Load()), logger.LOG_LEVEL_INFO)
}

func (client *Client) startDispatcher() {
	client.dispatchOnce.Do(func() {
		go client.dispatchLoop()
	})
}

func (client *Client) enqueuePacket(packet []byte) error {
	client.queueMu.Lock()
	defer client.queueMu.Unlock()
	for client.packetQueue.Length() >= packetQueueSize && !client.closed {
		client.metrics.queueBlocks++
		logger.LogEvent("Metrics", "QueueBlock", fmt.Sprintf("%s:%d depth=%d", client.IP, client.Port, client.packetQueue.Length()), logger.LOG_LEVEL_DEBUG)
		client.queueCond.Wait()
	}
	if client.closed {
		return errClientClosed
	}
	client.packetQueue.Add(packet)
	depth := client.packetQueue.Length()
	if depth > client.metrics.queueMax {
		client.metrics.queueMax = depth
		logger.LogEvent("Metrics", "QueueDepth", fmt.Sprintf("%s:%d depth=%d", client.IP, client.Port, depth), logger.LOG_LEVEL_DEBUG)
	}
	client.queueCond.Signal()
	return nil
}

func (client *Client) dispatchLoop() {
	for {
		client.queueMu.Lock()
		for client.packetQueue.Length() == 0 && !client.closed {
			client.queueCond.Wait()
		}
		if client.closed {
			client.drainQueueLocked()
			client.queueMu.Unlock()
			return
		}
		item := client.packetQueue.Remove()
		client.queueCond.Signal()
		client.queueMu.Unlock()

		err := client.handle(item) // motor: counted for an orderly stop, and a panic in it closes this client only (recover.go)
		if err != nil {
			client.closeWithError(err)
			return
		}
	}
}

// handlePacket runs the dispatcher on a complete frame and flushes its replies.
func (client *Client) handlePacket(packet []byte) error {
	header := protocol.ParseHeader(packet)
	client.writeMu.Lock()
	client.packetIndex = header.Index
	client.requestID = header.ID        // motor: for the refusals' log line
	client.answers = client.answers[:0] // motor: (repeat.go)
	client.writeMu.Unlock()
	if client.last.repeats(packet) { // motor: the last request sent again is not done twice (repeat.go)
		return client.answerAgain()
	}
	client.last.remember(packet, header.Index) // motor: (repeat.go)
	if err := client.server.dispatcher(client, header.ID, packet[protocol.HeaderSize:]); err != nil {
		client.metrics.handlerErrors.Add(1)
		return err
	}
	return client.flushRequest() // motor: (repeat.go)
}

// runQueued runs a function queued by Run and flushes what it sent. Its
// pushes carry index 0: they answer no request.
func (client *Client) runQueued(fn func(*Client) error) error {
	client.writeMu.Lock()
	client.packetIndex = 0
	client.requestID = 0 // motor: the request a refused reply is logged with
	client.writeMu.Unlock()
	if err := fn(client); err != nil {
		client.metrics.handlerErrors.Add(1)
		return err
	}
	return client.flush()
}

func (client *Client) acquirePacketBuffer(size int) []byte {
	select {
	case buf := <-client.packetPool:
		if cap(buf) >= size {
			return buf[:size]
		}
	default:
	}
	return make([]byte, size)
}

func (client *Client) releasePacketBuffer(buffer []byte) {
	select {
	case client.packetPool <- buffer[:0]:
	default:
	}
}

func (client *Client) drainQueueLocked() {
	for client.packetQueue.Length() > 0 {
		if packet, ok := client.packetQueue.Remove().([]byte); ok {
			client.releasePacketBuffer(packet)
		}
	}
}
