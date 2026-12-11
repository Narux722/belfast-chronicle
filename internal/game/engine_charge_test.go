package game

import (
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestEngine_Charge_AlwaysRefused fixes the engine's answer to a purchase
// with real money: ChargeCommand (CS_11501) and RefundChargeCommand
// (CS_11513) are answered 5002 for any shop id. With 0 the client would call
// the store's SDK and charge the player for real (client 9.3.397:
// controller/command/player/chargecommand.lua and
// controller/command/shop/refundchargecommand.lua). Every extension point is
// at its official default, so it holds on the engine alone.
func TestEngine_Charge_AlwaysRefused(t *testing.T) {
	official(t)
	game := newGame(t)
	commander := newTestCommander(t, game.DB, date(2026, 12, 1, 12, 0))
	for _, id := range []uint32{0, 1, 1001, 2026, 60470, 999999, ^uint32(0)} {
		client := fakeClient(commander.ID)
		if err := game.handleCharge(client, &protobuf.CS_11501{ShopId: proto.Uint32(id)}); err != nil {
			t.Fatalf("CS_11501 %d: %v", id, err)
		}
		if r := firstOne[*protobuf.SC_11502](t, client, 11502).GetResult(); r != 5002 {
			t.Errorf("CS_11501 %d: SC_11502 result %d, want 5002", id, r)
		}
		client = fakeClient(commander.ID)
		if err := game.handleRefundCharge(client, &protobuf.CS_11513{ShopId: proto.Uint32(id)}); err != nil {
			t.Fatalf("CS_11513 %d: %v", id, err)
		}
		if r := firstOne[*protobuf.SC_11514](t, client, 11514).GetResult(); r != 5002 {
			t.Errorf("CS_11513 %d: SC_11514 result %d, want 5002", id, r)
		}
	}
}
