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
		{"type": 1, "id": 14, "count": 100000}, // free gems
		{"type": 1, "id": 4, "count": 10000},   // paid gems
		{"type": 1, "id": 3, "count": 50000},   // merit
		{"type": 1, "id": 6, "count": 50000},   // dorm coins
		{"type": 2, "id": 15001, "count": 50000}, // honor medals
		{"type": 2, "id": 20001, "count": 500},  // cubes
		{"type": 2, "id": 59900, "count": 5000}, // Core Data
		{"type": 1, "id": 9, "count": 5000},     // Prototype shop coins
	}})
	t.Logf("grant: %s", out)
	c2, burst, err := LoginCommander(econAddr(t), econDB(t), id)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c2.Close() })
	return c2, burst
}

func TestEconShopsNew(t *testing.T) {
	c, burst := ecRich(t, "shop")
	r0 := ecResources(burst)
	t.Logf("resources: gold %d oil %d gems %d/%d merit %d dorm %d", r0[1], r0[2], r0[4], r0[14], r0[3], r0[6])

	// --- general shop ---
	reply, _ := ecCall(t, c, &protobuf.CS_22101{Type: ecU32(0)}, 0)
	street := reply.(*protobuf.SC_22102).GetStreet()
	left := map[uint32]uint32{}
	all20 := true
	for _, g := range street.GetGoodsList() {
		left[g.GetGoodsId()] = g.GetBuyCount()
		if g.GetBuyCount() != 20 {
			all20 = false
		}
	}
	next := int64(street.GetNextFlashTime()) - time.Now().Unix()
	_, has31916 := left[31916]
	ecCheck(t, "Tienda general: lista", "CS_22101", "132 artículos, 20 c/u, incluye 31916, refresco ≤10 min",
		fmt.Sprintf("%d artículos, todos 20: %v, 31916: %v, próximo refresco en %d s, flash_count %d", len(left), all20, has31916, next, street.GetFlashCount()),
		len(left) == 132 && all20 && has31916 && next > 0 && next <= 600)

	reply, pushes := ecCall(t, c, &protobuf.CS_16001{Id: ecU32(31916), Number: ecU32(1)}, 300*time.Millisecond)
	ecCheck(t, "Tienda general: ítem del evento 31916", "CS_16001 id=31916 number=1", "result 0, caja 30390",
		fmt.Sprintf("%s, pushes %v", ecShort(reply, 150), Names(pushes)), ecRes(reply) == 0)

	ok20 := 0
	for i := 0; i < 20; i++ {
		reply, _ = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(21001), Number: ecU32(1)}, 0)
		if ecRes(reply) == 0 {
			ok20++
		}
	}
	reply, _ = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(21001), Number: ecU32(1)}, 0)
	ecCheck(t, "Tienda general: límite 20", "21 × CS_16001 id=21001 (Quick Finisher)", "20 en 0, la 21.ª rechazada",
		fmt.Sprintf("%d en 0, la 21.ª result %d", ok20, ecRes(reply)), ok20 == 20 && ecRes(reply) != 0)

	reply, _ = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(31999), Number: ecU32(20)}, 0)
	r1 := ecRes(reply)
	reply, _ = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(31999), Number: ecU32(1)}, 0)
	ecNote(t, "Tienda general: number=20 de una vez", "CS_16001 id=31999 number=20 y luego number=1", "la 2.ª rechazada (ya se compraron 20)",
		fmt.Sprintf("1.ª result %d, 2.ª result %d", r1, ecRes(reply)), map[bool]string{true: "OK", false: "FALLA"}[r1 != 0 || ecRes(reply) != 0])

	reply, _ = ecCall(t, c, &protobuf.CS_22101{Type: ecU32(0)}, 0)
	for _, g := range reply.(*protobuf.SC_22102).GetStreet().GetGoodsList() {
		left[g.GetGoodsId()] = g.GetBuyCount()
	}
	ecCheck(t, "Tienda general: lo que queda", "CS_22101", "21001 → 0, 31916 → 19",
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
	ecCheck(t, "Tienda general: refresco manual", "CS_16001 id=10 (50 gemas)", "result 0 + push SC_22102 con 21001 en 20, flash_count 1",
		fmt.Sprintf("result %d, push SC_22102 %v, 21001 → %d, flash_count %d", ecRes(reply), okPush, after, flash),
		ecRes(reply) == 0 && okPush && after == 20 && flash == 1)
	// refresh row by count: 4 more on id 10 (limit count 0..3) must fail on the 4th
	res10 := []int{}
	for i := 0; i < 4; i++ {
		reply, _ = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(10), Number: ecU32(1)}, 300*time.Millisecond)
		res10 = append(res10, ecRes(reply))
	}
	reply, _ = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(11), Number: ecU32(1)}, 300*time.Millisecond)
	ecCheck(t, "Tienda general: precio del refresco", "4 × CS_16001 id=10 y 1 × id=11", "id 10 vale para flash 0..3; la 4.ª de id 10 se rechaza y id 11 (100 gemas) pasa",
		fmt.Sprintf("id 10: %v, id 11: %d", res10, ecRes(reply)), len(res10) == 4 && res10[0] == 0 && res10[1] == 0 && res10[2] == 0 && res10[3] != 0 && ecRes(reply) == 0)

	// --- gem shop ---
	reply, _ = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(61003), Number: ecU32(1)}, 0)
	ecCheck(t, "Tienda de gemas: 11 cubos", "CS_16001 id=61003", "result 0, 11 cubos", ecShort(reply, 150), ecRes(reply) == 0)
	reply, _ = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(61001), Number: ecU32(1)}, 0)
	ecCheck(t, "Tienda de gemas: ampliar dique", "CS_16001 id=61001", "result 0", ecShort(reply, 150), ecRes(reply) == 0)
	reply, _ = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(61005), Number: ecU32(1)}, 0)
	ecNote(t, "Tienda de gemas: 3000 de oro con oro en 500k", "CS_16001 id=61005", "result 0 (el cliente puede avisar del tope)", ecShort(reply, 150), "INFO")
	// gift package of the event (60892, once for good)
	reply, _ = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(60892), Number: ecU32(1)}, 0)
	r1 = ecRes(reply)
	reply, _ = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(60892), Number: ecU32(1)}, 0)
	ecCheck(t, "Pack con gemas del evento 60892 (límite 1)", "2 × CS_16001 id=60892", "1.ª 0, 2.ª rechazada",
		fmt.Sprintf("1.ª %d, 2.ª %d", r1, ecRes(reply)), r1 == 0 && ecRes(reply) != 0)
	reply, pushes = ecCall(t, c, &protobuf.CS_16104{Type: ecU32(0)}, 0)
	t.Logf("CS_16104: %s", ecShort(reply, 400))

	// --- oil purchase ---
	reply, pushes = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(13), Number: ecU32(1)}, 300*time.Millisecond)
	ecCheck(t, "Comprar petróleo", "CS_16001 id=13 (50 gemas)", "result 0", fmt.Sprintf("%s pushes %v", ecShort(reply, 150), Names(pushes)), ecRes(reply) == 0)
	reply, _ = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(13), Number: ecU32(1)}, 0)
	ecCheck(t, "Comprar petróleo: fila según lo comprado", "2.ª CS_16001 id=13 (count 0..1)", "result 0 (2.ª compra del día entra en 0..1)", ecShort(reply, 100), ecRes(reply) == 0)
	reply, _ = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(13), Number: ecU32(1)}, 0)
	ecCheck(t, "Comprar petróleo: 3.ª con la fila barata", "3.ª CS_16001 id=13", "rechazo (ya van 2: corresponde id 14)", ecShort(reply, 100), ecRes(reply) != 0)
	reply, _ = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(14), Number: ecU32(1)}, 0)
	ecCheck(t, "Comprar petróleo: 3.ª con id 14", "CS_16001 id=14", "result 0", ecShort(reply, 100), ecRes(reply) == 0)

	// --- merit shop ---
	reply, _ = ecCall(t, c, &protobuf.CS_18100{Type: ecU32(0)}, 0)
	merit := reply.(*protobuf.SC_18101)
	next = int64(merit.GetNextFlashTime()) - time.Now().Unix()
	ecCheck(t, "Tienda de méritos: lista", "CS_18100", "artículos y refresco ≤10 min",
		fmt.Sprintf("%d artículos, refresco en %d s, flash_count %d", len(merit.GetArenaShopList()), next, merit.GetFlashCount()),
		len(merit.GetArenaShopList()) > 0 && next > 0 && next <= 600)
	if len(merit.GetArenaShopList()) > 0 {
		id := merit.GetArenaShopList()[0].GetShopId()
		reply, _ = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(id), Number: ecU32(1)}, 0)
		r1 = ecRes(reply)
		reply, _ = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(id), Number: ecU32(1)}, 0)
		ecCheck(t, "Tienda de méritos: compra", fmt.Sprintf("2 × CS_16001 id=%d", id), "1.ª 0, 2.ª rechazada (1 por stock)",
			fmt.Sprintf("1.ª %d, 2.ª %d", r1, ecRes(reply)), r1 == 0 && ecRes(reply) != 0)
	}
	reply, _ = ecCall(t, c, &protobuf.CS_18102{Type: ecU32(0)}, 0)
	ecNote(t, "Tienda de méritos: refresco manual", "CS_18102", "result 0 (cuesta gemas)", ecShort(reply, 150), map[bool]string{true: "OK", false: "FALLA"}[ecRes(reply) == 0])

	// --- medal shop ---
	reply, _ = ecCall(t, c, &protobuf.CS_16106{Type: ecU32(0)}, 0)
	medal := reply.(*protobuf.SC_16107)
	next = int64(medal.GetItemFlashTime()) - time.Now().Unix()
	ecCheck(t, "Tienda de medallas: lista", "CS_16106", "artículos y refresco ≤10 min",
		fmt.Sprintf("result %d, %d artículos, refresco en %d s", medal.GetResult(), len(medal.GetGoodList()), next),
		len(medal.GetGoodList()) > 0 && next > 0 && next <= 600)
	if len(medal.GetGoodList()) > 0 {
		g := medal.GetGoodList()[0]
		t.Logf("medal goods: %s", ecShort(medal, 400))
		reply, _ = ecCall(t, c, &protobuf.CS_16108{FlashTime: medal.ItemFlashTime, Shopid: g.Id, Selected: []*protobuf.SELECTED_INFO{{Id: ecU32(0), Count: ecU32(1)}}}, 0)
		ecCheck(t, "Tienda de medallas: selección inválida", "CS_16108 con id 0", "rechazo", ecShort(reply, 100), ecRes(reply) != 0)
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
		ecCheck(t, "Tienda de medallas: Bulin universal", fmt.Sprintf("CS_16108 shopid=28 ×%d y luego ×1", bulin), "1.ª 0 con los Bulin, 2.ª rechazada",
			fmt.Sprintf("1.ª %d %s, 2.ª %d", r1, d1, ecRes(reply)), r1 == 0 && ecRes(reply) != 0)
	} else {
		ecNote(t, "Tienda de medallas: Bulin universal", "—", "id 28 en el stock", "no está en este stock", "INFO")
	}
	reply, _ = ecCall(t, c, &protobuf.CS_16108{FlashTime: ecU32(medal.GetItemFlashTime() - 600), Shopid: ecU32(28), Selected: []*protobuf.SELECTED_INFO{{Id: ecU32(100001), Count: ecU32(1)}}}, 0)
	ecCheck(t, "Tienda de medallas: stock viejo", "CS_16108 flash_time anterior", "rechazo", ecShort(reply, 80), ecRes(reply) != 0)

	// month shops: Core Data 10031 (500 core data, limit 1), Prototype 11004 (15 coins, limit 20)
	reply, _ = ecCall(t, c, &protobuf.CS_16201{Type: ecU32(1), Id: ecU32(10031), Count: ecU32(1)}, 0)
	r1 = ecRes(reply)
	reply, _ = ecCall(t, c, &protobuf.CS_16201{Type: ecU32(1), Id: ecU32(10031), Count: ecU32(1)}, 0)
	ecCheck(t, "Core Data: compra con límite 1", "2 × CS_16201 type=1 id=10031", "1.ª 0, 2.ª rechazada", fmt.Sprintf("1.ª %d, 2.ª %d", r1, ecRes(reply)), r1 == 0 && ecRes(reply) != 0)
	reply, _ = ecCall(t, c, &protobuf.CS_16201{Type: ecU32(2), Id: ecU32(11004), Count: ecU32(20)}, 0)
	r1 = ecRes(reply)
	reply, _ = ecCall(t, c, &protobuf.CS_16201{Type: ecU32(2), Id: ecU32(11004), Count: ecU32(1)}, 0)
	ecCheck(t, "Prototype: 20 de una vez, límite 20", "CS_16201 type=2 id=11004 count=20 y luego 1", "1.ª 0, 2.ª rechazada", fmt.Sprintf("1.ª %d, 2.ª %d", r1, ecRes(reply)), r1 == 0 && ecRes(reply) != 0)
	reply, _ = ecCall(t, c, &protobuf.CS_16201{Type: ecU32(1), Id: ecU32(11004), Count: ecU32(1)}, 0)
	ecCheck(t, "Core Data: artículo de otra tienda", "CS_16201 type=1 id=11004", "rechazo", ecShort(reply, 80), ecRes(reply) != 0)

	// furniture: 346101 (event, 20 coins / 60 gems), 1001 (always, 1 coin)
	reply, pushes = ecCall(t, c, &protobuf.CS_19006{FurnitureId: []uint32{346101, 1001}, Currency: ecU32(6)}, 300*time.Millisecond)
	ecCheck(t, "Muebles con monedas de dormitorio", "CS_19006 [346101 1001] currency=6", "result 0", fmt.Sprintf("%s pushes %v", ecShort(reply, 80), Names(pushes)), ecRes(reply) == 0)
	reply, _ = ecCall(t, c, &protobuf.CS_19006{FurnitureId: []uint32{346102}, Currency: ecU32(4)}, 0)
	ecCheck(t, "Muebles con gemas", "CS_19006 [346102] currency=4", "result 0", ecShort(reply, 80), ecRes(reply) == 0)
	reply, _ = ecCall(t, c, &protobuf.CS_19006{FurnitureId: []uint32{346123}, Currency: ecU32(6)}, 0)
	ecCheck(t, "Muebles: moneda no admitida", "CS_19006 [346123] currency=6 (solo gemas)", "rechazo", ecShort(reply, 80), ecRes(reply) != 0)
	reply, _ = ecCall(t, c, &protobuf.CS_19006{FurnitureId: []uint32{346101}, Currency: ecU32(6)}, 0)
	ecNote(t, "Muebles: comprar uno que ya se tiene", "CS_19006 [346101] otra vez", "rechazo si el mueble es único (el cliente lo impide)", ecShort(reply, 80), "INFO")

	// skin shop: 70002 (700 gems, permanent)
	reply, pushes = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(70002), Number: ecU32(1)}, 300*time.Millisecond)
	ecCheck(t, "Tienda de skins: comprar", "CS_16001 id=70002 (700 gemas)", "result 0", fmt.Sprintf("%s pushes %v", ecShort(reply, 120), Names(pushes)), ecRes(reply) == 0)
	reply, _ = ecCall(t, c, &protobuf.CS_16001{Id: ecU32(70002), Number: ecU32(1)}, 0)
	ecCheck(t, "Tienda de skins: repetida", "CS_16001 id=70002 otra vez", "rechazo", ecShort(reply, 80), ecRes(reply) != 0)

	// final resources: gems spent?
	reply, pushes = ecCall(t, c, &protobuf.CS_22101{Type: ecU32(0)}, 200*time.Millisecond)
	_ = reply
	t.Logf("pushes at end: %v", Names(pushes))

	// --- month shops (Core Data) ---
	if sc, ok := Find[*protobuf.SC_16200](burst); ok {
		t.Logf("SC_16200 at login: month %d core %d blue %d normal %d", sc.GetMonth(), len(sc.GetCoreShopList()), len(sc.GetBlueShopList()), len(sc.GetNormalShopList()))
	}
}
