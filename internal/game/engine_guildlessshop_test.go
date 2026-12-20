package game

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_GuildShop_StockSoonAfterJoining: outside a guild the shop is
// empty and due again within a minute, not at once; in a guild it has its
// stock until the shop's own refresh.
func TestEngine_GuildShop_StockSoonAfterJoining(t *testing.T) {
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now())
	ask := func() *protobuf.SHOP_INFO {
		t.Helper()
		client := fakeClient(commander.ID)
		if err := game.handleGuildShop(client, &protobuf.CS_60033{Type: proto.Uint32(1)}); err != nil {
			t.Fatal(err)
		}
		reply := firstOne[*protobuf.SC_60034](t, client, 60034)
		if reply.GetResult() != 0 {
			t.Fatalf("the shop answered %d", reply.GetResult())
		}
		return reply.GetInfo()
	}
	now := time.Now().Unix()
	empty := ask()
	if wait := int64(empty.GetNextRefreshTime()) - now; len(empty.GetGoodList()) != 0 || wait <= 0 || wait > 62 {
		t.Errorf("outside a guild: %d goods, due again in %d s", len(empty.GetGoodList()), wait)
	}
	inTx(t, game, commander.ID, func(tx *Tx) error {
		ctx := context.Background()
		guild, err := tx.CreateGuild(ctx, db.CreateGuildParams{Name: "Tester", Policy: 1, Faction: 1, CreatedAt: 100})
		if err != nil {
			return err
		}
		return tx.AddGuildMember(ctx, db.AddGuildMemberParams{CommanderID: commander.ID, GuildID: guild, Duty: guildDutyCommander, JoinTime: 100})
	})
	stock := ask()
	if len(stock.GetGoodList()) == 0 || int64(stock.GetNextRefreshTime()) != nextGuildShopRefresh(time.Now()).Unix() {
		t.Errorf("in a guild: %d goods, next refresh %d", len(stock.GetGoodList()), stock.GetNextRefreshTime())
	}
}
