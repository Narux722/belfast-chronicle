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
	l.check("new: cruise pass paid level without the pass", "CS_11202 7031 cmd 3 arg1 100", "result != 0", fmt.Sprintf("result %d", r.GetResult()), r.GetResult() != 0)
	for _, pack := range []struct{ shop, act uint32 }{{1030, 7031}, {1306, 7306}} {
		reply, pushes, err := c.Call(&protobuf.CS_11501{ShopId: proto.Uint32(pack.shop), Device: proto.Uint32(11)}, 500*time.Millisecond)
		if err != nil {
			t.Fatal(err)
		}
		res := reply.(*protobuf.SC_11502)
		info, has := Find[*protobuf.SC_11201](pushes)
		got := fmt.Sprintf("SC_11502 result %d; SC_11201 %v %s; pushes %s", res.GetResult(), has, evJSON(info), evPushNames(pushes))
		l.check(fmt.Sprintf("new: purchase of paid pass %d (free pack)", pack.shop), fmt.Sprintf("CS_11501 shop_id %d", pack.shop), "5002 (without SDK) + the pass's SC_11201 with data2 1", got, res.GetResult() == 5002 && has && info.GetActivityInfo().GetId() == pack.act && info.GetActivityInfo().GetData2() == 1)
	}
	r, _ = evOp(t, c, 7031, 4, 0, 0, nil)
	l.check("new: cruise pass claim all after the pass", "CS_11202 7031 cmd 4", "result 0 with base and paid rewards", fmt.Sprintf("result %d award %s", r.GetResult(), evDrops(r.GetAwardList())), r.GetResult() == 0 && len(r.GetAwardList()) > 0)
	r, _ = evOp(t, c, 7031, 3, 100, 0, nil)
	l.check("new: cruise pass paid level already claimed", "CS_11202 7031 cmd 3 arg1 100", "result != 0", fmt.Sprintf("result %d", r.GetResult()), r.GetResult() != 0)
	r, _ = evOp(t, c, 7306, 1, 0, 0, nil)
	l.check("new: BF pass claim all after the pass", "CS_11202 7306 cmd 1", "result 0 with rewards", fmt.Sprintf("result %d award %s", r.GetResult(), evDrops(r.GetAwardList())), r.GetResult() == 0 && len(r.GetAwardList()) > 0)
	r, _ = evOp(t, c, 7031, 5, 0, 0, nil)
	l.note("new: cruise pass cmd 5 (updateCrusingActivityTask, m02.lua not decompiled)", "CS_11202 7031 cmd 5", "result 0 without rewards (a local choice)", fmt.Sprintf("result %d award %s", r.GetResult(), evDrops(r.GetAwardList())), "INFO")
	r, _ = evOp(t, c, 50663, 1, 0, 0, nil)
	l.note("new: 50663 cmd 1 (ReturnPage: updateActivityTaskStatus, m02.lua)", "CS_11202 50663 cmd 1", "unknown (m02.lua)", fmt.Sprintf("result %d", r.GetResult()), "LIMIT")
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
	l.check("new: 51404 after giving 10,000 PT", "panel grant [8,66133,10000] + CS_11001", "data1 10040 data4 10040", fmt.Sprintf("data1 %d data4 %d", a.GetData1(), a.GetData4()), a.GetData1() == 10040)
	a = evActivity(burst, 51407)
	l.check("new: 51407 PT ranking", "", "data1 10040", fmt.Sprint(a.GetData1()), a.GetData1() == 10040)
	r, _ = evOp(t, c2, 51404, 1, 100, 0, nil)
	l.check("new: PT 51404 claim 100 (cmd 1)", "CS_11202 51404 cmd 1 arg1 100", "result 0", fmt.Sprintf("result %d award %s", r.GetResult(), evDrops(r.GetAwardList())), r.GetResult() == 0)
	r, _ = evOp(t, c2, 51404, 4, 10000, 0, nil)
	l.check("new: PT 51404 claim up to 10000 (cmd 4)", "CS_11202 51404 cmd 4 arg1 10000", "result 0 with 24 levels", fmt.Sprintf("result %d award %s", r.GetResult(), evDrops(r.GetAwardList())), r.GetResult() == 0 && len(r.GetAwardList()) > 0)
	r, _ = evOp(t, c2, 51404, 1, 11000, 0, nil)
	l.check("new: PT 51404 target not reached", "CS_11202 51404 cmd 1 arg1 11000", "result != 0", fmt.Sprintf("result %d", r.GetResult()), r.GetResult() != 0)
	evClaim(t, l, c2, "new", burst, 51409, 25756, true, "10,000 Romantic Grails with 10,040 (sub 1032)")
	evClaim(t, l, c2, "new", burst, 51409, 25756, false, "10,000 Romantic Grails repeated")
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
	l.check("r04: then-current event (overlay only) closed by the rotation", "CS_11001 with event_rotation active r04 (a copy of data)", "none of 51401-51413/51689/8140/8141 open", fmt.Sprint(veritas), len(veritas) == 0)
	for _, id := range []uint32{5307, 51401, 5309, 51413} {
		l.note(fmt.Sprintf("r04: %d in SC_11200", id), "", "", fmt.Sprint(evActivity(burst, id) != nil), "INFO")
	}
	both := evActivity(burst, 5307) != nil && evActivity(burst, 51401) != nil
	l.check("r04: one banner per pool (pool 4)", "", "not 5307 and 51401 at once", fmt.Sprintf("5307+51401 open: %v", both), !both)
	both = evActivity(burst, 5309) != nil && evActivity(burst, 51413) != nil
	l.check("r04: one type 21 puzzle", "", "not 5309 and 51413 at once", fmt.Sprintf("5309+51413 open: %v", both), !both)
}
