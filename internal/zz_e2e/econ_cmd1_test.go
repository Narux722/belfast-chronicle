package e2e

import (
	"fmt"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEconCmd1Misc: guild shop, retire, gear scrap, event item 31916 with
// its mission, and the 60 s refill, on commander 1 (DB copy).
func TestEconCmd1Misc(t *testing.T) {
	c, burst := econCmd1(t)

	// --- guild shop ---
	reply, _ := ecCall(t, c, &protobuf.CS_60033{Type: ecU32(0)}, 0)
	shop := reply.(*protobuf.SC_60034)
	all10 := true
	for _, g := range shop.GetInfo().GetGoodList() {
		if g.GetCount() != 10 && g.GetId() != 1 {
			all10 = false
		}
	}
	next := int64(shop.GetInfo().GetNextRefreshTime()) - time.Now().Unix()
	t.Logf("guild shop: %s", ecShort(shop, 300))
	ecCheck(t, "Guild shop: list", "CS_60033 type=0", "21 items with count 10 (×10), refresh ≤10 min",
		fmt.Sprintf("result %d, %d items, all 10 (except those already bought): %v, refresh in %d s", shop.GetResult(), len(shop.GetInfo().GetGoodList()), all10, next),
		shop.GetResult() == 0 && len(shop.GetInfo().GetGoodList()) == 21 && next > 0 && next <= 600)
	// buy 2 cat boxes (id 2), selected 20011
	for _, g := range shop.GetInfo().GetGoodList() {
		if g.GetId() == 2 && g.GetCount() >= 2 {
			reply, pushes := ecCall(t, c, &protobuf.CS_60035{Goodsid: ecU32(2), Index: g.Index, Selected: []*protobuf.GUILD_SHOP_INFO{{Id: ecU32(20011), Count: ecU32(2)}}}, 300*time.Millisecond)
			got := reply.(*protobuf.SC_60036)
			ecCheck(t, "Guild shop: buy 2", fmt.Sprintf("CS_60035 goods=2 index=%d 20011×2", g.GetIndex()), "result 0, 2 Rare Cat Box",
				fmt.Sprintf("result %d %s pushes %v", got.GetResult(), ecDrops(got.GetDropList()), Names(pushes)), got.GetResult() == 0)
			reply, _ = ecCall(t, c, &protobuf.CS_60035{Goodsid: ecU32(2), Index: g.Index, Selected: []*protobuf.GUILD_SHOP_INFO{{Id: ecU32(20011), Count: ecU32(g.GetCount())}}}, 0)
			ecCheck(t, "Guild shop: go over the limit", fmt.Sprintf("CS_60035 goods=2 ×%d (%d left)", g.GetCount(), g.GetCount()-2), "refusal", ecShort(reply, 60), ecRes(reply) != 0)
			reply, _ = ecCall(t, c, &protobuf.CS_60035{Goodsid: ecU32(2), Index: ecU32(g.GetIndex() + 50), Selected: []*protobuf.GUILD_SHOP_INFO{{Id: ecU32(20011), Count: ecU32(1)}}}, 0)
			ecCheck(t, "Guild shop: wrong index", "CS_60035 goods=2 index+50", "refusal", ecShort(reply, 60), ecRes(reply) != 0)
		}
	}
	reply, _ = ecCall(t, c, &protobuf.CS_60033{Type: ecU32(1)}, 0)
	ecNote(t, "Guild shop: manual refresh", "CS_60033 type=1", "result 0 (costs guild coins)", ecShort(reply, 100), map[bool]string{true: "OK", false: "FAIL"}[ecRes(reply) == 0])

	// --- event item 31916 and mission 29211 ---
	reply, pushes := ecCall(t, c, &protobuf.CS_16001{Id: ecU32(31916), Number: ecU32(1)}, 300*time.Millisecond)
	prog := ""
	for _, m := range ecAll[*protobuf.SC_20202](pushes) {
		for _, a := range m.GetInfo() {
			for _, task := range a.GetTasks() {
				if task.GetId() == 29211 {
					prog = fmt.Sprintf("act %d 29211 → %d", a.GetActId(), task.GetProgress())
				}
			}
		}
	}
	if ActivityOpen(burst, 51405) {
		ecCheck(t, "Event item 31916 + mission 29211 (cmd 1)", "CS_16001 id=31916", "result 0 and SC_20202 with 29211 +1",
			fmt.Sprintf("%s; %s; pushes %v", ecShort(reply, 100), prog, Names(pushes)), ecRes(reply) == 0 && prog != "")
	} else {
		ecCheck(t, "Event item 31916 (mission 29211's activity 51405 closed in this calendar)", "CS_16001 id=31916", "result 0, no SC_20202",
			fmt.Sprintf("%s; %s; pushes %v", ecShort(reply, 100), prog, Names(pushes)), ecRes(reply) == 0 && prog == "")
	}

	// --- retire 5 unlocked duplicates ---
	var unlocked []uint32
	inFleet := map[uint32]bool{}
	for _, m := range ecAll[*protobuf.SC_12101](burst) {
		for _, g := range m.GetGroupList() {
			for _, id := range g.GetShipList() {
				inFleet[id] = true
			}
		}
	}
	for _, m := range ecAll[*protobuf.SC_12001](burst) {
		for _, s := range m.GetShiplist() {
			if s.GetIsLocked() == 0 && !inFleet[s.GetId()] && s.GetLevel() == 1 && len(unlocked) < 5 {
				unlocked = append(unlocked, s.GetId())
			}
		}
	}
	if len(unlocked) > 0 {
		reply, pushes = ecCall(t, c, &protobuf.CS_12004{ShipIdList: unlocked}, 300*time.Millisecond)
		ecCheck(t, "Retire ships (cmd 1)", fmt.Sprintf("CS_12004 %d level 1 unlocked ships", len(unlocked)), "result 0",
			fmt.Sprintf("%s pushes %v", ecShort(reply, 120), Names(pushes)), ecRes(reply) == 0)
		reply, _ = ecCall(t, c, &protobuf.CS_12004{ShipIdList: unlocked[:1]}, 0)
		ecCheck(t, "Retire an already retired ship", "CS_12004 the same id", "refusal", ecShort(reply, 60), ecRes(reply) != 0)
	}
	// a ship in a fleet
	for id := range inFleet {
		reply, _ = ecCall(t, c, &protobuf.CS_12004{ShipIdList: []uint32{id}}, 0)
		ecCheck(t, "Retire a ship in a fleet", fmt.Sprintf("CS_12004 [%d] (in a fleet)", id), "refusal", ecShort(reply, 60), ecRes(reply) != 0)
		break
	}

	// --- scrap gear: the first depot piece with count ≥ 2 ---
	for _, m := range ecAll[*protobuf.SC_14001](burst) {
		for _, e := range m.GetEquipList() {
			if e.GetCount() >= 2 {
				reply, pushes = ecCall(t, c, &protobuf.CS_14008{EquipList: []*protobuf.EQUIPINFO{{Id: e.Id, Count: ecU32(1)}}}, 300*time.Millisecond)
				ecCheck(t, "Scrap gear", fmt.Sprintf("CS_14008 equip %d ×1", e.GetId()), "result 0",
					fmt.Sprintf("%s pushes %v", ecShort(reply, 60), Names(pushes)), ecRes(reply) == 0)
				reply, _ = ecCall(t, c, &protobuf.CS_14008{EquipList: []*protobuf.EQUIPINFO{{Id: e.Id, Count: ecU32(e.GetCount() + 100)}}}, 0)
				ecCheck(t, "Scrap more than there is", fmt.Sprintf("CS_14008 equip %d ×%d", e.GetId(), e.GetCount()+100), "refusal", ecShort(reply, 60), ecRes(reply) != 0)
				goto scrapped
			}
		}
	}
scrapped:

	// --- 60 s refill: spend gold and oil, wait ---
	reply, _ = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(21001), Number: ecU32(1)}, 0)
	t.Logf("spend gold (21001): %s", ecShort(reply, 80))
	start := time.Now()
	var refill []string
	for time.Since(start) < 70*time.Second {
		for _, msg := range c.Drain(5 * time.Second) {
			if m, ok := msg.(*protobuf.SC_11004); ok {
				refill = append(refill, fmt.Sprintf("%.0fs %s", time.Since(start).Seconds(), ecShort(m, 200)))
			}
		}
		if len(refill) > 0 {
			break
		}
	}
	ecCheck(t, "Infinite resources: refill every 60 s", "spend 1500 gold and wait", "push SC_11004 with infinite_resources.json's gold in ≤60 s",
		fmt.Sprintf("%v", refill), len(refill) > 0)
}

// TestEconGuildManual: a new account creates a guild and claims the manual's
// 23069 ("join a guild").
func TestEconGuildManual(t *testing.T) {
	c, _ := ecRich(t, "guild")
	reply, pushes := ecCall(t, c, &protobuf.CS_60001{Faction: ecU32(1), Policy: ecU32(1), Name: ecU32s(fmt.Sprintf("QAEcon%d", time.Now().Unix()%10000)), Manifesto: ecU32s("qa")}, 500*time.Millisecond)
	ecCheck(t, "Guild: create (for 23069)", "CS_60001", "result 0", fmt.Sprintf("%s pushes %v", ecShort(reply, 80), Names(pushes)), ecRes(reply) == 0)
	reply, pushes = ecCall(t, c, &protobuf.CS_22302{Id: ecU32(202101), Index: ecU32(1)}, 300*time.Millisecond)
	t.Logf("manual tasks: %s pushes %v", ecShort(reply, 60), Names(pushes))
	reply, pushes = ecCall(t, c, &protobuf.CS_20005{Id: ecU32(23069)}, 300*time.Millisecond)
	ecCheck(t, "Manual 23069 in a guild", "CS_20005 id=23069", "result 0 with a reward", fmt.Sprintf("%s pushes %v", ecShort(reply, 150), Names(pushes)), ecRes(reply) == 0)
	reply, _ = ecCall(t, c, &protobuf.CS_20005{Id: ecU32(23069)}, 0)
	ecCheck(t, "Manual 23069 twice", "CS_20005 id=23069 again", "refusal", ecShort(reply, 60), ecRes(reply) != 0)
	// guild shop on a fresh guild
	reply, _ = ecCall(t, c, &protobuf.CS_60033{Type: ecU32(0)}, 0)
	shop := reply.(*protobuf.SC_60034)
	ecCheck(t, "Guild shop (new guild)", "CS_60033", "21 items ×10", fmt.Sprintf("result %d, %d items", shop.GetResult(), len(shop.GetInfo().GetGoodList())), len(shop.GetInfo().GetGoodList()) == 21)
	c.Close()
	c2, burst, err := LoginCommander(econAddr(t), econDB(t), c.CommanderID)
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	r := ecResources(burst)
	ecCheck(t, "Guild coins ≥50000 on login (new account)", "login", "≥ 50000", fmt.Sprint(r[8]), r[8] >= 50000)
}
