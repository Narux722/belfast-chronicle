package game

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Island_SuppliesShowOnSigningIn: on the answer to the day's sign
// in the client empties the supplies it has (IslandSignInAgency:MarkSignIn
// sets them all to -1, taken from nobody and not there): SC_21314, which puts
// the day's, has to come behind it, or none can be taken until the island is
// entered again.
func TestEngine_Island_SuppliesShowOnSigningIn(t *testing.T) {
	official(t)
	game := newGame(t)
	c := newTestCommander(t, game.DB, serverNow())
	client := fakeClient(c.ID)
	if err := game.handleIslandSignIn(client, &protobuf.CS_21310{IslandId: proto.Uint32(0), Pos: proto.Uint32(0)}); err != nil {
		t.Fatal(err)
	}
	var there []uint32 // the client's supplies: 0 one to take
	for _, sent := range sentPackets(t, client) {
		switch msg := sent.Msg.(type) {
		case *protobuf.SC_21311:
			if msg.GetResult() != 0 {
				t.Fatalf("not signed in: result %d", msg.GetResult())
			}
			there = nil
		case *protobuf.SC_21314:
			there = msg.GetGiftVisitor()
		}
	}
	if len(there) != int(islandSocialConfig.giftCount) || !slices.Contains(there, 0) {
		t.Fatalf("the client sees %v, not %d supplies to take (sent %v)", there, islandSocialConfig.giftCount, idsSent(t, client))
	}
}
