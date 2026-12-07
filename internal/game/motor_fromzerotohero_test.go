package game

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestMotor_PedidosDelDiaDanSuPremio: cada pedido del
// día de 5265 da 50 Adventure EXP (402) y 100 Royal Coins (401) [W EN], en
// award_list y en los recursos; los principales no dan nada.
func TestMotor_PedidosDelDiaDanSuPremio(t *testing.T) {
	abrirActividad(t, 5265, activityTypeSingleEvent)
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	principal := operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5265), Cmd: proto.Uint32(1), Arg1: proto.Uint32(1001)})
	if principal.GetResult() != 0 || len(principal.GetAwardList()) != 0 {
		t.Errorf("principal 1001: result %d, premios %v", principal.GetResult(), principal.GetAwardList())
	}
	dia := operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5265), Cmd: proto.Uint32(2)})
	if dia.GetResult() != 0 || len(dia.GetNumber()) == 0 {
		t.Fatalf("pedidos del día: result %d, %v", dia.GetResult(), dia.GetNumber())
	}
	pedido := operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5265), Cmd: proto.Uint32(1), Arg1: proto.Uint32(dia.GetNumber()[0])})
	if pedido.GetResult() != 0 {
		t.Fatalf("pedido %d: result %d", dia.GetNumber()[0], pedido.GetResult())
	}
	got := map[uint32]uint32{}
	for _, d := range pedido.GetAwardList() {
		if d.GetType() == dropTypeResource {
			got[d.GetId()] += d.GetNumber()
		}
	}
	if got[402] != 50 || got[401] != 100 {
		t.Errorf("premio del pedido: %v, se esperaban 50 de 402 y 100 de 401", got)
	}
	if res := recursos(t, game, c.ID); res[402] != 50 || res[401] != 100 {
		t.Errorf("recursos después del pedido: 402=%d 401=%d", res[402], res[401])
	}
}
