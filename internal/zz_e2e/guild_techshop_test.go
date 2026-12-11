package e2e

import (
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestGuildTech: research group choice, personal upgrade, cancel (62026).
func TestGuildTech(t *testing.T) {
	c := gLogin1(t)
	defer c.Close()
	gCall(t, c, &protobuf.CS_60102{Type: proto.Uint32(0)}, 200*time.Millisecond, 0)
	// personal levels: next of 2030 (public cap 30) needs the guild's research
	gCall(t, c, &protobuf.CS_62015{Id: proto.Uint32(2030)}, 300*time.Millisecond, 0)
	gCall(t, c, &protobuf.CS_62015{Id: proto.Uint32(1000)}, 300*time.Millisecond, 0) // seats: not for sale
	gCall(t, c, &protobuf.CS_62015{Id: proto.Uint32(2029)}, 300*time.Millisecond, 0) // not the current level
	// research: switch to group 2 (template 2000, level 0)
	gCall(t, c, &protobuf.CS_62020{Id: proto.Uint32(2000)}, 500*time.Millisecond, 0)
	gCall(t, c, &protobuf.CS_62020{Id: proto.Uint32(3000)}, 300*time.Millisecond, 0) // second switch the same day
	// cancel research (GuildCancelTechCommand)
	err := gSendRaw(c, 62026, map[protowire.Number]uint64{1: 2})
	t.Logf(">> CS_62026{id:2} (raw) err=%v", err)
	for _, m := range c.Drain(1500 * time.Millisecond) {
		t.Logf("   late %s", gText(m, 300))
	}
	g, _ := gCallAs(t, c, &protobuf.CS_60037{Type: proto.Uint32(0)}, "SC_60000", 300*time.Millisecond, 120)
	if info, ok := g.(*protobuf.SC_60000); ok {
		t.Logf("techs %s", gText(info.GetGuild().GetGuildEx(), 0))
	}
	gCall(t, c, &protobuf.CS_62011{Type: proto.Uint32(0)}, 200*time.Millisecond, 0)
}

// TestGuildShop: stock, purchases (single, selectable split, ships), limits,
// manual refresh.
func TestGuildShop(t *testing.T) {
	c := gLogin1(t)
	defer c.Close()
	reply, _ := gCall(t, c, &protobuf.CS_60033{Type: proto.Uint32(0)}, 200*time.Millisecond, 0)
	stock := map[uint32]uint32{}
	for _, g := range reply.(*protobuf.SC_60034).GetInfo().GetGoodList() {
		stock[g.GetId()] = g.GetIndex()
	}
	buy := func(id uint32, picks ...[2]uint32) proto.Message {
		var sel []*protobuf.GUILD_SHOP_INFO
		for _, p := range picks {
			sel = append(sel, &protobuf.GUILD_SHOP_INFO{Id: proto.Uint32(p[0]), Count: proto.Uint32(p[1])})
		}
		r, _ := gCall(t, c, &protobuf.CS_60035{Goodsid: proto.Uint32(id), Index: proto.Uint32(stock[id]), Selected: sel}, 300*time.Millisecond, 600)
		return r
	}
	buy(2, [2]uint32{20011, 1})                         // rare cat box x1
	buy(101, [2]uint32{16002, 10}, [2]uint32{16012, 5}) // T2 books split
	buy(101, [2]uint32{16022, 15})                      // up to 30
	buy(101, [2]uint32{16022, 1})                       // 31st: refused
	buy(113, [2]uint32{17004, 3}, [2]uint32{99999, 1})  // a choice not in the goods: refused
	buy(5, [2]uint32{50005, 0})                         // count 0: refused
	buy(203, [2]uint32{101161, 1})                      // limited ship
	buy(201, [2]uint32{102051, 1})                      // elite ship
	buy(301, [2]uint32{42001, 10})                      // blueprints series 1 x10
	gCall(t, c, &protobuf.CS_60033{Type: proto.Uint32(0)}, 200*time.Millisecond, 0)
	gCall(t, c, &protobuf.CS_60033{Type: proto.Uint32(2)}, 300*time.Millisecond, 400) // manual refresh
	gCall(t, c, &protobuf.CS_60033{Type: proto.Uint32(2)}, 300*time.Millisecond, 400) // second: refused
}
