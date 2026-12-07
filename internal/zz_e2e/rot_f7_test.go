package e2e

// Las páginas de evento de las rotaciones, con su rotación activa. El
// servidor de prueba corre con una copia de data donde la rotación está
// activa (BELFAST_DATA, "events use rNN"); la prueba no sabe cuál: mira las
// páginas de esos tipos que llegan en SC_11200. Variables: E2E_ADDR,
// E2E_DB (copia de la base con el comandante 1).
//
// Por cada página abierta:
//   - llega en SC_11200 con lo que el juego lee sin comprobar (Mall: la
//     estructura mall; Town: las listas 1 a 5; edificios: las listas 1 y 2);
//   - un cmd que no existe vuelve SC_11203 rechazado, sin cortar la conexión
//     (el despachador la atiende: antes la rechazaba igual, pero como
//     "sin handler");
//   - un marco 87 con tareas trae su lista en SC_20201.

import (
	"encoding/json"
	"os"
	"sort"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// f7Types son los tipos de actividad de esas páginas.
var f7Types = map[uint32]string{
	15: "nave prestada (A21)", 19: "votación (A22)", 51: "Monopoly (A02)", 55: "Wishing Well (A01)",
	67: "edificios (A04)", 76: "comisiones del evento (A28)", 87: "marco (X17)", 91: "termas (A05)",
	111: "jefe (A03)", 117: "historias con llave (A18)", 135: "posada (A20)", 137: "Reverse Pac-Man (A23)",
	140: "Mall (A24)", 1001: "Puzzle Connect (A06)", 127: "Stronghold (A29)",
}

// f7ActivityTypes son los tipos de activity_template (con el overlay).
func f7ActivityTypes(t *testing.T) map[uint32]uint32 {
	t.Helper()
	types := map[uint32]uint32{}
	for _, path := range []string{"../../data/EN/ShareCfg/activity_template.json", "../../data/EN/server/overlay/activity_template.json"} {
		raw, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			continue
		} else if err != nil {
			t.Fatal(err)
		}
		var rows map[string]struct {
			ID   uint32 `json:"id"`
			Type uint32 `json:"type"`
		}
		if err := json.Unmarshal(raw, &rows); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		for _, row := range rows {
			types[row.ID] = row.Type
		}
	}
	return types
}

// f7Lists son las claves de date1_key_value_list de una página.
func f7Lists(info *protobuf.ACTIVITYINFO) map[uint32]bool {
	keys := map[uint32]bool{}
	for _, list := range info.GetDate1KeyValueList() {
		keys[list.GetKey()] = true
	}
	return keys
}

func TestRotF7(t *testing.T) {
	env := fleetEnvOrSkip(t)
	types := f7ActivityTypes(t)
	c, burst := fleetRelogin(t, env, 1)
	defer c.Close()
	list, ok := Find[*protobuf.SC_11200](burst)
	if !ok {
		t.Fatal("el login no trajo SC_11200")
	}
	tasks := map[uint32]*protobuf.ACT_TASK_INIT_LIST{}
	if init, ok := Find[*protobuf.SC_20201](burst); ok {
		for _, info := range init.GetInfo() {
			tasks[info.GetActId()] = info
		}
	}
	var pages []*protobuf.ACTIVITYINFO
	for _, info := range list.GetActivityList() {
		if _, ours := f7Types[types[info.GetId()]]; ours {
			pages = append(pages, info)
		}
	}
	sort.Slice(pages, func(i, j int) bool { return pages[i].GetId() < pages[j].GetId() })
	if len(pages) == 0 {
		t.Skip("ninguna página de F7 abierta en esta rotación")
	}
	for _, info := range pages {
		id, kind := info.GetId(), types[info.GetId()]
		switch kind {
		case 140:
			if info.GetMall() == nil {
				t.Errorf("%d %s: SC_11200 sin mall (MallActivity lo lee sin comprobar)", id, f7Types[kind])
			}
		case 135:
			for key := uint32(1); key <= 5; key++ {
				if !f7Lists(info)[key] {
					t.Errorf("%d %s: SC_11200 sin la lista %d (TownActivity2 las indexa)", id, f7Types[kind], key)
				}
			}
		case 67:
			if lists := f7Lists(info); !lists[1] || !lists[2] {
				t.Errorf("%d %s: SC_11200 sin las listas 1 y 2", id, f7Types[kind])
			}
		case 87:
			if frame, ok := tasks[id]; ok {
				t.Logf("%d %s: SC_20201 con %d tareas y %d terminadas", id, f7Types[kind], len(frame.GetTasks()), len(frame.GetFinishIds()))
			} else {
				t.Logf("%d %s: sin tareas en SC_20201 (su marco no tiene)", id, f7Types[kind])
			}
		}
		reply, pushes, err := c.Call(&protobuf.CS_11202{ActivityId: proto.Uint32(id), Cmd: proto.Uint32(9999)}, 150*time.Millisecond)
		if err != nil {
			t.Fatalf("%d %s: CS_11202 cmd 9999: %v (pushes %v)", id, f7Types[kind], err, Names(pushes))
		}
		answer, ok := reply.(*protobuf.SC_11203)
		if !ok {
			t.Errorf("%d %s: cmd 9999 respondió %s", id, f7Types[kind], Name(reply))
			continue
		}
		if answer.GetResult() == 0 {
			t.Errorf("%d %s: cmd 9999 aceptado", id, f7Types[kind])
		}
		t.Logf("%d %s: en SC_11200; cmd 9999 rechazado (%d)", id, f7Types[kind], answer.GetResult())
	}
	// la conexión sigue viva
	if _, _, err := c.Call(&protobuf.CS_11202{ActivityId: proto.Uint32(pages[0].GetId()), Cmd: proto.Uint32(9999)}, 100*time.Millisecond); err != nil {
		t.Errorf("la conexión se cortó: %v", err)
	}
}
