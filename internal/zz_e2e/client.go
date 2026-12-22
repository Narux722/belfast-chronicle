// Package e2e is a scratch end-to-end test client (main session,
// 2026-11-29): it speaks the game's TCP protocol to a test server the way
// the official client does, with the server's own protobuf types, so whole
// flows (account creation, login burst, sorties, shops, events...) can be
// checked packet by packet. Only for test servers on DB copies. Delete when
// the testing is done.
package e2e

import (
	"bytes"
	"compress/zlib"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
	"github.com/ggmolly/belfast/internal/protocol"
)

// Client is one connection to a test server.
type Client struct {
	conn  net.Conn
	index int
	// CommanderID is set once logged in.
	CommanderID uint32
	tr          *transcript // E2E_TRANSCRIPT (transcript.go)
}

// Dial connects to a test server (e.g. "127.0.0.1:18080").
func Dial(addr string) (*Client, error) {
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return nil, err
	}
	return &Client{conn: conn, tr: newTranscript()}, nil
}

// Close closes the connection.
func (c *Client) Close() error { c.tr.close(); return c.conn.Close() }

// send frames a client message.
func (c *Client) send(req proto.Message) error {
	id, err := protocol.ClientPacketID(req)
	if err != nil {
		return err
	}
	payload, err := proto.Marshal(protocol.FillRequired(req))
	if err != nil {
		return err
	}
	c.index++
	c.tr.write("cs", req)
	frame, err := protocol.AppendFrame(nil, id, c.index, payload)
	if err != nil {
		return err
	}
	_, err = c.conn.Write(frame)
	return err
}

// read reads one server message, nil with no error on a timeout.
func (c *Client) read(deadline time.Time) (proto.Message, error) {
	c.conn.SetReadDeadline(deadline)
	frame, err := protocol.ReadFrame(c.conn)
	if err != nil {
		var netErr net.Error
		if errors.As(err, &netErr) && netErr.Timeout() {
			return nil, nil
		}
		return nil, err
	}
	header := protocol.ParseHeader(frame)
	payload := frame[protocol.HeaderSize:]
	if frame[2] == 0x01 {
		r, err := zlib.NewReader(bytes.NewReader(payload))
		if err != nil {
			return nil, err
		}
		if payload, err = io.ReadAll(r); err != nil {
			return nil, err
		}
	}
	prototype := protocol.ServerMessage(header.ID)
	if prototype == nil {
		return nil, fmt.Errorf("unknown server packet %d", header.ID)
	}
	msg := prototype.ProtoReflect().New().Interface()
	if err := proto.Unmarshal(payload, msg); err != nil {
		return nil, fmt.Errorf("SC_%d: %w", header.ID, err)
	}
	c.tr.write("sc", msg)
	return msg, nil
}

// Call sends req and reads until its reply (the packet id after the
// request's) arrives, then for trail more for what follows the reply. It
// returns the reply and every other message received (pushes).
func (c *Client) Call(req proto.Message, trail time.Duration) (proto.Message, []proto.Message, error) {
	id, err := protocol.ClientPacketID(req)
	if err != nil {
		return nil, nil, err
	}
	sent := time.Now()
	if err := c.send(req); err != nil {
		return nil, nil, err
	}
	var reply proto.Message
	var pushes []proto.Message
	deadline := time.Now().Add(10 * time.Second)
	for reply == nil {
		msg, err := c.read(deadline)
		if err != nil {
			return nil, pushes, err
		}
		if msg == nil {
			return nil, pushes, fmt.Errorf("CS_%d: no reply within 10s", id)
		}
		if replyID, _ := protocol.ServerPacketID(msg); replyID == id+1 {
			reply = msg
			timed(id, time.Since(sent))
		} else {
			pushes = append(pushes, msg)
		}
	}
	if trail > 0 {
		pushes = append(pushes, c.Drain(trail)...)
	}
	return reply, pushes, nil
}

// Send sends req without waiting for anything (for requests without reply).
func (c *Client) Send(req proto.Message) error { return c.send(req) }

// Drain reads whatever arrives within d.
func (c *Client) Drain(d time.Duration) []proto.Message {
	var msgs []proto.Message
	deadline := time.Now().Add(d)
	for {
		msg, err := c.read(deadline)
		if err != nil || msg == nil {
			return msgs
		}
		msgs = append(msgs, msg)
	}
}

// Result is a message's result field, ok false when it has none.
func Result(msg proto.Message) (uint32, bool) {
	if msg == nil {
		return 0, false
	}
	r := msg.ProtoReflect()
	field := r.Descriptor().Fields().ByName("result")
	if field == nil || field.Kind() != protoreflect.Uint32Kind {
		field = r.Descriptor().Fields().ByName("ret")
		if field == nil || field.Kind() != protoreflect.Uint32Kind {
			return 0, false
		}
	}
	return uint32(r.Get(field).Uint()), true
}

// Find returns the first message of type T in msgs.
func Find[T proto.Message](msgs []proto.Message) (T, bool) {
	for _, msg := range msgs {
		if typed, ok := msg.(T); ok {
			return typed, true
		}
	}
	var zero T
	return zero, false
}

// ActivityOpen tells whether activity id is open in a login burst: listed in
// SC_11200 with no stop time or one still ahead. The rotation's calendar
// decides which events are; the local layer sends finished reward pages
// already expired.
func ActivityOpen(msgs []proto.Message, id uint32) bool {
	list, ok := Find[*protobuf.SC_11200](msgs)
	if !ok {
		return false
	}
	for _, a := range list.GetActivityList() {
		if a.GetId() == id {
			return a.GetStopTime() == 0 || a.GetStopTime() > uint32(time.Now().Unix())
		}
	}
	return false
}

// Name is a message's type name (SC_xxxxx).
func Name(msg proto.Message) string {
	if msg == nil {
		return "<nil>"
	}
	return string(msg.ProtoReflect().Descriptor().Name())
}

// Names lists the type names of msgs.
func Names(msgs []proto.Message) []string {
	names := make([]string, len(msgs))
	for i, msg := range msgs {
		names[i] = Name(msg)
	}
	return names
}

// loginGame finishes a login once the gateway answered: CS_10022 with the
// ticket, a commander created when the account has none (CS_10024 with nick
// and ship), then CS_11001 and the login burst up to SC_11002.
func (c *Client) loginGame(account uint32, ticket, nick string, ship uint32) ([]proto.Message, error) {
	reply, _, err := c.Call(&protobuf.CS_10022{
		AccountId: proto.Uint32(account), ServerTicket: proto.String(ticket), Platform: proto.String("0"),
		Serverid: proto.Uint32(1), CheckKey: proto.String("e2e"), DeviceId: proto.String("e2e"),
	}, 0)
	if err != nil {
		return nil, err
	}
	login := reply.(*protobuf.SC_10023)
	if login.GetResult() != 0 {
		return nil, fmt.Errorf("SC_10023 result %d", login.GetResult())
	}
	c.CommanderID = login.GetUserId()
	if c.CommanderID == 0 {
		if nick == "" {
			return nil, errors.New("account without commander")
		}
		created, _, err := c.Call(&protobuf.CS_10024{NickName: proto.String(nick), ShipId: proto.Uint32(ship), DeviceId: proto.String("e2e")}, 0)
		if err != nil {
			return nil, err
		}
		if r, _ := Result(created); r != 0 {
			return nil, fmt.Errorf("SC_10025 result %d", r)
		}
		c.CommanderID = created.(*protobuf.SC_10025).GetUserId()
	}
	_, burst, err := c.Call(&protobuf.CS_11001{Timestamp: proto.Uint32(0)}, 0)
	if err != nil {
		return burst, err
	}
	return append(burst, c.Drain(time.Second)...), nil
}

// NewAccount logs in as a new SDK account uid (CS_10020), creating its
// commander with nick and starter ship. It returns the login burst.
func NewAccount(addr, uid, nick string, ship uint32) (*Client, []proto.Message, error) {
	c, err := Dial(addr)
	if err != nil {
		return nil, nil, err
	}
	reply, _, err := c.Call(&protobuf.CS_10020{LoginType: proto.Uint32(1), Arg1: proto.String("e2e"), Arg2: proto.String(uid), CheckKey: proto.String("e2e"), Device: proto.Uint32(11)}, 0)
	if err != nil {
		return nil, nil, err
	}
	gateway := reply.(*protobuf.SC_10021)
	if gateway.GetResult() != 0 {
		return nil, nil, fmt.Errorf("SC_10021 result %d", gateway.GetResult())
	}
	c.Close()
	// the official client reconnects to the game server
	if c, err = Dial(addr); err != nil {
		return nil, nil, err
	}
	burst, err := c.loginGame(gateway.GetAccountId(), gateway.GetServerTicket(), nick, ship)
	return c, burst, err
}

// LoginCommander logs in as an existing commander of the DB at dbPath (a
// copy the test server uses), signing a ticket with its key. It returns the
// login burst.
func LoginCommander(addr, dbPath string, commanderID uint32) (*Client, []proto.Message, error) {
	store, err := db.Open(dbPath)
	if err != nil {
		return nil, nil, err
	}
	ctx := context.Background()
	key, err := store.Queries.GetSetting(ctx, "ticket_key")
	if err != nil {
		return nil, nil, err
	}
	commander, err := store.Queries.GetCommander(ctx, commanderID)
	if err != nil {
		return nil, nil, err
	}
	payload := binary.BigEndian.AppendUint32(nil, commander.AccountID)
	mac := hmac.New(sha256.New, key)
	mac.Write(payload)
	ticket := hex.EncodeToString(append(payload, mac.Sum(nil)[:16]...))
	c, err := Dial(addr)
	if err != nil {
		return nil, nil, err
	}
	burst, err := c.loginGame(commander.AccountID, ticket, "", 0)
	return c, burst, err
}

// Request times, for performance work: with E2E_TIMES set to a file, every
// Call adds a line to it, "CS_<id> <microseconds>", from the request sent to
// its reply read. Runs of the same tests against two builds of the server
// then give each request's time with one and the other.
var times struct {
	once sync.Once
	mu   sync.Mutex
	file *os.File
}

func timed(id int, elapsed time.Duration) {
	times.once.Do(func() {
		if path := os.Getenv("E2E_TIMES"); path != "" {
			times.file, _ = os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		}
	})
	if times.file == nil {
		return
	}
	times.mu.Lock()
	defer times.mu.Unlock()
	fmt.Fprintf(times.file, "CS_%d %d\n", id, elapsed.Microseconds())
}

// ReadData reads one of the server's data files (a path under data/EN).
func ReadData(path string, into any) error {
	raw, err := os.ReadFile("../../data/EN/" + path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}
