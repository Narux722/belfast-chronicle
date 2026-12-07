package e2e

// Fase 4 de PLAN-ROTACION (2026-11-29, scratch): recorrido de punta a punta
// de la rotación r04 sobre una copia, como lo haría un jugador. Escribe un
// informe en markdown (E2E_OUT/qa-r04.md). Variables: E2E_ADDR, E2E_DB,
// E2E_ADMIN (panel del servidor de prueba), E2E_DATA (la copia de data que
// usa el servidor), E2E_OUT.

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

type p4Row struct {
	step, sent, want, got string
	status               string
}

type p4Report struct {
	t    *testing.T
	rows []p4Row
}

func (r *p4Report) check(step, sent, want, got string, ok bool) {
	r.t.Helper()
	status := "OK"
	if !ok {
		status = "FALLA"
		r.t.Errorf("%s: %s (se esperaba %s)", step, got, want)
	} else {
		r.t.Logf("%s: %s", step, got)
	}
	r.rows = append(r.rows, p4Row{step, sent, want, got, status})
}

func (r *p4Report) note(step, sent, got string) {
	r.t.Helper()
	r.t.Logf("%s: %s", step, got)
	r.rows = append(r.rows, p4Row{step, sent, "—", got, "nota"})
}

func (r *p4Report) write(path string) {
	var b strings.Builder
	b.WriteString("| Paso | Enviado | Esperado | Obtenido | Estado |\n|---|---|---|---|---|\n")
	clean := func(s string) string { return strings.ReplaceAll(s, "|", "/") }
	for _, row := range r.rows {
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n", clean(row.step), clean(row.sent), clean(row.want), clean(row.got), row.status)
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		r.t.Error(err)
	}
}

// p4Data is what the tour reads from the data copy.
type p4Data struct {
	acts       map[uint32]p4Act
	r04        []uint32
	ptTargets  map[uint32][]uint32 // activity_event_pt by id
	taskTarget map[uint32]uint32
}

type p4Act struct {
	Type       uint32          `json:"type"`
	ConfigID   uint32          `json:"config_id"`
	ConfigData json.RawMessage `json:"config_data"`
}

func p4ReadTable[T any](t *testing.T, dir string, paths ...string) map[string]T {
	t.Helper()
	out := map[string]T{}
	for _, path := range paths {
		raw, err := os.ReadFile(filepath.Join(dir, path))
		if err != nil {
			continue
		}
		var rows map[string]json.RawMessage
		if err := json.Unmarshal(raw, &rows); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		for id, row := range rows {
			var v T
			if json.Unmarshal(row, &v) == nil {
				out[id] = v
			}
		}
	}
	return out
}

func p4IDs(raw json.RawMessage) []uint32 {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return nil
	}
	var out []uint32
	var walk func(any)
	walk = func(x any) {
		switch x := x.(type) {
		case float64:
			out = append(out, uint32(x))
		case []any:
			for _, y := range x {
				walk(y)
			}
		}
	}
	walk(v)
	return out
}

func p4Load(t *testing.T) p4Data {
	t.Helper()
	dir := os.Getenv("E2E_DATA")
	if dir == "" {
		t.Skip("E2E_DATA not set")
	}
	dir = filepath.Join(dir, "EN")
	var data p4Data
	data.acts = map[uint32]p4Act{}
	for id, act := range p4ReadTable[p4Act](t, dir, "ShareCfg/activity_template.json", "server/overlay/activity_template.json") {
		var n uint32
		fmt.Sscan(id, &n)
		data.acts[n] = act
	}
	var rotation struct {
		Rotations []struct {
			ID     string `json:"id"`
			Events []struct {
				Activities []uint32 `json:"activities"`
			} `json:"events"`
		} `json:"rotations"`
	}
	raw, err := os.ReadFile(filepath.Join(dir, "server/event_rotation.json"))
	if err != nil || json.Unmarshal(raw, &rotation) != nil {
		t.Fatalf("event_rotation.json: %v", err)
	}
	for _, r := range rotation.Rotations {
		if r.ID == "r04" {
			for _, e := range r.Events {
				data.r04 = append(data.r04, e.Activities...)
			}
		}
	}
	data.ptTargets = map[uint32][]uint32{}
	for id, row := range p4ReadTable[struct {
		Target []uint32 `json:"target"`
	}](t, dir, "ShareCfg/activity_event_pt.json", "server/overlay/activity_event_pt.json") {
		var n uint32
		fmt.Sscan(id, &n)
		data.ptTargets[n] = row.Target
	}
	data.taskTarget = map[uint32]uint32{}
	for id, row := range p4ReadTable[struct {
		TargetNum uint32 `json:"target_num"`
	}](t, dir, "sharecfgdata/task_data_template.json") {
		var n uint32
		fmt.Sscan(id, &n)
		data.taskTarget[n] = row.TargetNum
	}
	return data
}

func (d p4Data) ofType(kind uint32) []uint32 {
	var ids []uint32
	for _, id := range d.r04 {
		if d.acts[id].Type == kind {
			ids = append(ids, id)
		}
	}
	return ids
}

func p4Open(burst []proto.Message) map[uint32]*protobuf.ACTIVITYINFO {
	open := map[uint32]*protobuf.ACTIVITYINFO{}
	if list, ok := Find[*protobuf.SC_11200](burst); ok {
		for _, a := range list.GetActivityList() {
			open[a.GetId()] = a
		}
	}
	return open
}

func p4Admin(t *testing.T, drops string) string {
	t.Helper()
	resp, err := http.Post("http://"+p1Admin()+"/api/commanders/1/grant", "application/json", strings.NewReader(`{"drops":`+drops+`}`))
	if err != nil {
		t.Fatalf("grant: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	time.Sleep(300 * time.Millisecond)
	return fmt.Sprintf("%d %s", resp.StatusCode, strings.TrimSpace(string(body)))
}

func TestRotPhase4(t *testing.T) {
	env := fleetEnvOrSkip(t)
	data := p4Load(t)
	out := os.Getenv("E2E_OUT")
	if out == "" {
		out = os.TempDir()
	}
	r := &p4Report{t: t}
	defer r.write(filepath.Join(out, "qa-r04.md"))

	// 1. login
	c, burst := fleetRelogin(t, env, 1)
	defer func() { c.Close() }()
	bad := 0
	for _, msg := range burst {
		if res, ok := Result(msg); ok && res != 0 {
			bad++
		}
	}
	r.check("Login", "login del comandante 1", "todas las respuestas en 0", fmt.Sprintf("%d paquetes, %d con error", len(burst), bad), bad == 0)
	open := p4Open(burst)
	var missing []uint32
	for _, id := range data.r04 {
		if _, ok := open[id]; !ok {
			missing = append(missing, id)
		}
	}
	r.check("Actividades de r04 abiertas", "SC_11200", "las 51 de la rotación (la validación ya sacó 50329, 50337 y 2 duplicadas)",
		fmt.Sprintf("%d de %d abiertas; faltan %v", len(data.r04)-len(missing), len(data.r04), missing), len(missing) == 0)
	var retired []uint32
	for _, id := range []uint32{51401, 51402, 51404, 51409, 51413, 50661, 50670, 7031, 7032, 4, 9, 30209, 51688} {
		if _, ok := open[id]; ok {
			retired = append(retired, id)
		}
	}
	r.check("Nada del evento retirado ni de los eventos sacados", "SC_11200", "ninguna", fmt.Sprintf("abiertas: %v", retired), len(retired) == 0)
	lists := 0
	if list, ok := Find[*protobuf.SC_20201](burst); ok {
		for _, a := range list.GetInfo() {
			if slices.Contains(data.r04, a.GetActId()) {
				lists++
			}
		}
	}
	r.check("Listas de misiones de r04", "SC_20201", "las listas de tipo 13 abiertas", fmt.Sprintf("%d listas de r04 (tipo 13 en la rotación: %d)", lists, len(data.ofType(13))), lists > 0)
	ships := fleetGroups(burst)[1].GetShipList()

	// 2. un mapa por evento
	for _, ch := range []struct {
		name   string
		id, pt uint32
	}{{"Sea of Stars A1", 1780001, 607}, {"Snowrealm A1", 1790001, 638}, {"Heart-Linking SP1", 1800001, 407}} {
		m, sortie := fleetSortie(t, c, ch.id, fleetMainFleet(1, ships), 0)
		if m == nil {
			r.check("Mapa "+ch.name, fmt.Sprintf("CS_13101 %d", ch.id), "result 0", fmt.Sprintf("result %d", sortie.GetResult()), false)
			continue
		}
		m.clear(1, 15)
		pt := uint32(0)
		for _, d := range m.drops {
			if d.GetType() == 1 && d.GetId() == ch.pt {
				pt += d.GetNumber()
			}
		}
		ret, pushes := fleetCall[*protobuf.SC_13104](t, c, &protobuf.CS_13103{Act: proto.Uint32(0), GroupId: proto.Uint32(0), ActArg_1: proto.Uint32(0), ActArg_2: proto.Uint32(0)}, 400*time.Millisecond)
		_, stars := Find[*protobuf.SC_13001](pushes)
		r.check("Mapa "+ch.name, fmt.Sprintf("CS_13101 %d, batallas, CS_13103 retirada", ch.id), fmt.Sprintf("jefe vencido, PT %d, retirada 0, estrellas enviadas", ch.pt),
			fmt.Sprintf("%d batallas, jefe %v, PT %d = %d, rechazos %v, retirada %d, SC_13001 %v", m.battles, m.bossDown, ch.pt, pt, m.refusals, ret.GetResult(), stars),
			m.bossDown && pt > 0 && len(m.refusals) == 0 && ret.GetResult() == 0 && stars)
	}

	// 3. logins de 7 días
	for _, id := range data.ofType(3) {
		reply, _ := evOp(t, c, id, 1, 0, 0, nil)
		again, _ := evOp(t, c, id, 1, 0, 0, nil)
		r.check(fmt.Sprintf("Login de 7 días %d", id), fmt.Sprintf("CS_11202 %d cmd 1 (dos veces)", id), "día 1 cobrado; el segundo el mismo día rechazado",
			fmt.Sprintf("result %d award %s; repetido result %d", reply.GetResult(), evDrops(reply.GetAwardList()), again.GetResult()), reply.GetResult() == 0 && again.GetResult() != 0)
	}

	// 4. banners: uno por banner, y uno con ticket (el login de Snowrealm da 3)
	for _, b := range []struct {
		id, ticket uint32
		label      string
	}{{50467, 0, "Snowrealm (pool 10)"}, {5307, 0, "Heart-Linking (pool 4)"}, {50467, 1, "Snowrealm con ticket"}, {50467, 0, "Snowrealm, 2.º"}} {
		reply, _ := evOp(t, c, b.id, 1, 1, b.ticket, nil)
		var got []string
		for _, build := range reply.GetBuild() {
			got = append(got, fmt.Sprintf("pool %d", build.GetBuildId()))
		}
		r.check("Banner "+b.label, fmt.Sprintf("CS_11202 %d cmd 1 arg1 1 arg2 %d", b.id, b.ticket), "result 0 y 1 construcción", fmt.Sprintf("result %d, construcciones %v", reply.GetResult(), got), reply.GetResult() == 0 && len(reply.GetBuild()) == 1)
	}

	// 5. marcos
	for _, id := range data.ofType(87) {
		reply, _ := evOp(t, c, id, 1, 0, 0, nil)
		r.check(fmt.Sprintf("Marco %d", id), fmt.Sprintf("CS_11202 %d cmd 1", id), "result 0 y el marco", fmt.Sprintf("result %d award %s", reply.GetResult(), evDrops(reply.GetAwardList())), reply.GetResult() == 0 && len(reply.GetAwardList()) == 1)
	}

	// 6. misiones al azar
	reply, pushes := evOp(t, c, 50344, 1, 0, 0, nil)
	added := 0
	if list, ok := Find[*protobuf.SC_20003](pushes); ok {
		added = len(list.GetInfo())
	}
	r.check("Misiones diarias al azar", "CS_11202 50344 cmd 1", "result 0 y 3 misiones", fmt.Sprintf("result %d, %d misiones", reply.GetResult(), added), reply.GetResult() == 0 && added == 3)

	// 7. listas por día (tipo 18): abrir y cobrar el "Log in" del día 1
	for _, l := range []struct{ act, login uint32 }{{50323, 24923}, {50471, 25303}} {
		open, pushes := evOp(t, c, l.act, 1, 0, 0, nil)
		got := 0
		if list, ok := Find[*protobuf.SC_20003](pushes); ok {
			got = len(list.GetInfo())
		}
		claim, _ := fleetCall[*protobuf.SC_20006](t, c, &protobuf.CS_20005{Id: proto.Uint32(l.login)}, 300*time.Millisecond)
		r.check(fmt.Sprintf("Lista por día %d", l.act), fmt.Sprintf("CS_11202 %d cmd 1; CS_20005 %d", l.act, l.login), "días abiertos y el login cobrado",
			fmt.Sprintf("result %d, %d misiones nuevas; cobro %d award %s", open.GetResult(), got, claim.GetResult(), evDrops(claim.GetAwardList())), open.GetResult() == 0 && claim.GetResult() == 0)
	}

	// 8. relogin para leer el PT y el progreso de las misiones
	c.Close()
	c, burst = fleetRelogin(t, env, 1)
	open = p4Open(burst)

	// 9. páginas de PT: el primer objetivo alcanzado de cada una
	for _, id := range data.ofType(74) {
		page, ok := open[id]
		if !ok {
			continue
		}
		targets := data.ptTargets[data.acts[id].ConfigID]
		target := uint32(0)
		for _, v := range targets {
			if v <= page.GetData1() && !slices.Contains(page.GetData1List(), v) {
				target = v
				break
			}
		}
		if target == 0 {
			r.note(fmt.Sprintf("Página de PT %d", id), "—", fmt.Sprintf("data1 %d, primer objetivo %v: nada alcanzado", page.GetData1(), targets[:min(1, len(targets))]))
			continue
		}
		reply, _ := evOp(t, c, id, 1, target, 0, nil)
		r.check(fmt.Sprintf("Página de PT %d", id), fmt.Sprintf("CS_11202 %d cmd 1 arg1 %d", id, target), "result 0", fmt.Sprintf("data1 %d; result %d award %s", page.GetData1(), reply.GetResult(), evDrops(reply.GetAwardList())), reply.GetResult() == 0)
	}

	// 10. misiones: todo lo cobrable de cada lista de tipo 13
	if list, ok := Find[*protobuf.SC_20201](burst); ok {
		for _, a := range list.GetInfo() {
			if !slices.Contains(data.r04, a.GetActId()) {
				continue
			}
			var ready []uint32
			for _, task := range a.GetTasks() {
				if target := data.taskTarget[task.GetId()]; target > 0 && task.GetProgress() >= target {
					ready = append(ready, task.GetId())
				}
			}
			if len(ready) == 0 {
				r.note(fmt.Sprintf("Lista de misiones %d", a.GetActId()), "SC_20201", fmt.Sprintf("%d misiones, ninguna cobrable todavía", len(a.GetTasks())))
				continue
			}
			claim, _ := evClaimTasks(t, c, a.GetActId(), ready...)
			r.check(fmt.Sprintf("Lista de misiones %d", a.GetActId()), fmt.Sprintf("CS_20205 %d %v", a.GetActId(), ready), "result 0", fmt.Sprintf("result %d award %s", claim.GetResult(), evDrops(claim.GetAwardList())), claim.GetResult() == 0)
		}
	}

	// 11. revista de skins (5311): sus misiones están en SC_20001
	magazine := uint32(0)
	if list, ok := Find[*protobuf.SC_20001](burst); ok {
		for _, task := range list.GetInfo() {
			if slices.Contains([]uint32{19998, 19999, 20000}, task.GetId()) && task.GetSubmitTime() == 0 && magazine == 0 {
				magazine = task.GetId()
			}
		}
	}
	if magazine == 0 {
		r.check("Revista de skins 5311", "SC_20001", "sus misiones (19998-20000)", "no están", false)
	} else {
		claim, _ := fleetCall[*protobuf.SC_20006](t, c, &protobuf.CS_20005{Id: proto.Uint32(magazine)}, 300*time.Millisecond)
		r.check("Revista de skins 5311", fmt.Sprintf("CS_20005 %d", magazine), "result 0", fmt.Sprintf("result %d award %s", claim.GetResult(), evDrops(claim.GetAwardList())), claim.GetResult() == 0)
	}

	// 12. tiendas del evento y Tienda general
	for _, s := range []struct{ act, goods uint32 }{{50330, 3632}, {50464, 3855}, {5317, 2525}} {
		reply, _ := evOp(t, c, s.act, 1, s.goods, 1, nil)
		r.check(fmt.Sprintf("Tienda del evento %d", s.act), fmt.Sprintf("CS_11202 %d cmd 1 arg1 %d arg2 1", s.act, s.goods), "result 0", fmt.Sprintf("result %d award %s", reply.GetResult(), evDrops(reply.GetAwardList())), reply.GetResult() == 0)
	}
	for _, item := range []uint32{31951, 31949, 31947} {
		reply, _, err := c.Call(&protobuf.CS_16001{Id: proto.Uint32(item), Number: proto.Uint32(1)}, 300*time.Millisecond)
		res, _ := Result(reply)
		r.check(fmt.Sprintf("Tienda general %d", item), fmt.Sprintf("CS_16001 %d ×1", item), "result 0", fmt.Sprintf("%s result %d err %v", Name(reply), res, err), err == nil && res == 0)
	}

	// 13. minijuego musical: una etapa
	mg, _ := fleetCall[*protobuf.SC_26104](t, c, &protobuf.CS_26103{Hubid: proto.Uint32(12), Cmd: proto.Uint32(1), Args1: []uint32{1000, 0, 16}}, 300*time.Millisecond)
	r.check("Minijuego 5310", "CS_26103 hub 12 cmd 1", "result 0 y una etapa", fmt.Sprintf("result %d, etapas %d", mg.GetResult(), mg.GetHub().GetUsedCnt()), mg.GetResult() == 0 && mg.GetHub().GetUsedCnt() == 1)

	// 14. rompecabezas 5309: las 12 piezas (por el panel de la copia), armado y completo
	c.Close()
	var drops []string
	for piece := uint32(70181); piece <= 70192; piece++ {
		drops = append(drops, fmt.Sprintf(`{"type":8,"id":%d,"count":1}`, piece))
	}
	r.note("Piezas del rompecabezas", "POST /api/commanders/1/grant (12 piezas)", p4Admin(t, "["+strings.Join(drops, ",")+"]"))
	c, burst = fleetRelogin(t, env, 1)
	placed := 0
	for piece := uint32(70181); piece <= 70192; piece++ {
		if reply, _ := evOp(t, c, 5309, 2, piece, 0, nil); reply.GetResult() == 0 {
			placed++
		}
	}
	done, _ := evOp(t, c, 5309, 1, 0, 0, nil)
	r.check("Rompecabezas 5309", "CS_11202 5309 cmd 2 ×12 y cmd 1", "12 piezas puestas y completo", fmt.Sprintf("%d piezas, completar result %d award %s", placed, done.GetResult(), evDrops(done.GetAwardList())), placed == 12 && done.GetResult() == 0)

	// 15. relogin final: lo hecho quedó guardado
	c.Close()
	c, burst = fleetRelogin(t, env, 1)
	open = p4Open(burst)
	state := func(id uint32) *protobuf.ACTIVITYINFO { return open[id] }
	tickets := state(50474).GetData1()
	r.check("Estado guardado", "login", "7 días en 1, marco cobrado, compra en 50464, rompecabezas completo, 4 tickets (3 del login − 1 usado + 1 del PT + 1 de la misión de 15 victorias)",
		fmt.Sprintf("50473 data1 %d; 50470 data2 %d; 50464 compras %v; 5309 data1 %d; tickets 50474 %d", state(50473).GetData1(), state(50470).GetData2(), state(50464).GetData1List(), state(5309).GetData1(), tickets),
		state(50473).GetData1() == 1 && state(50470).GetData2() == 1 && slices.Contains(state(50464).GetData1List(), 3855) && state(5309).GetData1() == 1 && tickets == 4)
}

// TestRotPhase4Official: con el servidor de prueba vuelto a calendario
// oficial, nada de r04 queda abierto.
func TestRotPhase4Official(t *testing.T) {
	env := fleetEnvOrSkip(t)
	data := p4Load(t)
	c, burst := fleetRelogin(t, env, 1)
	defer c.Close()
	open := p4Open(burst)
	var still []uint32
	for _, id := range data.r04 {
		if _, ok := open[id]; ok {
			still = append(still, id)
		}
	}
	t.Logf("calendario oficial: %d actividades abiertas; de r04 siguen %v", len(open), still)
	if len(still) > 0 {
		t.Errorf("quedan actividades de r04 abiertas: %v", still)
	}
}
