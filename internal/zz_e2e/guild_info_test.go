package e2e

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestGuildInfo: commander 1 logs in, loads its guild, members, chat, user
// info, logistics, tech, shop, operation, ranks.
func TestGuildInfo(t *testing.T) {
	addr, dbPath := gEnv(t)
	c, burst, err := LoginCommander(addr, dbPath, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	t.Logf("login burst %d: %v", len(burst), Names(burst))
	for _, m := range burst {
		if r, ok := Result(m); ok && r != 0 {
			t.Logf("burst %s result %d", Name(m), r)
		}
		switch Name(m) {
		case "SC_11003":
			t.Logf("SC_11003 %s", gText(m, 600))
		}
	}
	reply, _ := gCallAs(t, c, &protobuf.CS_60037{Type: proto.Uint32(0)}, "SC_60000", 500*time.Millisecond, 400)
	info, ok := reply.(*protobuf.SC_60000)
	if !ok {
		t.Fatal("no SC_60000")
	}
	g := info.GetGuild()
	t.Logf("base %s", gText(g.GetBase(), 0))
	t.Logf("members %d (member_count %d)", len(g.GetMember()), g.GetBase().GetMemberCount())
	for _, m := range g.GetMember() {
		t.Logf("  member %s", gText(m, 0))
	}
	t.Logf("logs %d", len(g.GetLog()))
	for i, l := range g.GetLog() {
		if i < 12 {
			t.Logf("  log %s", gText(l, 0))
		}
	}
	t.Logf("guild_ex %s", gText(g.GetGuildEx(), 3000))

	for _, req := range []proto.Message{
		&protobuf.CS_60100{Count: proto.Uint32(100)},
		&protobuf.CS_60102{Type: proto.Uint32(0)},
		&protobuf.CS_61005{Type: proto.Uint32(0)},
		&protobuf.CS_61009{Type: proto.Uint32(0)},
		&protobuf.CS_62011{Type: proto.Uint32(0)},
		&protobuf.CS_62022{Type: proto.Uint32(0)},
		&protobuf.CS_62024{Type: proto.Uint32(0)},
		&protobuf.CS_62029{Type: proto.Uint32(0)},
		&protobuf.CS_62100{Type: proto.Uint32(0)},
		&protobuf.CS_60033{Type: proto.Uint32(0)},
		&protobuf.CS_60003{Id: proto.Uint32(g.GetBase().GetId())},
	} {
		gCall(t, c, req, 200*time.Millisecond, 1500)
	}
}
