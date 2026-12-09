package e2e

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// gNewAccount logs in a new account (E2E_UID or a fresh uid) as nick.
func gNewAccount(t *testing.T, nick string) *Client {
	t.Helper()
	addr, _ := gEnv(t)
	uid := os.Getenv("E2E_UID")
	if uid == "" {
		uid = fmt.Sprintf("qa-guild-%d", time.Now().UnixNano())
	}
	c, burst, err := NewAccount(addr, uid, nick, 101171)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("uid %s commander %d, burst %d", uid, c.CommanderID, len(burst))
	for _, m := range burst {
		if Name(m) == "SC_11003" {
			t.Logf("SC_11003 %s", gText(m, 500))
		}
		if r, ok := Result(m); ok && r != 0 {
			t.Logf("burst %s result %d", Name(m), r)
		}
	}
	return c
}

// TestGuildNewApply: a new account outside any guild: guild page, list,
// search, apply to commander 1's guild (E2E_ACCEPT=1 has commander 1 accept
// it), then as a member: info, chat, quit, cooldown.
func TestGuildNewApply(t *testing.T) {
	c := gNewAccount(t, "QA-Guild")
	defer c.Close()
	gCallAs(t, c, &protobuf.CS_60037{Type: proto.Uint32(0)}, "SC_60000", 300*time.Millisecond, 0)
	gCall(t, c, &protobuf.CS_60102{Type: proto.Uint32(0)}, 200*time.Millisecond, 0) // public guild user data
	gCall(t, c, &protobuf.CS_62100{Type: proto.Uint32(0)}, 200*time.Millisecond, 0)
	gCall(t, c, &protobuf.CS_60033{Type: proto.Uint32(0)}, 200*time.Millisecond, 0)
	gCall(t, c, &protobuf.CS_60100{Count: proto.Uint32(100)}, 200*time.Millisecond, 0)
	gCall(t, c, &protobuf.CS_61005{Type: proto.Uint32(0)}, 200*time.Millisecond, 0)
	gCall(t, c, &protobuf.CS_60024{Type: proto.Uint32(0)}, 200*time.Millisecond, 800)
	gCall(t, c, &protobuf.CS_60028{Type: proto.Uint32(0), Keyword: proto.String("100001")}, 200*time.Millisecond, 800)
	gCall(t, c, &protobuf.CS_60028{Type: proto.Uint32(1), Keyword: proto.String("Guild")}, 200*time.Millisecond, 800)
	gCall(t, c, &protobuf.CS_60028{Type: proto.Uint32(1), Keyword: proto.String("zzznothing")}, 200*time.Millisecond, 0)
	gCall(t, c, &protobuf.CS_60005{Id: proto.Uint32(100001), Content: proto.String("QA wants to join")}, 300*time.Millisecond, 0)
	gCall(t, c, &protobuf.CS_60005{Id: proto.Uint32(999999), Content: proto.String("x")}, 300*time.Millisecond, 0) // no such guild
	if os.Getenv("E2E_ACCEPT") == "" {
		return
	}
	addr, dbPath := gEnv(t)
	admin, _, err := LoginCommander(addr, dbPath, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	gCallAs(t, admin, &protobuf.CS_60037{Type: proto.Uint32(0)}, "SC_60000", 300*time.Millisecond, 100)
	gCall(t, admin, &protobuf.CS_60003{Id: proto.Uint32(100001)}, 200*time.Millisecond, 600)
	gCall(t, admin, &protobuf.CS_60020{PlayerId: proto.Uint32(c.CommanderID)}, 500*time.Millisecond, 600)
	for _, m := range c.Drain(1500 * time.Millisecond) {
		t.Logf("new member got: %s", gText(m, 400))
	}
	reply, _ := gCallAs(t, c, &protobuf.CS_60037{Type: proto.Uint32(0)}, "SC_60000", 300*time.Millisecond, 200)
	if info, ok := reply.(*protobuf.SC_60000); ok {
		t.Logf("as member: member_count %d members %d", info.GetGuild().GetBase().GetMemberCount(), len(info.GetGuild().GetMember()))
		for _, m := range info.GetGuild().GetMember() {
			t.Logf("  member %d %s duty %d", m.GetId(), m.GetName(), m.GetDuty())
		}
	}
	gCall(t, c, &protobuf.CS_60100{Count: proto.Uint32(100)}, 200*time.Millisecond, 400)
	gCall(t, c, &protobuf.CS_60102{Type: proto.Uint32(0)}, 200*time.Millisecond, 0)
	c.Send(&protobuf.CS_60007{Chat: proto.String("hello, this is QA-Guild")})
	for _, m := range c.Drain(time.Second) {
		t.Logf("member chat echo: %s", gText(m, 300))
	}
	for _, m := range admin.Drain(time.Second) {
		t.Logf("commander 1 got: %s", gText(m, 300))
	}
	// a recruit can't claim supplies, can't change duties
	gCall(t, c, &protobuf.CS_62009{Type: proto.Uint32(0)}, 200*time.Millisecond, 0)
	gCall(t, c, &protobuf.CS_60012{PlayerId: proto.Uint32(1100000001), DutyId: proto.Uint32(4)}, 200*time.Millisecond, 0)
	gCall(t, c, &protobuf.CS_60014{PlayerId: proto.Uint32(1100000003)}, 200*time.Millisecond, 0)
	gCall(t, c, &protobuf.CS_50001{Type: proto.Uint32(0), Keyword: proto.String("1100000002")}, 200*time.Millisecond, 300)
	gCall(t, c, &protobuf.CS_62002{Id: proto.Uint32(1)}, 300*time.Millisecond, 300) // donation as a member
	// commander 1 promotes the recruit? (refused: recruits are promoted by liveness)
	gCall(t, admin, &protobuf.CS_60012{PlayerId: proto.Uint32(c.CommanderID), DutyId: proto.Uint32(4)}, 200*time.Millisecond, 0)
	// quit, then the cooldown
	gCall(t, c, &protobuf.CS_60018{Id: proto.Uint32(100001)}, 500*time.Millisecond, 300)
	for _, m := range admin.Drain(time.Second) {
		t.Logf("commander 1 got: %s", gText(m, 300))
	}
	gCallAs(t, c, &protobuf.CS_60037{Type: proto.Uint32(0)}, "SC_60000", 300*time.Millisecond, 200)
	gCall(t, c, &protobuf.CS_60005{Id: proto.Uint32(100001), Content: proto.String("again")}, 300*time.Millisecond, 0)
}

// TestGuildNewCreate: a new account creates its own guild (gems granted
// first through the test server's panel when E2E_ADMIN is set), the bots
// stay with commander 1, then modify, dissolve.
func TestGuildNewCreate(t *testing.T) {
	uid := fmt.Sprintf("qa-guild2-%d", time.Now().UnixNano())
	t.Setenv("E2E_UID", uid)
	c := gNewAccount(t, "QA-Guild2")
	if admin := os.Getenv("E2E_ADMIN"); admin != "" {
		t.Logf("grant gems: %s", gGrantGems(t, admin, c.CommanderID, 5000))
		c.Close()
		c = gNewAccount(t, "QA-Guild2")
	}
	defer c.Close()
	name := "QAGuild" + strconv.Itoa(int(time.Now().Unix()%100000))
	gCall(t, c, &protobuf.CS_60001{Faction: proto.Uint32(1), Policy: proto.Uint32(1), Name: proto.String(name), Manifesto: proto.String("qa")}, 500*time.Millisecond, 300)
	gCall(t, c, &protobuf.CS_60001{Faction: proto.Uint32(1), Policy: proto.Uint32(1), Name: proto.String("Guild"), Manifesto: proto.String("dup")}, 300*time.Millisecond, 0)
	reply, _ := gCallAs(t, c, &protobuf.CS_60037{Type: proto.Uint32(0)}, "SC_60000", 300*time.Millisecond, 1500)
	var guildID uint32
	if info, ok := reply.(*protobuf.SC_60000); ok {
		guildID = info.GetGuild().GetBase().GetId()
		t.Logf("own guild %d member_count %d members %d", guildID, info.GetGuild().GetBase().GetMemberCount(), len(info.GetGuild().GetMember()))
	}
	gCall(t, c, &protobuf.CS_60100{Count: proto.Uint32(100)}, 200*time.Millisecond, 300)
	gCall(t, c, &protobuf.CS_60102{Type: proto.Uint32(0)}, 200*time.Millisecond, 0)
	gCall(t, c, &protobuf.CS_61001{ChapterId: proto.Uint32(1)}, 200*time.Millisecond, 0) // funds 0: refused
	gCall(t, c, &protobuf.CS_60026{Type: proto.Uint32(5), Str: proto.String("QA announcement")}, 300*time.Millisecond, 300)
	gCall(t, c, &protobuf.CS_60026{Type: proto.Uint32(3), Int: proto.Uint32(2)}, 300*time.Millisecond, 300)
	gCall(t, c, &protobuf.CS_60026{Type: proto.Uint32(2), Int: proto.Uint32(2)}, 300*time.Millisecond, 300)
	gCall(t, c, &protobuf.CS_60026{Type: proto.Uint32(2), Int: proto.Uint32(1)}, 300*time.Millisecond, 0) // faction cooldown
	// apply from this account's guild to another: refused (already in one)
	gCall(t, c, &protobuf.CS_60005{Id: proto.Uint32(100001), Content: proto.String("x")}, 300*time.Millisecond, 0)
	gCall(t, c, &protobuf.CS_60018{Id: proto.Uint32(guildID)}, 300*time.Millisecond, 0) // the commander can't quit
	gCall(t, c, &protobuf.CS_60010{Id: proto.Uint32(guildID)}, 500*time.Millisecond, 300)
	gCallAs(t, c, &protobuf.CS_60037{Type: proto.Uint32(0)}, "SC_60000", 300*time.Millisecond, 200)
}

// gGrantGems grants free gems through the test server's panel (it kicks the
// commander).
func gGrantGems(t *testing.T, admin string, commanderID, n uint32) string {
	body := fmt.Sprintf(`{"drops":[{"type":1,"id":14,"count":%d}]}`, n)
	resp, err := http.Post(fmt.Sprintf("http://%s/api/commanders/%d/grant", admin, commanderID), "application/json", bytes.NewBufferString(body))
	if err != nil {
		return err.Error()
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.Status + " " + string(raw)
}
