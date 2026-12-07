//go:build !core

package game

import (
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestMotor_TemploPagaConRoyalCoinsDe2024: el templo de
// From Zero to Hero (5264, pools 17-19) cobra la moneda que paga la corrida de
// 2024, el recurso 401 (ítem 59542 de las misiones, PT 5274), no la del rerun
// (625) que trae el cliente 9.3.397. El contador del mapa lee el mismo campo.
func TestMotor_TemploPagaConRoyalCoinsDe2024(t *testing.T) {
	config := abrirActividad(t, 5264, activityTypeLottery)
	for _, id := range lotteryPoolIDs(config) {
		if got := lotteryPools()[id].ResourceType; got != 401 {
			t.Errorf("pool %d cobra el recurso %d; las misiones y el jefe pagan 401", id, got)
		}
	}
	if kind, id := placeholderDrop(dropTypeItem, 59542); kind != dropTypeResource || id != 401 {
		t.Fatalf("el ítem 59542 de las misiones da %d/%d, no el recurso 401", kind, id)
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	enTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops(configDrops([][]uint32{{dropTypeItem, 59542, 100}})) // lo que paga una misión
	})
	r := operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5264), Cmd: proto.Uint32(1), Arg1: proto.Uint32(1), Arg2: proto.Uint32(17)})
	if r.GetResult() != 0 || len(r.GetAwardList()) == 0 {
		t.Fatalf("rezar con 100 Royal Coins de misiones: result %d, %d premios", r.GetResult(), len(r.GetAwardList()))
	}
	if n := recursos(t, game, c.ID)[401]; n != 0 {
		t.Errorf("quedan %d Royal Coins después de rezar una vez (100)", n)
	}
}
