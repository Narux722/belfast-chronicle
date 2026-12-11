package e2e

import (
	"os"
	"strconv"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestGuildBotsOnline: commander 1 online with its guild loaded collects
// the ticks' pushes for E2E_WAIT seconds (default 130), then checks them
// against a fresh SC_60000.
func TestGuildBotsOnline(t *testing.T) {
	c := gLogin1(t)
	defer c.Close()
	wait := 130
	if v := os.Getenv("E2E_WAIT"); v != "" {
		wait, _ = strconv.Atoi(v)
	}
	deadline := time.Now().Add(time.Duration(wait) * time.Second)
	counts := map[string]int{}
	lastLiveness := map[uint32]uint32{}
	for time.Now().Before(deadline) {
		for _, m := range c.Drain(5 * time.Second) {
			counts[Name(m)]++
			switch p := m.(type) {
			case *protobuf.SC_60031:
				for _, mem := range p.GetMemberList() {
					lastLiveness[mem.GetId()] = mem.GetLiveness()
				}
				t.Logf("%s push %s", time.Now().Format("15:04:05"), gText(m, 700))
			default:
				t.Logf("%s push %s", time.Now().Format("15:04:05"), gText(m, 300))
			}
		}
	}
	t.Logf("pushes: %v", counts)
	reply, _ := gCallAs(t, c, &protobuf.CS_60037{Type: proto.Uint32(0)}, "SC_60000", 300*time.Millisecond, 100)
	if info, ok := reply.(*protobuf.SC_60000); ok {
		for _, mem := range info.GetGuild().GetMember() {
			if l, ok := lastLiveness[mem.GetId()]; ok && l != mem.GetLiveness() {
				t.Errorf("FAIL: member %d liveness pushed %d, SC_60000 %d", mem.GetId(), l, mem.GetLiveness())
			}
			t.Logf("member %d %s duty %d liveness %d online %d seen %d", mem.GetId(), mem.GetName(), mem.GetDuty(), mem.GetLiveness(), mem.GetOnline(), mem.GetPreOnlineTime())
		}
		t.Logf("base %s", gText(info.GetGuild().GetBase(), 0))
	}
	gCall(t, c, &protobuf.CS_62029{Type: proto.Uint32(1)}, 200*time.Millisecond, 1500)
	gCall(t, c, &protobuf.CS_62022{Type: proto.Uint32(0)}, 200*time.Millisecond, 0)
	gCall(t, c, &protobuf.CS_62024{Type: proto.Uint32(0)}, 200*time.Millisecond, 0)
}

// TestGuildBotsDuty: profile card, duty changes and kick on bots.
func TestGuildBotsDuty(t *testing.T) {
	c := gLogin1(t)
	defer c.Close()
	gCall(t, c, &protobuf.CS_50001{Type: proto.Uint32(0), Keyword: proto.String("1100000004")}, 200*time.Millisecond, 0)
	gCall(t, c, &protobuf.CS_50001{Type: proto.Uint32(0), Keyword: proto.String("1100000099")}, 200*time.Millisecond, 0) // no such bot
	gCall(t, c, &protobuf.CS_50001{Type: proto.Uint32(1), Keyword: proto.String("KagaMain")}, 200*time.Millisecond, 0)   // by name
	gCall(t, c, &protobuf.CS_50018{UserIdList: []uint32{1100000004, 1}}, 200*time.Millisecond, 600)                      // batch get players with a bot id
	steps := []struct{ id, duty uint32 }{
		{1100000004, 3}, // ordinary -> picked
		{1100000004, 2}, // picked -> deputy (2nd deputy)
		{1100000005, 2}, // 3rd
		{1100000006, 2}, // 4th
		{1100000007, 2}, // 5th: refused (assistant_commander 4)
		{1100000004, 1}, // commander to a bot: refused
		{1100000004, 4}, // back to ordinary
		{1100000005, 4},
		{1100000006, 4},
		{1100000004, 9}, // unknown duty: refused
		{1, 4},          // self: refused
	}
	for _, s := range steps {
		gCall(t, c, &protobuf.CS_60012{PlayerId: proto.Uint32(s.id), DutyId: proto.Uint32(s.duty)}, 300*time.Millisecond, 500)
	}
	gCall(t, c, &protobuf.CS_60014{PlayerId: proto.Uint32(1100000008)}, 400*time.Millisecond, 500)
	gCall(t, c, &protobuf.CS_60014{PlayerId: proto.Uint32(1100000008)}, 300*time.Millisecond, 0) // twice: refused
	gCall(t, c, &protobuf.CS_60012{PlayerId: proto.Uint32(1100000008), DutyId: proto.Uint32(3)}, 300*time.Millisecond, 0)
	reply, _ := gCallAs(t, c, &protobuf.CS_60037{Type: proto.Uint32(0)}, "SC_60000", 300*time.Millisecond, 100)
	if info, ok := reply.(*protobuf.SC_60000); ok {
		t.Logf("after: member_count %d members %d", info.GetGuild().GetBase().GetMemberCount(), len(info.GetGuild().GetMember()))
		for _, l := range info.GetGuild().GetLog() {
			t.Logf("  log %s", gText(l, 0))
		}
	}
	gCall(t, c, &protobuf.CS_60100{Count: proto.Uint32(100)}, 200*time.Millisecond, 300)
}
