package e2e

// Fase 5 de PLAN-ROTACION (2026-11-29, scratch): arreglos encontrados en el
// emulador. Jefes de eventos viejos con loop_flag 1 (oldptboss.go) y
// "$ mapas <n>" (mapevents.go). Variables: E2E_ADDR, E2E_DB.

import (
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

func TestRotPhase5Loop(t *testing.T) {
	env := fleetEnvOrSkip(t)
	c, burst := fleetRelogin(t, env, 1)
	defer c.Close()
	if cur, ok := Find[*protobuf.SC_13000](burst); ok && cur.GetCurrentChapter().GetId() != 0 {
		t.Logf("capítulo en curso %d, loop %d: retirada", cur.GetCurrentChapter().GetId(), cur.GetCurrentChapter().GetLoopFlag())
		fleetCall[*protobuf.SC_13104](t, c, &protobuf.CS_13103{Act: proto.Uint32(0), GroupId: proto.Uint32(0), ActArg_1: proto.Uint32(0), ActArg_2: proto.Uint32(0)}, 300*time.Millisecond)
	}
	ships := fleetGroups(burst)[1].GetShipList()
	for _, ch := range []struct {
		name string
		id   uint32
		loop uint32
	}{{"Snowrealm A1", 1790001, 1}, {"Sea of Stars A1", 1780001, 1}, {"Heart-Linking SP1", 1800001, 0}} {
		m, sortie := fleetSortie(t, c, ch.id, fleetMainFleet(1, ships), 0)
		if m == nil {
			t.Errorf("%s: salida rechazada %d", ch.name, sortie.GetResult())
			continue
		}
		got := sortie.GetCurrentChapter().GetLoopFlag()
		t.Logf("%s: loop_flag %d (se espera %d)", ch.name, got, ch.loop)
		if got != ch.loop {
			t.Errorf("%s: loop_flag %d", ch.name, got)
		}
		m.clear(1, 15)
		t.Logf("%s: batallas %d, jefe %v, rechazos %v", ch.name, m.battles, m.bossDown, m.refusals)
		if !m.bossDown || len(m.refusals) > 0 {
			t.Errorf("%s: el jefe no se pudo vencer", ch.name)
		}
		m.op(0, 0, 0, 0)
	}
}

func p5Maps(t *testing.T, c *Client, arg string) (uint32, []uint32) {
	t.Helper()
	if err := c.Send(&protobuf.CS_11100{Cmd: proto.String("mapas"), Arg1: proto.String(arg)}); err != nil {
		t.Fatal(err)
	}
	msgs := c.Drain(800 * time.Millisecond)
	res := uint32(9999)
	if reply, ok := Find[*protobuf.SC_11101](msgs); ok {
		res = reply.GetResult()
		t.Logf("$ mapas %s: result %d msg %q", arg, res, reply.GetMsg())
	}
	var ids []uint32
	if list, ok := Find[*protobuf.SC_11200](msgs); ok {
		for _, a := range list.GetActivityList() {
			ids = append(ids, a.GetId())
		}
	}
	return res, ids
}

func TestRotPhase5Maps(t *testing.T) {
	env := fleetEnvOrSkip(t)
	c, _ := fleetRelogin(t, env, 1)
	defer c.Close()
	maps := []uint32{50326, 50327, 50461, 50462, 5301}
	present := func(ids []uint32) []uint32 {
		var out []uint32
		for _, id := range maps {
			if slices.Contains(ids, id) {
				out = append(out, id)
			}
		}
		return out
	}
	res, ids := p5Maps(t, c, "2")
	t.Logf("con $ mapas 2: %d actividades, mapas presentes %v", len(ids), present(ids))
	if res != 0 || !slices.Equal(present(ids), []uint32{50461, 50462}) {
		t.Errorf("se esperaban solo los mapas de Snowrealm")
	}
	c.Close()
	c2, burst := fleetRelogin(t, env, 1)
	var relog []uint32
	if list, ok := Find[*protobuf.SC_11200](burst); ok {
		for _, a := range list.GetActivityList() {
			relog = append(relog, a.GetId())
		}
	}
	t.Logf("tras volver a entrar: mapas presentes %v", present(relog))
	if !slices.Equal(present(relog), []uint32{50461, 50462}) {
		t.Errorf("la elección no se guardó")
	}
	res, ids = p5Maps(t, c2, "0")
	t.Logf("con $ mapas 0: mapas presentes %v", present(ids))
	if res != 0 || len(present(ids)) != 5 {
		t.Errorf("se esperaban los 5 otra vez")
	}
	bad, _ := p5Maps(t, c2, "9")
	if bad == 0 {
		t.Errorf("$ mapas 9 aceptado")
	}
	c2.Close()
}
