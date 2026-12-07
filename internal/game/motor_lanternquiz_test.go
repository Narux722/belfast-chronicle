package game

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestMotor_LanternQuiz_PremiosPorDia:
// el Lantern Quiz (juego 64 de Lantern Festival 2024, hub 54, r05) no trae
// sus premios en el cliente y no daba nada. Ahora da los de la wiki EN: el
// día 1 dos planos de reforma T2 al azar y 300 de oro; el día 7, dos
// Special General Blueprint de la serie 5 y 300 de oro. Un hub con premios
// en el cliente no usa el archivo.
func TestMotor_LanternQuiz_PremiosPorDia(t *testing.T) {
	hub, ok := miniGameHub[54]
	if !ok {
		t.Fatal("sin hub 54")
	}
	dia1, ok := miniGameServerStage(hub, 0)
	if !ok {
		t.Fatal("el día 1 no da nada")
	}
	var planos, oro uint32
	for _, d := range dia1 {
		switch {
		case d.GetType() == 2 && slices.Contains([]uint32{18002, 18012, 18022, 18032}, d.GetId()):
			planos += d.GetNumber()
		case d.GetType() == 1 && d.GetId() == 1:
			oro += d.GetNumber()
		default:
			t.Errorf("día 1: premio inesperado %v", d)
		}
	}
	if planos != 2 || oro != 300 {
		t.Errorf("día 1: %d planos T2 y %d de oro", planos, oro)
	}
	dia7, ok := miniGameServerStage(hub, 6)
	if !ok || len(dia7) != 2 || dia7[0].GetId() != 42046 || dia7[0].GetNumber() != 2 {
		t.Errorf("día 7: %v", dia7)
	}
	if _, ok := miniGameServerStage(hub, 7); ok {
		t.Error("hay un día 8")
	}
	for id, otro := range miniGameHub {
		if id == 54 || len(otro.games) == 0 || len(miniGameStages(otro, nil)) == 0 {
			continue
		}
		if _, ok := miniGameServerStage(otro, 0); ok {
			t.Errorf("el hub %d tiene premios en el cliente y también en el archivo", id)
		}
	}
}

// TestMotor_MinijuegoManjuuCampus (auditoría de clases de falla del
// 2026-12-06): el minijuego de Manjuu Campus (juego 31, hub 35, r01) tampoco
// traía premios; ahora da los 7 de la wiki EN, con los Mystery resueltos.
func TestMotor_MinijuegoManjuuCampus(t *testing.T) {
	hub, ok := miniGameHub[35]
	if !ok {
		t.Fatal("sin hub 35")
	}
	for dia := range uint32(7) {
		drops, ok := miniGameServerStage(hub, dia)
		if !ok || len(drops) == 0 {
			t.Fatalf("día %d sin premio", dia+1)
		}
		for _, d := range drops {
			if d.GetType() == 2 && (d.GetId() == 54034 || d.GetId() == 54051 || d.GetId() == 54006) {
				t.Errorf("día %d: el Mystery %d quedó sin resolver", dia+1, d.GetId())
			}
		}
	}
}

// TestMotor_Minijuego_FushunPremioFinal (auditoría de clases de falla del
// 2026-12-06): Fushun's Adventure (hub 53, r05) da un Red Envelope en cada
// una de las 6 primeras etapas y, completadas las 7, a Fushun: su premio
// final está solo en reward_display (reward 0) y el servidor no lo daba.
func TestMotor_Minijuego_FushunPremioFinal(t *testing.T) {
	hub := miniGameHub[53]
	act := hub.ActID
	abrirDesde(t, act, activityConfigs[act].Type, 8)
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	pedir := func(cmd uint32) *protobuf.SC_26104 {
		cliente := clienteFalso(c.ID)
		if err := game.handleMiniGameOperation(cliente, &protobuf.CS_26103{Hubid: proto.Uint32(53), Cmd: proto.Uint32(cmd), Args1: []uint32{37}}); err != nil {
			t.Fatal(err)
		}
		for _, e := range enviados(t, cliente) {
			if r, ok := e.Msg.(*protobuf.SC_26104); ok {
				return r
			}
		}
		t.Fatal("sin SC_26104")
		return nil
	}
	for etapa := 1; etapa <= 7; etapa++ {
		r := pedir(miniGameComplete)
		if r.GetResult() != 0 {
			t.Fatalf("etapa %d: result %d", etapa, r.GetResult())
		}
		sobres := 0
		for _, d := range r.GetAwardList() {
			if d.GetType() == dropTypeVItem && d.GetId() == 60025 {
				sobres += int(d.GetNumber())
			}
		}
		if want := map[bool]int{true: 1, false: 0}[etapa <= 6]; sobres != want {
			t.Errorf("etapa %d: %d sobres, se esperaba %d", etapa, sobres, want)
		}
	}
	r := pedir(miniGameUltimate)
	if r.GetResult() != 0 || len(r.GetAwardList()) != 1 || r.GetAwardList()[0].GetType() != 4 || r.GetAwardList()[0].GetId() != 501021 {
		t.Errorf("premio final: result %d, %v (se esperaba Fushun)", r.GetResult(), r.GetAwardList())
	}
}
