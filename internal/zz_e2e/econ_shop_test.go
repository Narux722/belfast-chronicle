package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// ecAdmin posts JSON to the TEST server's panel (ECON_ADMIN, never 8081).
func ecAdmin(t *testing.T, path string, body any) string {
	t.Helper()
	base := os.Getenv("ECON_ADMIN")
	if base == "" {
		t.Skip("ECON_ADMIN not set")
	}
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", "http://"+base+path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		t.Fatalf("%s: %d %s", path, resp.StatusCode, out)
	}
	return string(out)
}

// ecRich creates a new account and grants it gems, merit, medals, dorm coins
// (through the test panel), then logs in again.
func ecRich(t *testing.T, tag string) (*Client, []proto.Message) {
	c, _ := econNew(t, tag)
	id := c.CommanderID
	c.Close()
	out := ecAdmin(t, fmt.Sprintf("/api/commanders/%d/grant", id), map[string]any{"drops": []map[string]uint32{
		{"type": 1, "id": 14, "count": 100000},   // free gems
		{"type": 1, "id": 4, "count": 10000},     // paid gems
		{"type": 1, "id": 3, "count": 50000},     // merit
		{"type": 1, "id": 6, "count": 50000},     // dorm coins
		{"type": 2, "id": 15001, "count": 50000}, // honor medals
		{"type": 2, "id": 20001, "count": 500},   // cubes
		{"type": 2, "id": 59900, "count": 5000},  // Core Data
		{"type": 1, "id": 9, "count": 5000},      // Prototype shop coins
	}})
	t.Logf("grant: %s", out)
	c2, burst, err := LoginCommander(econAddr(t), econDB(t), id)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c2.Close() })
	return c2, burst
}

// ecStreetGoods is the general shop's own goods and those an event puts in it
// (activities of type 27), by the game's tables: how many events are open
// depends on the rotation.
func ecStreetGoods(t *testing.T) (regular, event map[uint32]bool) {
	t.Helper()
	var goods map[string]struct {
		ID    uint32 `json:"id"`
		Genre string `json:"genre"`
	}
	if err := ReadData("sharecfgdata/shop_template.json", &goods); err != nil {
		t.Fatal(err)
	}
	regular, event = map[uint32]bool{}, map[uint32]bool{}
	for _, row := range goods {
		if row.Genre == "shopping_street" {
			regular[row.ID] = true
		}
	}
	type activity struct {
		Type uint32          `json:"type"`
		Data json.RawMessage `json:"config_data"`
	}
	var table, overlay map[string]activity
	var deleted struct {
		Tables struct {
			Activities map[string]activity `json:"activity_template"`
		} `json:"tables"`
	}
	for file, into := range map[string]any{"ShareCfg/activity_template.json": &table, "server/overlay/activity_template.json": &overlay, "server/deleted_events.json": &deleted} {
		if err := ReadData(file, into); err != nil {
			t.Fatal(err)
		}
	}
	for _, activities := range []map[string]activity{table, overlay, deleted.Tables.Activities} {
		for _, row := range activities {
			var rows [][]uint32
			if row.Type != 27 || json.Unmarshal(row.Data, &rows) != nil {
				continue
			}
			for _, entry := range rows {
				if len(entry) > 0 && !regular[entry[0]] {
					event[entry[0]] = true
				}
			}
		}
	}
	return regular, event
}

func TestEconShopsNew(t *testing.T) {
	c, burst := ecRich(t, "shop")
	r0 := ecResources(burst)
	t.Logf("resources: gold %d oil %d gems %d/%d merit %d dorm %d", r0[1], r0[2], r0[4], r0[14], r0[3], r0[6])

	// --- general shop ---
	reply, _ := ecCall(t, c, &protobuf.CS_22101{Type: ecU32(0)}, 0)
	street := reply.(*protobuf.SC_22102).GetStreet()
	left := map[uint32]uint32{}
	regular, event := ecStreetGoods(t)
	regularN, strangers := 0, []uint32{}
	all20 := true
	for _, g := range street.GetGoodsList() {
		left[g.GetGoodsId()] = g.GetBuyCount()
		switch {
		case regular[g.GetGoodsId()]:
			regularN++
		case !event[g.GetGoodsId()]:
			strangers = append(strangers, g.GetGoodsId())
		}
		if g.GetBuyCount() != 20 {
			all20 = false
		}
	}
	next := int64(street.GetNextFlashTime()) - time.Now().Unix()
	_, has31916 := left[31916]
	ecCheck(t, "General shop: list", "CS_22101", "its 131 items and the open events' only, 20 each, includes 31916, refresh ≤10 min",
		fmt.Sprintf("%d of its items, %d of events, others %v, all 20: %v, 31916: %v, next refresh in %d s, flash_count %d", regularN, len(left)-regularN-len(strangers), strangers, all20, has31916, next, street.GetFlashCount()),
		regularN == 131 && len(strangers) == 0 && all20 && has31916 && next > 0 && next <= 600)

	reply, pushes := ecCall(t, c, &protobuf.CS_16001{Id: ecU32(31916), Number: ecU32(1)}, 300*time.Millisecond)
	ecCheck(t, "General shop: event item 31916", "CS_16001 id=31916 number=1", "result 0, box 30390",
		fmt.Sprintf("%s, pushes %v", ecShort(reply, 150), Names(pushes)), ecRes(reply) == 0)

	ok20 := 0
	for i := 0; i < 20; i++ {
		reply, _ = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(21001), Number: ecU32(1)}, 0)
		if ecRes(reply) == 0 {
			ok20++
		}
	}
	reply, _ = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(21001), Number: ecU32(1)}, 0)
	ecCheck(t, "General shop: limit 20", "21 × CS_16001 id=21001 (Quick Finisher)", "20 at 0, the 21st refused",
		fmt.Sprintf("%d at 0, the 21st result %d", ok20, ecRes(reply)), ok20 == 20 && ecRes(reply) != 0)

	reply, _ = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(31999), Number: ecU32(20)}, 0)
	r1 := ecRes(reply)
	reply, _ = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(31999), Number: ecU32(1)}, 0)
	// a purchase counts once whatever its number, as the client counts it
	// (ShoppingCommand): 20 at once leave 19 more purchases
	ecCheck(t, "General shop: number=20 at once", "CS_16001 id=31999 number=20 and then number=1", "both 0 (a request counts as one purchase)",
		fmt.Sprintf("1st result %d, 2nd result %d", r1, ecRes(reply)), r1 == 0 && ecRes(reply) == 0)

	reply, _ = ecCall(t, c, &protobuf.CS_22101{Type: ecU32(0)}, 0)
	for _, g := range reply.(*protobuf.SC_22102).GetStreet().GetGoodsList() {
		left[g.GetGoodsId()] = g.GetBuyCount()
	}
	ecCheck(t, "General shop: what is left", "CS_22101", "21001 → 0, 31916 → 19",
		fmt.Sprintf("21001 → %d, 31916 → %d, 31999 → %d", left[21001], left[31916], left[31999]), left[21001] == 0 && left[31916] == 19)

	// manual refresh (id 10, 50 free gems)
	reply, pushes = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(10), Number: ecU32(1)}, 500*time.Millisecond)
	st, okPush := Find[*protobuf.SC_22102](pushes)
	var after uint32
	var flash uint32
	if okPush {
		flash = st.GetStreet().GetFlashCount()
		for _, g := range st.GetStreet().GetGoodsList() {
			if g.GetGoodsId() == 21001 {
				after = g.GetBuyCount()
			}
		}
	}
	ecCheck(t, "General shop: manual refresh", "CS_16001 id=10 (50 gems)", "result 0 + push SC_22102 with 21001 at 20, flash_count 1",
		fmt.Sprintf("result %d, push SC_22102 %v, 21001 → %d, flash_count %d", ecRes(reply), okPush, after, flash),
		ecRes(reply) == 0 && okPush && after == 20 && flash == 1)
	// refresh row by count: 4 more on id 10 (limit count 0..3) must fail on the 4th
	res10 := []int{}
	for i := 0; i < 4; i++ {
		reply, _ = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(10), Number: ecU32(1)}, 300*time.Millisecond)
		res10 = append(res10, ecRes(reply))
	}
	reply, _ = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(11), Number: ecU32(1)}, 300*time.Millisecond)
	ecCheck(t, "General shop: refresh price", "4 × CS_16001 id=10 and 1 × id=11", "id 10 is valid for flash 0..3; the 4th of id 10 is refused and id 11 (100 gems) goes through",
		fmt.Sprintf("id 10: %v, id 11: %d", res10, ecRes(reply)), len(res10) == 4 && res10[0] == 0 && res10[1] == 0 && res10[2] == 0 && res10[3] != 0 && ecRes(reply) == 0)

	// --- gem shop ---
	reply, _ = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(61003), Number: ecU32(1)}, 0)
	ecCheck(t, "Gem shop: 11 cubes", "CS_16001 id=61003", "result 0, 11 cubes", ecShort(reply, 150), ecRes(reply) == 0)
	reply, _ = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(61001), Number: ecU32(1)}, 0)
	ecCheck(t, "Gem shop: expand the dock", "CS_16001 id=61001", "result 0", ecShort(reply, 150), ecRes(reply) == 0)
	reply, _ = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(61005), Number: ecU32(1)}, 0)
	ecNote(t, "Gem shop: 3000 gold with gold at 500k", "CS_16001 id=61005", "result 0 (the client may warn about the cap)", ecShort(reply, 150), "INFO")
	// gift package of the event (60892, once for good)
	reply, _ = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(60892), Number: ecU32(1)}, 0)
	r1 = ecRes(reply)
	reply, _ = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(60892), Number: ecU32(1)}, 0)
	if r1 == 0 {
		ecCheck(t, "Event gem pack 60892 (limit 1)", "2 × CS_16001 id=60892", "1st 0, 2nd refused",
			fmt.Sprintf("1st %d, 2nd %d", r1, ecRes(reply)), ecRes(reply) != 0)
	} else {
		ecNote(t, "Event gem pack 60892 (limit 1)", "2 × CS_16001 id=60892", "on sale only in its event's calendar",
			fmt.Sprintf("1st %d, 2nd %d: not on sale now", r1, ecRes(reply)), "INFO")
	}
	reply, pushes = ecCall(t, c, &protobuf.CS_16104{Type: ecU32(0)}, 0)
	t.Logf("CS_16104: %s", ecShort(reply, 400))

	// --- oil purchase ---
	reply, pushes = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(13), Number: ecU32(1)}, 300*time.Millisecond)
	ecCheck(t, "Buying oil", "CS_16001 id=13 (50 gems)", "result 0", fmt.Sprintf("%s pushes %v", ecShort(reply, 150), Names(pushes)), ecRes(reply) == 0)
	reply, _ = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(13), Number: ecU32(1)}, 0)
	ecCheck(t, "Buying oil: row by what was bought", "2nd CS_16001 id=13 (count 0..1)", "result 0 (the day's 2nd purchase fits in 0..1)", ecShort(reply, 100), ecRes(reply) == 0)
	reply, _ = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(13), Number: ecU32(1)}, 0)
	ecCheck(t, "Buying oil: 3rd with the cheap row", "3rd CS_16001 id=13", "refusal (2 already: id 14 applies)", ecShort(reply, 100), ecRes(reply) != 0)
	reply, _ = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(14), Number: ecU32(1)}, 0)
	ecCheck(t, "Buying oil: 3rd with id 14", "CS_16001 id=14", "result 0", ecShort(reply, 100), ecRes(reply) == 0)

	// --- merit shop ---
	reply, _ = ecCall(t, c, &protobuf.CS_18100{Type: ecU32(0)}, 0)
	merit := reply.(*protobuf.SC_18101)
	next = int64(merit.GetNextFlashTime()) - time.Now().Unix()
	ecCheck(t, "Merit shop: list", "CS_18100", "items and refresh ≤10 min",
		fmt.Sprintf("%d items, refresh in %d s, flash_count %d", len(merit.GetArenaShopList()), next, merit.GetFlashCount()),
		len(merit.GetArenaShopList()) > 0 && next > 0 && next <= 600)
	if len(merit.GetArenaShopList()) > 0 {
		id := merit.GetArenaShopList()[0].GetShopId()
		reply, _ = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(id), Number: ecU32(1)}, 0)
		r1 = ecRes(reply)
		reply, _ = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(id), Number: ecU32(1)}, 0)
		ecCheck(t, "Merit shop: purchase", fmt.Sprintf("2 × CS_16001 id=%d", id), "1st 0, 2nd refused (1 per stock)",
			fmt.Sprintf("1.ª %d, 2.ª %d", r1, ecRes(reply)), r1 == 0 && ecRes(reply) != 0)
	}
	reply, _ = ecCall(t, c, &protobuf.CS_18102{Type: ecU32(0)}, 0)
	ecNote(t, "Merit shop: manual refresh", "CS_18102", "result 0 (costs gems)", ecShort(reply, 150), map[bool]string{true: "OK", false: "FAIL"}[ecRes(reply) == 0])

	// --- medal shop ---
	reply, _ = ecCall(t, c, &protobuf.CS_16106{Type: ecU32(0)}, 0)
	medal := reply.(*protobuf.SC_16107)
	next = int64(medal.GetItemFlashTime()) - time.Now().Unix()
	ecCheck(t, "Medal shop: list", "CS_16106", "items and refresh ≤10 min",
		fmt.Sprintf("result %d, %d items, refresh in %d s", medal.GetResult(), len(medal.GetGoodList()), next),
		len(medal.GetGoodList()) > 0 && next > 0 && next <= 600)
	if len(medal.GetGoodList()) > 0 {
		g := medal.GetGoodList()[0]
		t.Logf("medal goods: %s", ecShort(medal, 400))
		reply, _ = ecCall(t, c, &protobuf.CS_16108{FlashTime: medal.ItemFlashTime, Shopid: g.Id, Selected: []*protobuf.SELECTED_INFO{{Id: ecU32(0), Count: ecU32(1)}}}, 0)
		ecCheck(t, "Medal shop: invalid selection", "CS_16108 with id 0", "refusal", ecShort(reply, 100), ecRes(reply) != 0)
	}
	// 28: Universal Bulin (100001), limit 10, 30 medals
	var bulin uint32
	for _, g := range medal.GetGoodList() {
		if g.GetId() == 28 {
			bulin = g.GetCount()
		}
	}
	if bulin > 0 {
		reply, _ = ecCall(t, c, &protobuf.CS_16108{FlashTime: medal.ItemFlashTime, Shopid: ecU32(28), Selected: []*protobuf.SELECTED_INFO{{Id: ecU32(100001), Count: ecU32(bulin)}}}, 0)
		r1 = ecRes(reply)
		d1 := ""
		if m, ok := reply.(*protobuf.SC_16109); ok {
			d1 = ecDrops(m.GetDropList())
		}
		reply, _ = ecCall(t, c, &protobuf.CS_16108{FlashTime: medal.ItemFlashTime, Shopid: ecU32(28), Selected: []*protobuf.SELECTED_INFO{{Id: ecU32(100001), Count: ecU32(1)}}}, 0)
		ecCheck(t, "Medal shop: universal Bulin", fmt.Sprintf("CS_16108 shopid=28 ×%d and then ×1", bulin), "1st 0 with the Bulins, 2nd refused",
			fmt.Sprintf("1.ª %d %s, 2.ª %d", r1, d1, ecRes(reply)), r1 == 0 && ecRes(reply) != 0)
	} else {
		ecNote(t, "Medal shop: universal Bulin", "—", "id 28 in the stock", "not in this stock", "INFO")
	}
	reply, _ = ecCall(t, c, &protobuf.CS_16108{FlashTime: ecU32(medal.GetItemFlashTime() - 600), Shopid: ecU32(28), Selected: []*protobuf.SELECTED_INFO{{Id: ecU32(100001), Count: ecU32(1)}}}, 0)
	ecCheck(t, "Medal shop: old stock", "CS_16108 previous flash_time", "refusal", ecShort(reply, 80), ecRes(reply) != 0)

	// month shops: Core Data 10031 (500 core data, limit 1), Prototype 11004 (15 coins, limit 20)
	reply, _ = ecCall(t, c, &protobuf.CS_16201{Type: ecU32(1), Id: ecU32(10031), Count: ecU32(1)}, 0)
	r1 = ecRes(reply)
	reply, _ = ecCall(t, c, &protobuf.CS_16201{Type: ecU32(1), Id: ecU32(10031), Count: ecU32(1)}, 0)
	ecCheck(t, "Core Data: purchase with limit 1", "2 × CS_16201 type=1 id=10031", "1st 0, 2nd refused", fmt.Sprintf("1st %d, 2nd %d", r1, ecRes(reply)), r1 == 0 && ecRes(reply) != 0)
	reply, _ = ecCall(t, c, &protobuf.CS_16201{Type: ecU32(2), Id: ecU32(11004), Count: ecU32(20)}, 0)
	r1 = ecRes(reply)
	reply, _ = ecCall(t, c, &protobuf.CS_16201{Type: ecU32(2), Id: ecU32(11004), Count: ecU32(1)}, 0)
	ecCheck(t, "Prototype: 20 at once, limit 20", "CS_16201 type=2 id=11004 count=20 and then 1", "1st 0, 2nd refused", fmt.Sprintf("1st %d, 2nd %d", r1, ecRes(reply)), r1 == 0 && ecRes(reply) != 0)
	reply, _ = ecCall(t, c, &protobuf.CS_16201{Type: ecU32(1), Id: ecU32(11004), Count: ecU32(1)}, 0)
	ecCheck(t, "Core Data: another shop's item", "CS_16201 type=1 id=11004", "refusal", ecShort(reply, 80), ecRes(reply) != 0)

	// furniture: 346101 (event, 20 coins / 60 gems); 1001 (always, 1 coin,
	// count 1) comes with the starter backyard, so one more is refused
	reply, pushes = ecCall(t, c, &protobuf.CS_19006{FurnitureId: []uint32{346101}, Currency: ecU32(6)}, 300*time.Millisecond)
	ecCheck(t, "Furniture with dorm coins", "CS_19006 [346101] currency=6", "result 0", fmt.Sprintf("%s pushes %v", ecShort(reply, 80), Names(pushes)), ecRes(reply) == 0)
	reply, _ = ecCall(t, c, &protobuf.CS_19006{FurnitureId: []uint32{1001}, Currency: ecU32(6)}, 0)
	ecCheck(t, "Furniture already owned to its count", "CS_19006 [1001] currency=6 (starter, count 1)", "refusal", ecShort(reply, 80), ecRes(reply) != 0)
	reply, _ = ecCall(t, c, &protobuf.CS_19006{FurnitureId: []uint32{346102}, Currency: ecU32(4)}, 0)
	ecCheck(t, "Furniture with gems", "CS_19006 [346102] currency=4", "result 0", ecShort(reply, 80), ecRes(reply) == 0)
	reply, _ = ecCall(t, c, &protobuf.CS_19006{FurnitureId: []uint32{346123}, Currency: ecU32(6)}, 0)
	ecCheck(t, "Furniture: currency not accepted", "CS_19006 [346123] currency=6 (gems only)", "refusal", ecShort(reply, 80), ecRes(reply) != 0)
	reply, _ = ecCall(t, c, &protobuf.CS_19006{FurnitureId: []uint32{346101}, Currency: ecU32(6)}, 0)
	ecNote(t, "Furniture: buying one already owned", "CS_19006 [346101] again", "refusal if the furniture is unique (the client prevents it)", ecShort(reply, 80), "INFO")

	// skin shop: 70002 (700 gems, permanent)
	reply, pushes = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(70002), Number: ecU32(1)}, 300*time.Millisecond)
	ecCheck(t, "Skin shop: buying", "CS_16001 id=70002 (700 gems)", "result 0", fmt.Sprintf("%s pushes %v", ecShort(reply, 120), Names(pushes)), ecRes(reply) == 0)
	reply, _ = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(70002), Number: ecU32(1)}, 0)
	ecCheck(t, "Skin shop: repeated", "CS_16001 id=70002 again", "refusal", ecShort(reply, 80), ecRes(reply) != 0)

	// final resources: gems spent?
	reply, pushes = ecCall(t, c, &protobuf.CS_22101{Type: ecU32(0)}, 200*time.Millisecond)
	_ = reply
	t.Logf("pushes at end: %v", Names(pushes))

	// --- month shops (Core Data) ---
	if sc, ok := Find[*protobuf.SC_16200](burst); ok {
		t.Logf("SC_16200 at login: month %d core %d blue %d normal %d", sc.GetMonth(), len(sc.GetCoreShopList()), len(sc.GetBlueShopList()), len(sc.GetNormalShopList()))
	}
}
