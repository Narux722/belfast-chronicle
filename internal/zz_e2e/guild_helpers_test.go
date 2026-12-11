package e2e

// QA guild/social (scratch, 2026-11-29): helpers for the guild_* tests.
// Env: E2E_ADDR (test server), E2E_DB (its DB copy, for commander 1).

import (
	"os"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protocol"
)

// gEnv returns the test server address and DB copy, skipping without them.
func gEnv(t *testing.T) (string, string) {
	t.Helper()
	addr, dbPath := os.Getenv("E2E_ADDR"), os.Getenv("E2E_DB")
	if addr == "" || dbPath == "" || os.Getenv("E2E_GUILD") == "" {
		t.Skip("E2E_ADDR / E2E_DB / E2E_GUILD not set")
	}
	return addr, dbPath
}

// gText is a message as one line of prototext, cut at max runes (0 whole).
func gText(msg proto.Message, max int) string {
	if msg == nil {
		return "<nil>"
	}
	s := Name(msg) + "{" + strings.Join(strings.Fields(prototext.MarshalOptions{}.Format(msg)), " ") + "}"
	if r := []rune(s); max > 0 && len(r) > max {
		return string(r[:max]) + "…"
	}
	return s
}

// gCall calls req, logs the reply and the pushes, and returns them.
func gCall(t *testing.T, c *Client, req proto.Message, trail time.Duration, max int) (proto.Message, []proto.Message) {
	t.Helper()
	reply, pushes, err := c.Call(req, trail)
	t.Logf(">> %s", gText(req, 300))
	if err != nil {
		t.Errorf("   error: %v (pushes %v)", err, Names(pushes))
		return nil, pushes
	}
	t.Logf("<< %s", gText(reply, max))
	for _, p := range pushes {
		t.Logf("   push %s", gText(p, max))
	}
	return reply, pushes
}

// gCallAs sends req and reads until a message named replyName arrives (for
// requests whose reply isn't CS+1, like CS_60037 → SC_60000), then trail.
func gCallAs(t *testing.T, c *Client, req proto.Message, replyName string, trail time.Duration, max int) (proto.Message, []proto.Message) {
	t.Helper()
	t.Logf(">> %s (waits %s)", gText(req, 300), replyName)
	if err := c.Send(req); err != nil {
		t.Errorf("   send: %v", err)
		return nil, nil
	}
	var reply proto.Message
	var pushes []proto.Message
	deadline := time.Now().Add(10 * time.Second)
	for reply == nil {
		msg, err := c.read(deadline)
		if err != nil || msg == nil {
			t.Errorf("   no %s within 10s (err %v, pushes %v)", replyName, err, Names(pushes))
			return nil, pushes
		}
		if Name(msg) == replyName {
			reply = msg
		} else {
			pushes = append(pushes, msg)
		}
	}
	if trail > 0 {
		pushes = append(pushes, c.Drain(trail)...)
	}
	t.Logf("<< %s", gText(reply, max))
	for _, p := range pushes {
		t.Logf("   push %s", gText(p, max))
	}
	return reply, pushes
}

// gResult is a reply's result, -1 without one.
func gResult(msg proto.Message) int {
	if r, ok := Result(msg); ok {
		return int(r)
	}
	return -1
}

// gSendRaw sends packet id with varint fields (field number -> value), for
// client packets the server has no type for (CS_62026...).
func gSendRaw(c *Client, id int, fields map[protowire.Number]uint64) error {
	var payload []byte
	for n := protowire.Number(1); n <= 16; n++ {
		if v, ok := fields[n]; ok {
			payload = protowire.AppendTag(payload, n, protowire.VarintType)
			payload = protowire.AppendVarint(payload, v)
		}
	}
	c.index++
	frame, err := protocol.AppendFrame(nil, id, c.index, payload)
	if err != nil {
		return err
	}
	_, err = c.conn.Write(frame)
	return err
}
