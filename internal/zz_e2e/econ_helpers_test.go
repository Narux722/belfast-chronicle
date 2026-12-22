package e2e

// Economy and life QA: common helpers. The econ_* tests only run with
// ECON_ADDR (test server) and, for those that log in as commander 1, ECON_DB
// (a copy of the database that server uses). Never against the real server.

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

func econAddr(t *testing.T) string {
	addr := os.Getenv("ECON_ADDR")
	if addr == "" {
		t.Skip("ECON_ADDR not set")
	}
	return addr
}

func econDB(t *testing.T) string {
	path := os.Getenv("ECON_DB")
	if path == "" {
		t.Skip("ECON_DB not set")
	}
	return path
}

// econNew creates a new QA account; the uid carries tag and the time.
func econNew(t *testing.T, tag string) (*Client, []proto.Message) {
	addr := econAddr(t)
	uid := fmt.Sprintf("qa-econ-%s-%d", tag, time.Now().UnixNano())
	c, burst, err := NewAccount(addr, uid, "QAEconomia", 101171)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	t.Logf("new commander %d (%s), burst %d msgs", c.CommanderID, uid, len(burst))
	return c, burst
}

// econCmd1 logs in as commander 1 on the DB copy.
func econCmd1(t *testing.T) (*Client, []proto.Message) {
	addr := econAddr(t)
	c, burst, err := LoginCommander(addr, econDB(t), 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	t.Logf("commander 1 logged in, burst %d msgs", len(burst))
	return c, burst
}

// call sends req and returns the reply and pushes, failing on transport errors.
func ecCall(t *testing.T, c *Client, req proto.Message, trail time.Duration) (proto.Message, []proto.Message) {
	t.Helper()
	reply, pushes, err := c.Call(req, trail)
	if err != nil {
		t.Fatalf("%s: %v (pushes %v)", Name(req), err, Names(pushes))
	}
	return reply, pushes
}

// res is the result of a reply (-1 when it has none).
func ecRes(msg proto.Message) int {
	r, ok := Result(msg)
	if !ok {
		return -1
	}
	return int(r)
}

// short renders a message in one line, cut to n characters.
func ecShort(msg proto.Message, n int) string {
	if msg == nil {
		return "<nil>"
	}
	s := prototext.MarshalOptions{}.Format(msg)
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > n {
		s = s[:n] + "…"
	}
	return Name(msg) + "{" + s + "}"
}

// check logs one QA row (grep CHECK in the output); one that isn't met fails
// the test.
func ecCheck(t *testing.T, flow, sent, expected, current string, ok bool) {
	t.Helper()
	state := "OK"
	if !ok {
		state = "FAIL"
	}
	ecNote(t, flow, sent, expected, current, state)
}

// note logs a row with its state: INFO says something of the copy, NOT
// TESTED that the check could not be made, a FAIL fails the test.
func ecNote(t *testing.T, flow, sent, expected, current, state string) {
	t.Helper()
	if state == "FAIL" {
		t.Errorf("CHECK | %s | %s | %s | %s | %s", flow, sent, expected, current, state)
		return
	}
	t.Logf("CHECK | %s | %s | %s | %s | %s", flow, sent, expected, current, state)
}

// resources reads the resource list of an SC_11003 or SC_11004 in msgs (the
// last one wins).
func ecResources(msgs []proto.Message) map[uint32]uint32 {
	out := map[uint32]uint32{}
	for _, msg := range msgs {
		switch m := msg.(type) {
		case *protobuf.SC_11003:
			for _, r := range m.GetResourceList() {
				out[r.GetType()] = r.GetNum()
			}
		case *protobuf.SC_11004:
			for _, r := range m.GetResourceList() {
				out[r.GetType()] = r.GetNum()
			}
		}
	}
	return out
}

// items reads the item counts of SC_15001 in msgs.
func ecItems(msgs []proto.Message) map[uint32]uint32 {
	out := map[uint32]uint32{}
	for _, msg := range msgs {
		if m, ok := msg.(*protobuf.SC_15001); ok {
			for _, it := range m.GetItemList() {
				out[it.GetId()] = it.GetCount()
			}
		}
	}
	return out
}

// dropsString renders a drop list.
func ecDrops(drops []*protobuf.DROPINFO) string {
	var parts []string
	for _, d := range drops {
		parts = append(parts, fmt.Sprintf("%d:%d×%d", d.GetType(), d.GetId(), d.GetNumber()))
	}
	return "[" + strings.Join(parts, " ") + "]"
}

// all returns every message of type T in msgs.
func ecAll[T proto.Message](msgs []proto.Message) []T {
	var out []T
	for _, msg := range msgs {
		if typed, ok := msg.(T); ok {
			out = append(out, typed)
		}
	}
	return out
}

func ecU32(v uint32) *uint32 { return proto.Uint32(v) }

func ecU32s(v string) *string { return proto.String(v) }

// ecInfinite is what the infinite resources layer keeps gold and oil at
// (data/EN/server/infinite_resources.json, which the test server reads).
func ecInfinite(t *testing.T) (gold, oil uint32) {
	t.Helper()
	raw, err := os.ReadFile("../../data/EN/server/infinite_resources.json")
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Gold uint32 `json:"gold"`
		Oil  uint32 `json:"oil"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	return cfg.Gold, cfg.Oil
}
