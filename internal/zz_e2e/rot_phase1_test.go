package e2e

// Fase 1 de PLAN-ROTACION (2026-11-29, scratch): con r04 activa en una copia,
// PT del evento en un capítulo de Snowrealm, PT en data1 de la página 50463,
// reclamo de PT, compra en la tienda 50464 (y una más que el límite) y el
// marco 50470. Variables: E2E_ADDR, E2E_DB.

import (
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

func p1Activity(msgs []proto.Message, id uint32) *protobuf.ACTIVITYINFO {
	var found *protobuf.ACTIVITYINFO
	for _, msg := range msgs {
		switch m := msg.(type) {
		case *protobuf.SC_11200:
			for _, a := range m.GetActivityList() {
				if a.GetId() == id {
					found = a
				}
			}
		case *protobuf.SC_11201:
			if m.GetActivityInfo().GetId() == id {
				found = m.GetActivityInfo()
			}
		}
	}
	return found
}

func TestRotPhase1(t *testing.T) {
	env := fleetEnvOrSkip(t)
	c, burst := fleetRelogin(t, env, 1)
	defer c.Close()
	for _, msg := range burst {
		if r, ok := Result(msg); ok && r != 0 {
			t.Logf("login: %s result %d", Name(msg), r)
		}
	}
	var open []uint32
	if list, ok := Find[*protobuf.SC_11200](burst); ok {
		for _, a := range list.GetActivityList() {
			open = append(open, a.GetId())
		}
	}
	t.Logf("SC_11200: %d actividades: %v", len(open), open)
	for _, id := range []uint32{50461, 50463, 50464, 50470} {
		if p1Activity(burst, id) == nil {
			t.Errorf("actividad %d no llegó en SC_11200", id)
		}
	}
	page := p1Activity(burst, 50463)
	before := page.GetData1()
	t.Logf("50463 antes: data1 %d data1_list %v", before, page.GetData1List())
	frame := p1Activity(burst, 50470)
	t.Logf("50470 (marco): data1 %d data2 %d", frame.GetData1(), frame.GetData2())
	res := fleetResources(burst)
	t.Logf("recurso 638 antes: %d", res[638])

	if cur, ok := Find[*protobuf.SC_13000](burst); ok && cur.GetCurrentChapter().GetId() != 0 {
		t.Logf("había un capítulo en curso (%d): retirada", cur.GetCurrentChapter().GetId())
		reply, _ := fleetCall[*protobuf.SC_13104](t, c, &protobuf.CS_13103{Act: proto.Uint32(0), GroupId: proto.Uint32(0), ActArg_1: proto.Uint32(0), ActArg_2: proto.Uint32(0)}, 200*time.Millisecond)
		t.Logf("retirada previa: %d", reply.GetResult())
	}

	// la flota 1 del comandante
	groups := fleetGroups(burst)
	ships := groups[1].GetShipList()
	if len(ships) == 0 {
		t.Fatal("flota 1 vacía")
	}
	m, sortie := fleetSortie(t, c, 1790001, fleetMainFleet(1, ships), 0)
	if m == nil {
		t.Fatalf("salida a A1 (1790001) rechazada: %d", sortie.GetResult())
	}
	m.clear(1, 12)
	t.Logf("batallas %d, jefe %v, rechazos %v", m.battles, m.bossDown, m.refusals)
	pt := uint32(0)
	for _, d := range m.drops {
		if d.GetType() == 1 && d.GetId() == 638 {
			pt += d.GetNumber()
		}
	}
	t.Logf("PT 638 en las batallas: %d (drops %s)", pt, fleetDrops(m.drops))
	if pt == 0 {
		t.Errorf("las batallas de A1 no dieron PT 638")
	}
	ret := m.op(0, 0, 0, 0)
	t.Logf("retirada: %d", ret.GetResult())

	// data1 de la página tras volver a entrar (y el push que mandó cada batalla)
	c.Close()
	c2, burst2 := fleetRelogin(t, env, 1)
	defer c2.Close()
	page2 := p1Activity(burst2, 50463)
	t.Logf("50463 después: data1 %d (antes %d, +%d)", page2.GetData1(), before, page2.GetData1()-before)
	if page2.GetData1()-before != pt {
		t.Errorf("data1 subió %d, el PT ganado fue %d", page2.GetData1()-before, pt)
	}
	res2 := fleetResources(burst2)
	t.Logf("recurso 638 después: %d", res2[638])

	// reclamo de PT: el primer objetivo no reclamado y alcanzado
	targets := []uint32{100, 300, 500, 700, 1000, 1500}
	claimed := map[uint32]bool{}
	for _, v := range page2.GetData1List() {
		claimed[v] = true
	}
	for _, target := range targets {
		if claimed[target] || target > page2.GetData1() {
			continue
		}
		reply, pushes := evOp(t, c2, 50463, 1, target, 0, nil)
		t.Logf("reclamo PT %d: result %d award %s pushes %v", target, reply.GetResult(), evDrops(reply.GetAwardList()), Names(pushes))
		if reply.GetResult() != 0 {
			t.Errorf("reclamo PT %d rechazado", target)
		}
		again, _ := evOp(t, c2, 50463, 1, target, 0, nil)
		t.Logf("reclamo PT %d otra vez: result %d (se espera rechazo)", target, again.GetResult())
		if again.GetResult() == 0 {
			t.Errorf("reclamo repetido de PT %d aceptado", target)
		}
		break
	}

	// PT dado fuera de una batalla (panel de la copia: correo, misiones...)
	c2.Close()
	grant := `{"drops":[{"type":1,"id":638,"count":3000}]}`
	resp, err := http.Post("http://"+p1Admin()+"/api/commanders/1/grant", "application/json", strings.NewReader(grant))
	if err != nil {
		t.Fatalf("grant: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	t.Logf("grant 3000 PT 638: %d %s", resp.StatusCode, strings.TrimSpace(string(body)))
	time.Sleep(300 * time.Millisecond)
	c2, burst2 = fleetRelogin(t, env, 1)
	defer c2.Close()
	page3 := p1Activity(burst2, 50463)
	t.Logf("50463 tras el grant: data1 %d (+%d)", page3.GetData1(), page3.GetData1()-page2.GetData1())
	if page3.GetData1()-page2.GetData1() != 3000 {
		t.Errorf("el grant no sumó 3000 en data1")
	}

	// tienda 50464: artículo 3833 (300 PT, límite 4): 4 compras ok, la 5.ª no
	for i := 1; i <= 5; i++ {
		reply, _ := evOp(t, c2, 50464, 1, 3833, 1, nil)
		t.Logf("compra %d de 3833: result %d award %s", i, reply.GetResult(), evDrops(reply.GetAwardList()))
		if i <= 4 && reply.GetResult() != 0 {
			t.Errorf("compra %d rechazada", i)
		}
		if i == 5 && reply.GetResult() == 0 {
			t.Errorf("compra más allá del límite aceptada")
		}
	}

	// marco 50470
	reply, _ := evOp(t, c2, 50470, 1, 0, 0, nil)
	t.Logf("marco: result %d award %s", reply.GetResult(), evDrops(reply.GetAwardList()))
	if reply.GetResult() != 0 {
		t.Errorf("reclamo del marco rechazado")
	}
	again, _ := evOp(t, c2, 50470, 1, 0, 0, nil)
	t.Logf("marco otra vez: result %d (se espera rechazo)", again.GetResult())
	if again.GetResult() == 0 {
		t.Errorf("marco reclamado dos veces")
	}

	// Heart-Linking: SP1 (1800001) da el PT 407 de la página 5308 (linkActID
	// 5301) y la misión 19984 "Clear SP1" lo paga con el comodín 59571
	hlBefore := p1Activity(burst2, 5308).GetData1()
	t.Logf("5308 antes: data1 %d", hlBefore)
	m2, sortie2 := fleetSortie(t, c2, 1800001, fleetMainFleet(1, ships), 0)
	if m2 == nil {
		t.Fatalf("salida a SP1 rechazada: %d", sortie2.GetResult())
	}
	m2.clear(1, 12)
	pt407 := uint32(0)
	for _, d := range m2.drops {
		if d.GetType() == 1 && d.GetId() == 407 {
			pt407 += d.GetNumber()
		}
	}
	t.Logf("SP1: batallas %d, jefe %v, PT 407 %d, rechazos %v", m2.battles, m2.bossDown, pt407, m2.refusals)
	if pt407 == 0 {
		t.Errorf("SP1 no dio PT 407")
	}
	ret2 := m2.op(0, 0, 0, 0)
	t.Logf("retirada: %d", ret2.GetResult())
	// "Clear SP1" (19984) pide superar SP1, que tiene progress_boss 50: dos
	// jefes. Se cobra en TestRotPhase1b, después de la segunda pasada.

	// estado final tras volver a entrar
	c2.Close()
	c3, burst3 := fleetRelogin(t, env, 1)
	defer c3.Close()
	shop := p1Activity(burst3, 50464)
	t.Logf("50464 final: data1_list %v data2_list %v", shop.GetData1List(), shop.GetData2List())
	f := p1Activity(burst3, 50470)
	t.Logf("50470 final: data1 %d data2 %d", f.GetData1(), f.GetData2())
	t.Logf("recurso 638 final: %d", fleetResources(burst3)[638])
	hl := p1Activity(burst3, 5308)
	t.Logf("5308 final: data1 %d (+%d; batallas %d), recurso 407 %d", hl.GetData1(), hl.GetData1()-hlBefore, pt407, fleetResources(burst3)[407])
	if hl.GetData1()-hlBefore != pt407 {
		t.Errorf("5308 data1 subió %d, se esperaba %d", hl.GetData1()-hlBefore, pt407)
	}
}

// TestRotPhase1b: segunda pasada de SP1 (progress_boss 50: dos jefes para
// superarlo) y la misión 19984, que paga con el comodín 59571 (recurso 407).
func TestRotPhase1b(t *testing.T) {
	env := fleetEnvOrSkip(t)
	c, burst := fleetRelogin(t, env, 1)
	defer c.Close()
	before := p1Activity(burst, 5308).GetData1()
	res407 := fleetResources(burst)[407]
	t.Logf("5308 antes: data1 %d, recurso 407 %d", before, res407)
	ships := fleetGroups(burst)[1].GetShipList()
	m, sortie := fleetSortie(t, c, 1800001, fleetMainFleet(1, ships), 0)
	if m == nil {
		t.Fatalf("salida a SP1 rechazada: %d", sortie.GetResult())
	}
	m.clear(1, 12)
	pt := uint32(0)
	for _, d := range m.drops {
		if d.GetType() == 1 && d.GetId() == 407 {
			pt += d.GetNumber()
		}
	}
	t.Logf("SP1: batallas %d, jefe %v, PT 407 %d", m.battles, m.bossDown, pt)
	ret := m.op(0, 0, 0, 0)
	t.Logf("retirada: %d", ret.GetResult())
	claim, pushes := evClaimTasks(t, c, 5312, 19984)
	t.Logf("misión 19984: result %d award %s pushes %v", claim.GetResult(), evDrops(claim.GetAwardList()), Names(pushes))
	got := false
	for _, d := range claim.GetAwardList() {
		if d.GetType() == 1 && d.GetId() == 407 && d.GetNumber() == 200 {
			got = true
		}
		if d.GetType() == 2 && d.GetId() == 59571 {
			t.Errorf("la misión todavía da el ítem comodín 59571")
		}
	}
	if !got {
		t.Errorf("la misión no dio el recurso 407 x200")
	}
	c.Close()
	c2, burst2 := fleetRelogin(t, env, 1)
	defer c2.Close()
	after := p1Activity(burst2, 5308).GetData1()
	t.Logf("5308 después: data1 %d (+%d; batallas %d + misión 200), recurso 407 %d", after, after-before, pt, fleetResources(burst2)[407])
	if after-before != pt+200 {
		t.Errorf("5308 data1 subió %d, se esperaba %d", after-before, pt+200)
	}
	if items, ok := Find[*protobuf.SC_15001](burst2); ok {
		for _, it := range items.GetItemList() {
			if it.GetId() == 59571 {
				t.Errorf("el ítem comodín 59571 quedó en la bolsa (%d)", it.GetCount())
			}
		}
	}
}

// p1Admin is the test server's panel (E2E_ADMIN, 127.0.0.1:18081 by default).
func p1Admin() string {
	if admin := os.Getenv("E2E_ADMIN"); admin != "" {
		return admin
	}
	return "127.0.0.1:18081"
}
