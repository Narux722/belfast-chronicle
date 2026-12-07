package e2e

// Fase 2 de PLAN-ROTACION (2026-11-29, scratch): con r04 activa en una copia,
// misiones diarias al azar (50344), "vencé al jefe con Guam a flote"
// (sub_type 16, lista 50345) y el minijuego musical (hub 12, actividad 5310).
// Variables: E2E_ADDR, E2E_DB, E2E_ADMIN (panel del servidor de prueba).

import (
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

var p2Pool = []uint32{24943, 24944, 24945, 24946, 24947, 24948, 24949, 24950, 24951, 24952, 24953, 24954, 24955, 24956, 24957}

// p2Random sends 50344 cmd 1 and returns the result, the tasks added and
// the tasks taken out.
func p2Random(t *testing.T, c *Client) (uint32, []uint32, []uint32) {
	t.Helper()
	reply, pushes := evOp(t, c, 50344, 1, 0, 0, nil)
	var added, removed []uint32
	for _, msg := range pushes {
		switch m := msg.(type) {
		case *protobuf.SC_20003:
			for _, task := range m.GetInfo() {
				added = append(added, task.GetId())
			}
		case *protobuf.SC_20004:
			removed = append(removed, m.GetIdList()...)
		}
	}
	return reply.GetResult(), added, removed
}

func p2Tasks(burst []proto.Message) []uint32 {
	var ids []uint32
	if list, ok := Find[*protobuf.SC_20001](burst); ok {
		for _, task := range list.GetInfo() {
			if slices.Contains(p2Pool, task.GetId()) && task.GetSubmitTime() == 0 {
				ids = append(ids, task.GetId())
			}
		}
	}
	slices.Sort(ids)
	return ids
}

// TestRotPhase2a: primer pedido del día y un segundo pedido el mismo día.
func TestRotPhase2a(t *testing.T) {
	env := fleetEnvOrSkip(t)
	c, burst := fleetRelogin(t, env, 1)
	defer c.Close()
	act := p1Activity(burst, 50344)
	if act == nil {
		t.Fatal("50344 no llegó en SC_11200")
	}
	t.Logf("50344 antes: data1 %d; misiones al azar en SC_20001: %v", act.GetData1(), p2Tasks(burst))
	result, added, removed := p2Random(t, c)
	t.Logf("pedido 1: result %d, agregadas %v, sacadas %v", result, added, removed)
	if result != 0 || len(added) != 3 {
		t.Errorf("se esperaban 3 misiones nuevas con result 0")
	}
	for _, id := range added {
		if !slices.Contains(p2Pool, id) {
			t.Errorf("misión %d fuera de la lista de 50337", id)
		}
	}
	result, added2, removed2 := p2Random(t, c)
	t.Logf("pedido 2 (mismo día): result %d, agregadas %v, sacadas %v", result, added2, removed2)
	if result != 0 || len(added2) != 0 || len(removed2) != 0 {
		t.Errorf("el segundo pedido del día cambió algo")
	}
	c.Close()
	c2, burst2 := fleetRelogin(t, env, 1)
	defer c2.Close()
	t.Logf("tras volver a entrar: 50344 data1 %d, misiones %v", p1Activity(burst2, 50344).GetData1(), p2Tasks(burst2))
}

// TestRotPhase2b: con data1 movido a ayer en la base de la copia, el pedido
// saca las de ayer y da 3 nuevas.
func TestRotPhase2b(t *testing.T) {
	env := fleetEnvOrSkip(t)
	c, burst := fleetRelogin(t, env, 1)
	defer c.Close()
	before := p2Tasks(burst)
	t.Logf("50344 data1 %d; misiones de ayer %v", p1Activity(burst, 50344).GetData1(), before)
	result, added, removed := p2Random(t, c)
	slices.Sort(removed)
	t.Logf("pedido del día nuevo: result %d, agregadas %v, sacadas %v", result, added, removed)
	if result != 0 || len(added) != 3 || !slices.Equal(removed, before) {
		t.Errorf("se esperaba sacar %v y dar 3 nuevas", before)
	}
}

func p2Grant(t *testing.T, drops string) {
	t.Helper()
	admin := os.Getenv("E2E_ADMIN")
	if admin == "" {
		t.Skip("E2E_ADMIN not set")
	}
	resp, err := http.Post("http://"+admin+"/api/commanders/1/grant", "application/json", strings.NewReader(`{"drops":`+drops+`}`))
	if err != nil {
		t.Fatalf("grant: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	t.Logf("grant %s: %d %s", drops, resp.StatusCode, strings.TrimSpace(string(body)))
	time.Sleep(300 * time.Millisecond)
}

// TestRotPhase2c: B3 de Sea of Stars (1780006, jefe 1781213) con Guam a flote
// cuenta la 24958 y no la 24959 (Constellation).
func TestRotPhase2c(t *testing.T) {
	env := fleetEnvOrSkip(t)
	p2Grant(t, `[{"type":4,"id":118021,"count":1}]`)
	c, burst := fleetRelogin(t, env, 1)
	defer c.Close()
	guam := uint32(0)
	for id, ship := range fleetShips(burst) {
		if ship.GetTemplateId() == 118021 {
			guam = max(guam, id)
		}
	}
	if guam == 0 {
		t.Fatal("Guam no está en el dique")
	}
	t.Logf("Guam: nave %d; 24958 %d, 24959 %d", guam, evTaskProgress(burst, 50345, 24958), evTaskProgress(burst, 50345, 24959))
	m, sortie := fleetSortie(t, c, 1780006, fleetMainFleet(1, []uint32{guam}), 0)
	if m == nil {
		t.Fatalf("salida a B3 rechazada: %d", sortie.GetResult())
	}
	m.clear(1, 15)
	t.Logf("B3: batallas %d, jefe %v, rechazos %v", m.battles, m.bossDown, m.refusals)
	if !m.bossDown {
		t.Fatal("no se venció al jefe")
	}
	ret := m.op(0, 0, 0, 0)
	t.Logf("retirada: %d", ret.GetResult())
	c.Close()
	c2, burst2 := fleetRelogin(t, env, 1)
	defer c2.Close()
	guamTask, other := evTaskProgress(burst2, 50345, 24958), evTaskProgress(burst2, 50345, 24959)
	t.Logf("tras la batalla: 24958 (Guam) %d, 24959 (Constellation) %d", guamTask, other)
	if guamTask != 1 || other != 0 {
		t.Errorf("se esperaba 24958 en 1 y 24959 en 0")
	}
	claim, pushes := evClaimTasks(t, c2, 50345, 24958)
	t.Logf("cobro 24958: result %d award %s pushes %v", claim.GetResult(), evDrops(claim.GetAwardList()), Names(pushes))
	if claim.GetResult() != 0 {
		t.Errorf("cobro de 24958 rechazado")
	}
}

func p2Hub(t *testing.T, c *Client, cmd uint32, args ...uint32) *protobuf.SC_26104 {
	t.Helper()
	reply, _ := fleetCall[*protobuf.SC_26104](t, c, &protobuf.CS_26103{Hubid: proto.Uint32(12), Cmd: proto.Uint32(cmd), Args1: args}, 200*time.Millisecond)
	hub := reply.GetHub()
	t.Logf("CS_26103 cmd %d %v: result %d award %s hub disp %d usados %d", cmd, args, reply.GetResult(), evDrops(reply.GetAwardList()), hub.GetAvailableCnt(), hub.GetUsedCnt())
	return reply
}

// TestRotPhase2d: el minijuego musical (hub 12 de la actividad 5310).
func TestRotPhase2d(t *testing.T) {
	env := fleetEnvOrSkip(t)
	c, _ := fleetRelogin(t, env, 1)
	defer c.Close()
	hubs, _ := fleetCall[*protobuf.SC_26102](t, c, &protobuf.CS_26101{Type: proto.Uint32(0)}, 200*time.Millisecond)
	var hub *protobuf.MINIGAMEHUB
	for _, h := range hubs.GetHubs() {
		if h.GetId() == 12 {
			hub = h
		}
	}
	if hub == nil {
		t.Fatalf("SC_26102 sin el hub 12 (%d hubs)", len(hubs.GetHubs()))
	}
	t.Logf("hub 12: disponibles %d, usados %d, final %d", hub.GetAvailableCnt(), hub.GetUsedCnt(), hub.GetUltimate())
	if r := p2Hub(t, c, 5, 16, 1).GetResult(); r != 0 {
		t.Errorf("CMD_PLAY rechazado")
	}
	if r := p2Hub(t, c, 4, 16, 12345, 0).GetResult(); r != 0 {
		t.Errorf("CMD_HIGH_SCORE rechazado")
	}
	// el musical no tiene premio por etapa (simple_config_data sin drop):
	// la página muestra etapas hechas y el premio final (reward_need 7)
	done := p2Hub(t, c, 1, 12345, 0, 16)
	if done.GetResult() != 0 || done.GetHub().GetUsedCnt() != hub.GetUsedCnt()+1 {
		t.Errorf("CMD_COMPLETE no sumó la etapa")
	}
	if p2Hub(t, c, 1, 12345, 0, 16).GetResult() == 0 {
		t.Errorf("segunda etapa el mismo día aceptada (1 ticket por día)")
	}
}

// TestRotPhase2e: con 7 etapas hechas (base de la copia), el premio final
// del hub 12 una sola vez.
func TestRotPhase2e(t *testing.T) {
	env := fleetEnvOrSkip(t)
	c, _ := fleetRelogin(t, env, 1)
	defer c.Close()
	final := p2Hub(t, c, 2)
	if final.GetResult() != 0 || len(final.GetAwardList()) == 0 {
		t.Errorf("premio final rechazado o vacío")
	}
	if p2Hub(t, c, 2).GetResult() == 0 {
		t.Errorf("premio final cobrado dos veces")
	}
}
