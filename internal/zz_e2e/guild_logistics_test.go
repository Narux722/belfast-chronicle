package e2e

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

func gLogin1(t *testing.T) *Client {
	t.Helper()
	addr, dbPath := gEnv(t)
	c, burst, err := LoginCommander(addr, dbPath, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range burst {
		if r, ok := Result(m); ok && r != 0 {
			t.Logf("burst %s result %d", Name(m), r)
		}
	}
	gCallAs(t, c, &protobuf.CS_60037{Type: proto.Uint32(0)}, "SC_60000", 300*time.Millisecond, 200)
	return c
}

// TestGuildChat: send a message, get it back (SC_60008), list it.
func TestGuildChat(t *testing.T) {
	c := gLogin1(t)
	defer c.Close()
	if err := c.Send(&protobuf.CS_60007{Chat: proto.String("QA hola gremio")}); err != nil {
		t.Fatal(err)
	}
	got := c.Drain(1500 * time.Millisecond)
	for _, m := range got {
		t.Logf("after send: %s", gText(m, 600))
	}
	if _, ok := Find[*protobuf.SC_60008](got); !ok {
		t.Errorf("FALLA: no SC_60008 echo")
	}
	// empty and oversized
	c.Send(&protobuf.CS_60007{Chat: proto.String("")})
	long := ""
	for range 300 {
		long += "x"
	}
	c.Send(&protobuf.CS_60007{Chat: proto.String(long)})
	for _, m := range c.Drain(1500 * time.Millisecond) {
		t.Logf("after empty/long: %s", gText(m, 200))
	}
	reply, _ := gCall(t, c, &protobuf.CS_60100{Count: proto.Uint32(100)}, 200*time.Millisecond, 0)
	if l, ok := reply.(*protobuf.SC_60101); ok {
		t.Logf("chat list %d messages, last: %s", len(l.GetChatList()), gText(l.GetChatList()[len(l.GetChatList())-1], 0))
	}
}

// TestGuildLogistics: user info, mission pick, personal task, donations,
// claim, progress, funds, supplies, logs, ranks.
func TestGuildLogistics(t *testing.T) {
	c := gLogin1(t)
	defer c.Close()
	reply, _ := gCall(t, c, &protobuf.CS_60102{Type: proto.Uint32(0)}, 200*time.Millisecond, 0)
	user := reply.(*protobuf.SC_60103).GetUserInfo()
	// weekly mission 7: contribute materials 3 times (task 70021)
	gCall(t, c, &protobuf.CS_62013{Id: proto.Uint32(7)}, 300*time.Millisecond, 0)
	gCall(t, c, &protobuf.CS_62013{Id: proto.Uint32(8)}, 300*time.Millisecond, 0) // second pick: refused
	gCall(t, c, &protobuf.CS_20007{Id: proto.Uint32(70021)}, 300*time.Millisecond, 0)
	gCall(t, c, &protobuf.CS_20007{Id: proto.Uint32(70021)}, 300*time.Millisecond, 0) // again: same task
	for _, id := range user.GetDonateTasks() {
		gCall(t, c, &protobuf.CS_62002{Id: proto.Uint32(id)}, 400*time.Millisecond, 0)
	}
	gCall(t, c, &protobuf.CS_62002{Id: proto.Uint32(user.GetDonateTasks()[0])}, 300*time.Millisecond, 0) // 4th: refused
	gCall(t, c, &protobuf.CS_62002{Id: proto.Uint32(99)}, 300*time.Millisecond, 0)                       // unknown
	gCall(t, c, &protobuf.CS_20005{Id: proto.Uint32(70021)}, 500*time.Millisecond, 0)                    // claim personal task
	gCall(t, c, &protobuf.CS_20005{Id: proto.Uint32(70021)}, 300*time.Millisecond, 0)                    // twice: refused
	gCall(t, c, &protobuf.CS_20007{Id: proto.Uint32(70021)}, 300*time.Millisecond, 0)                    // take again
	gCall(t, c, &protobuf.CS_62022{Type: proto.Uint32(0)}, 200*time.Millisecond, 0)
	gCall(t, c, &protobuf.CS_62024{Type: proto.Uint32(0)}, 200*time.Millisecond, 0)
	gCall(t, c, &protobuf.CS_60102{Type: proto.Uint32(0)}, 200*time.Millisecond, 0)
	// supplies: buy, collect (joined today: refused expected), buy again (running: refused)
	gCall(t, c, &protobuf.CS_62007{Type: proto.Uint32(0)}, 300*time.Millisecond, 0)
	gCall(t, c, &protobuf.CS_62009{Type: proto.Uint32(0)}, 300*time.Millisecond, 0)
	gCall(t, c, &protobuf.CS_62007{Type: proto.Uint32(0)}, 300*time.Millisecond, 0)
	gCall(t, c, &protobuf.CS_62011{Type: proto.Uint32(0)}, 200*time.Millisecond, 1200)
	for _, kind := range []uint32{1, 2, 3} {
		gCall(t, c, &protobuf.CS_62029{Type: proto.Uint32(kind)}, 200*time.Millisecond, 1500)
	}
	gCallAs(t, c, &protobuf.CS_60037{Type: proto.Uint32(0)}, "SC_60000", 300*time.Millisecond, 0)
}
