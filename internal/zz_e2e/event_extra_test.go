package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// evPanelGrant grants drops through the test server's panel.
func evPanelGrant(t *testing.T, admin string, id uint32, drops [][3]uint32) {
	t.Helper()
	type drop struct {
		Type  uint32 `json:"type"`
		ID    uint32 `json:"id"`
		Count uint32 `json:"count"`
	}
	var body struct {
		Drops []drop `json:"drops"`
	}
	for _, d := range drops {
		body.Drops = append(body.Drops, drop{d[0], d[1], d[2]})
	}
	b, _ := json.Marshal(body)
	resp, err := http.Post(fmt.Sprintf("http://%s/api/commanders/%d/grant", admin, id), "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	t.Logf("panel grant %v -> %s", drops, resp.Status)
}

// TestEventExtraNewAccount: the passes' paid tracks (free packs), PT claims
// and 25756 with granted PT, and the cmds the Lua can't tell (m02.lua).
func TestEventExtraNewAccount(t *testing.T) {
	env := evSetup(t)
	id, _ := strconv.Atoi(os.Getenv("E2E_NEWID"))
	admin := os.Getenv("E2E_ADMIN")
	if id == 0 || admin == "" {
		t.Skip("E2E_NEWID / E2E_ADMIN not set")
	}
	l := &evLog{t: t}
	defer l.write(env, "rec_extra_new.json")
	c, _, err := LoginCommander(env.addr, env.db, uint32(id))
	if err != nil {
		t.Fatal(err)
	}
	c.Drain(500 * time.Millisecond)

	r, _ := evOp(t, c, 7031, 3, 100, 0, nil)
	l.check("nueva: pase crucero nivel pago sin pase", "CS_11202 7031 cmd 3 arg1 100", "result != 0", fmt.Sprintf("result %d", r.GetResult()), r.GetResult() != 0)
	for _, pack := range []struct{ shop, act uint32 }{{1030, 7031}, {1306, 7306}} {
		reply, pushes, err := c.Call(&protobuf.CS_11501{ShopId: proto.Uint32(pack.shop), Device: proto.Uint32(11)}, 500*time.Millisecond)
		if err != nil {
			t.Fatal(err)
		}
		res := reply.(*protobuf.SC_11502)
		info, has := Find[*protobuf.SC_11201](pushes)
		got := fmt.Sprintf("SC_11502 result %d; SC_11201 %v %s; pushes %s", res.GetResult(), has, evJSON(info), evPushNames(pushes))
		l.check(fmt.Sprintf("nueva: compra del pase pago %d (pack gratis)", pack.shop), fmt.Sprintf("CS_11501 shop_id %d", pack.shop), "5002 (sin SDK) + SC_11201 del pase con data2 1", got, res.GetResult() == 5002 && has && info.GetActivityInfo().GetId() == pack.act && info.GetActivityInfo().GetData2() == 1)
	}
	r, _ = evOp(t, c, 7031, 4, 0, 0, nil)
	l.check("nueva: pase crucero cobrar todo tras el pase", "CS_11202 7031 cmd 4", "result 0 con premios base y pagos", fmt.Sprintf("result %d award %s", r.GetResult(), evDrops(r.GetAwardList())), r.GetResult() == 0 && len(r.GetAwardList()) > 0)
	r, _ = evOp(t, c, 7031, 3, 100, 0, nil)
	l.check("nueva: pase crucero nivel pago ya cobrado", "CS_11202 7031 cmd 3 arg1 100", "result != 0", fmt.Sprintf("result %d", r.GetResult()), r.GetResult() != 0)
	r, _ = evOp(t, c, 7306, 1, 0, 0, nil)
	l.check("nueva: pase BF cobrar todo tras el pase", "CS_11202 7306 cmd 1", "result 0 con premios", fmt.Sprintf("result %d award %s", r.GetResult(), evDrops(r.GetAwardList())), r.GetResult() == 0 && len(r.GetAwardList()) > 0)
	r, _ = evOp(t, c, 7031, 5, 0, 0, nil)
	l.note("nueva: pase crucero cmd 5 (updateCrusingActivityTask, m02.lua sin descompilar)", "CS_11202 7031 cmd 5", "result 0 sin premios (decisión local)", fmt.Sprintf("result %d award %s", r.GetResult(), evDrops(r.GetAwardList())), "INFO")
	r, _ = evOp(t, c, 50663, 1, 0, 0, nil)
	l.note("nueva: 50663 cmd 1 (ReturnPage: updateActivityTaskStatus, m02.lua)", "CS_11202 50663 cmd 1", "desconocido (m02.lua)", fmt.Sprintf("result %d", r.GetResult()), "LIMITE")
	c.Close()

	// 10,000 PT more, then the PT page and 25756
	evPanelGrant(t, admin, uint32(id), [][3]uint32{{8, 66133, 10000}})
	time.Sleep(500 * time.Millisecond)
	c2, burst, err := LoginCommander(env.addr, env.db, uint32(id))
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	c2.Drain(500 * time.Millisecond)
	a := evActivity(burst, 51404)
	l.check("nueva: 51404 tras dar 10.000 PT", "panel grant [8,66133,10000] + CS_11001", "data1 10040 data4 10040", fmt.Sprintf("data1 %d data4 %d", a.GetData1(), a.GetData4()), a.GetData1() == 10040)
	a = evActivity(burst, 51407)
	l.check("nueva: 51407 ranking PT", "", "data1 10040", fmt.Sprint(a.GetData1()), a.GetData1() == 10040)
	r, _ = evOp(t, c2, 51404, 1, 100, 0, nil)
	l.check("nueva: PT 51404 cobrar 100 (cmd 1)", "CS_11202 51404 cmd 1 arg1 100", "result 0", fmt.Sprintf("result %d award %s", r.GetResult(), evDrops(r.GetAwardList())), r.GetResult() == 0)
	r, _ = evOp(t, c2, 51404, 4, 10000, 0, nil)
	l.check("nueva: PT 51404 cobrar hasta 10000 (cmd 4)", "CS_11202 51404 cmd 4 arg1 10000", "result 0 con 24 niveles", fmt.Sprintf("result %d award %s", r.GetResult(), evDrops(r.GetAwardList())), r.GetResult() == 0 && len(r.GetAwardList()) > 0)
	r, _ = evOp(t, c2, 51404, 1, 11000, 0, nil)
	l.check("nueva: PT 51404 objetivo no alcanzado", "CS_11202 51404 cmd 1 arg1 11000", "result != 0", fmt.Sprintf("result %d", r.GetResult()), r.GetResult() != 0)
	evClaim(t, l, c2, "nueva", burst, 51409, 25756, true, "10.000 Romantic Grails con 10.040 (sub 1032)")
	evClaim(t, l, c2, "nueva", burst, 51409, 25756, false, "10.000 Romantic Grails repetida")
}

// TestEventRotationR04: login on the server whose data copy has r04 active
// (E2E_ROT_ADDR, E2E_ROT_DB): what SC_11200 opens.
func TestEventRotationR04(t *testing.T) {
	addr, dbPath := os.Getenv("E2E_ROT_ADDR"), os.Getenv("E2E_ROT_DB")
	if addr == "" || dbPath == "" {
		t.Skip("E2E_ROT_ADDR / E2E_ROT_DB not set")
	}
	env := evSetup(t)
	l := &evLog{t: t}
	defer l.write(env, "rec_rotation_r04.json")
	c, burst, err := LoginCommander(addr, dbPath, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.Drain(500 * time.Millisecond)
	evDump(t, env, "login_c1_r04.json", burst)
	evSanity(l, "r04", burst)
	var veritas []uint32
	for _, id := range []uint32{51401, 51402, 51403, 51404, 51405, 51407, 51408, 51409, 51410, 51412, 51413, 51689, 8140, 8141} {
		if evActivity(burst, id) != nil {
			veritas = append(veritas, id)
		}
	}
	l.check("r04: evento actual (solo overlay) cerrado por la rotación", "CS_11001 con event_rotation active r04 (copia de data)", "ninguna de 51401-51413/51689/8140/8141 abierta", fmt.Sprint(veritas), len(veritas) == 0)
	for _, id := range []uint32{5307, 51401, 5309, 51413} {
		l.note(fmt.Sprintf("r04: %d en SC_11200", id), "", "", fmt.Sprint(evActivity(burst, id) != nil), "INFO")
	}
	both := evActivity(burst, 5307) != nil && evActivity(burst, 51401) != nil
	l.check("r04: un banner por pool (pool 4)", "", "no 5307 y 51401 a la vez", fmt.Sprintf("5307+51401 abiertas: %v", both), !both)
	both = evActivity(burst, 5309) != nil && evActivity(burst, 51413) != nil
	l.check("r04: un rompecabezas tipo 21", "", "no 5309 y 51413 a la vez", fmt.Sprintf("5309+51413 abiertas: %v", both), !both)
}
