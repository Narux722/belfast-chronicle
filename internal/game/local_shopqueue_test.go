//go:build !core

package game

import (
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestLocal_TiendaRotacion_RepetidosDeAUno (2026-12-06:
// "que no aparezcan paquetes de más si no reclamaste el anterior"): con
// dedupe, los packs con gemas de la rotación con la misma caja y el mismo
// precio (r05: un Limited Build Supplies por evento) se venden de a uno. El
// juego solo ve el primero que no está agotado: los de atrás se informan
// comprados hasta su límite. Sin dedupe se ven todos.
func TestLocal_TiendaRotacion_RepetidosDeAUno(t *testing.T) {
	base := shopSchemeConfig{Enabled: true, RotationOnly: true, Permanent: true, NoCountdown: true}
	sin, err := buildShopScheme(base, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(sin.queues) != 0 {
		t.Errorf("sin dedupe hay %d colas", len(sin.queues))
	}
	base.Dedupe = true
	state, err := buildShopScheme(base, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	// la cola más larga de la rotación activa (r05: los Limited Build Supplies)
	var cola []uint32
	for _, q := range state.queues {
		if len(q) > len(cola) {
			cola = q
		}
	}
	if len(cola) < 3 {
		t.Fatalf("sin una cola de al menos 3 packs repetidos: %v", state.queues)
	}
	informado := func(reply *protobuf.SC_16105) map[uint32]uint32 {
		m := map[uint32]uint32{}
		for _, info := range reply.GetNormalList() {
			m[info.GetShopId()] = info.GetPayCount()
		}
		return m
	}
	// nada comprado: se ve el primero, los otros figuran agotados
	reply := &protobuf.SC_16105{}
	queuedSoldOut(state, reply)
	m := informado(reply)
	if _, ok := m[cola[0]]; ok {
		t.Errorf("el primero (%d) figura comprado: %d", cola[0], m[cola[0]])
	}
	for _, id := range cola[1:] {
		if m[id] != shopTemplate[id].times || m[id] == 0 {
			t.Errorf("%d en espera figura con %d compras (límite %d)", id, m[id], shopTemplate[id].times)
		}
	}
	// el primero comprado hasta su límite: se ve el segundo
	limite := shopTemplate[cola[0]].times
	reply = &protobuf.SC_16105{NormalList: []*protobuf.SHOPINFO{{ShopId: proto.Uint32(cola[0]), PayCount: proto.Uint32(limite)}}}
	queuedSoldOut(state, reply)
	m = informado(reply)
	if m[cola[0]] != limite {
		t.Errorf("las compras reales del primero cambiaron: %d", m[cola[0]])
	}
	if _, ok := m[cola[1]]; ok {
		t.Errorf("comprado el primero, el segundo (%d) sigue en espera", cola[1])
	}
	for _, id := range cola[2:] {
		if m[id] != shopTemplate[id].times {
			t.Errorf("%d tendría que seguir en espera", id)
		}
	}
}

// TestLocal_TiendaRotacion_Escondidos:
// los packs de hide (los Lv. Pack (Old), 60001-60004) no se venden aunque
// sean del período de la rotación.
func TestLocal_TiendaRotacion_Escondidos(t *testing.T) {
	config := shopSchemeConfig{Enabled: true, RotationOnly: true, Permanent: true, NoCountdown: true, Hide: []uint32{60001, 60002, 60003, 60004}}
	state, err := buildShopScheme(config, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range config.Hide {
		if slices.Contains(state.gift, id) {
			t.Errorf("%d sigue a la venta", id)
		}
	}
}
